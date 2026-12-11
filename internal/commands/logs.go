package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

const (
	consoleCapacity         = 2000
	consolePollInterval     = 250 * time.Millisecond
	consoleRequestTimeout   = 5 * time.Second
	consoleReconnectTimeout = 30 * time.Second
)

type consoleEntry struct {
	Seq          int64              `json:"seq"`
	TimestampUTC string             `json:"timestampUtc"`
	Level        string             `json:"level"`
	LogType      string             `json:"logType"`
	Message      string             `json:"message"`
	StackTrace   string             `json:"stackTrace"`
	Seeded       bool               `json:"seeded"`
	Diagnostic   *compileDiagnostic `json:"diagnostic,omitempty"`
}

type consolePage struct {
	Entries     []consoleEntry  `json:"entries"`
	Session     string          `json:"session"`
	Cursor      int64           `json:"cursor"`
	Returned    int             `json:"returned"`
	Dropped     bool            `json:"dropped"`
	Reset       bool            `json:"reset"`
	Counts      json.RawMessage `json:"counts,omitempty"`
	GroundTruth json.RawMessage `json:"groundTruth,omitempty"`
}

type consoleFollowSummary struct {
	Session string `json:"session,omitempty"`
	Cursor  int64  `json:"cursor"`
	Emitted int    `json:"emitted"`
	Gaps    int    `json:"gaps"`
}

type consoleEvent struct {
	Event   string        `json:"event"`
	Session string        `json:"session"`
	Cursor  int64         `json:"cursor"`
	Reset   bool          `json:"reset,omitempty"`
	Dropped bool          `json:"dropped,omitempty"`
	Entry   *consoleEntry `json:"entry,omitempty"`
}

func LogsCommand() SubCommand {
	return SubCommand{
		Name:     "logs",
		Synopsis: "read or follow the running Editor console: upipe logs [--tail N] [--level log|warn|error] [--follow]",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe logs")
			tail := flags.Int("tail", 100, "initial number of Console entries (0 with --follow starts at the live cursor)")
			level := flags.String("level", "log", "minimum severity: log | warn | error")
			follow := flags.Bool("follow", false, "stream new Console entries to stderr until interrupted or timed out")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("logs: " + err.Error())
			}
			if len(rest) != 0 || *tail < 0 || *tail > consoleCapacity || (*tail == 0 && !*follow) || rt.Opts.Timeout < 0 {
				return nil, usageErr("logs: use --tail 1..2000 (or 0 with --follow) and a non-negative --timeout")
			}
			switch *level {
			case "log", "warn", "error":
			default:
				return nil, usageErr("logs: --level must be log, warn, or error")
			}

			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			budget := rt.Opts.Timeout
			if budget == 0 && !*follow {
				budget = options.DefaultTimeout
			}
			if budget > 0 {
				deadline, cancel := context.WithTimeout(ctx, budget)
				defer cancel()
				ctx = deadline
			}
			client := *rt.Client
			if !*follow {
				return readConsole(ctx, client, *tail, *level, consoleFollowSummary{})
			}
			return nil, followConsole(ctx, client, *tail, *level, os.Stderr, rt.Opts.JSONOut)
		},
	}
}

func readConsole(ctx context.Context, client protocol.PipelineClient, tail int, level string, last consoleFollowSummary) (consolePage, error) {
	client.Context = ctx
	command := "console"
	params := map[string]any{"tail": tail, "level": level}
	if last.Session != "" {
		// Consume the whole retained window after the initial tail. A smaller
		// limit here would silently skip new entries when the cursor advances.
		params["tail"] = consoleCapacity
		params["since"] = last.Cursor
		params["since-session"] = last.Session
	} else if tail == 0 {
		command = "console_status"
		params = nil
	}
	reply, err := client.Exec(command, protocol.ExecOptions{Parameters: params})
	if err != nil {
		return consolePage{}, err
	}
	var page consolePage
	if json.Unmarshal(protocol.UnwrapJSONString(reply.Result), &page) != nil || page.Entries == nil || page.Session == "" || page.Cursor < 0 ||
		(last.Session != "" && !page.Reset && (page.Session != last.Session || page.Cursor < last.Cursor)) {
		return consolePage{}, protocol.ErrProtocol("the Editor did not return a valid Console session and cursor")
	}
	var previousSeq int64
	if !page.Reset && page.Session == last.Session {
		previousSeq = last.Cursor
	}
	for i := range page.Entries {
		entry := &page.Entries[i]
		if entry.Seq <= previousSeq || entry.Seq > page.Cursor {
			return consolePage{}, protocol.ErrProtocol("the Editor returned Console entries outside the requested cursor")
		}
		previousSeq = entry.Seq
		if entry.Level == "warn" || entry.Level == "error" {
			firstLine, _, _ := strings.Cut(entry.Message, "\n")
			entry.Diagnostic = parseCompileDiagnostic(firstLine)
		}
	}
	return page, nil
}

func followConsole(ctx context.Context, client protocol.PipelineClient, tail int, level string, output io.Writer, jsonOutput bool) (err error) {
	var summary consoleFollowSummary
	defer func() {
		if err != nil {
			failure := *protocol.AsUpipeError(err)
			failure.Data = summary
			err = &failure
		}
	}()

	tick := time.NewTicker(consolePollInterval)
	defer tick.Stop()
	encoder := json.NewEncoder(output)
	encoder.SetEscapeHTML(false)
	emit := func(event consoleEvent) error {
		if jsonOutput {
			return encoder.Encode(event)
		}
		if event.Entry != nil {
			_, err := fmt.Fprintf(output, "[%s] %s\n", event.Entry.Level, event.Entry.Message)
			return err
		}
		_, err := fmt.Fprintln(output, "upipe: Console cursor interrupted; some earlier entries may be missing")
		return err
	}

	var retryUntil time.Time
	for ctx.Err() == nil {
		query, cancel := context.WithTimeout(ctx, consoleRequestTimeout)
		page, queryErr := readConsole(query, client, tail, level, summary)
		cancel()
		if ctx.Err() != nil {
			break
		}
		if queryErr != nil {
			if summary.Session == "" || !consoleMayReconnect(queryErr) {
				return queryErr
			}
			if retryUntil.IsZero() {
				retryUntil = time.Now().Add(consoleReconnectTimeout)
			} else if time.Now().After(retryUntil) {
				return protocol.ErrConnectionLost("Editor Console did not reconnect within 30 seconds: " + queryErr.Error())
			}
		} else {
			retryUntil = time.Time{}
			if page.Dropped || page.Reset {
				if err := emit(consoleEvent{Event: "gap", Session: page.Session, Cursor: page.Cursor, Reset: page.Reset, Dropped: page.Dropped}); err != nil {
					return err
				}
				summary.Gaps++
			}
			for i := range page.Entries {
				entry := &page.Entries[i]
				if err := emit(consoleEvent{Event: "entry", Session: page.Session, Cursor: entry.Seq, Entry: entry}); err != nil {
					return err
				}
				summary.Session, summary.Cursor = page.Session, entry.Seq
				summary.Emitted++
			}
			summary.Session, summary.Cursor = page.Session, page.Cursor
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	if ctx.Err() == context.DeadlineExceeded {
		timeout := protocol.ErrTimeout("Console follow timed out")
		timeout.Retryable = false
		return timeout
	}
	return protocol.ErrJobCancelled("Console follow cancelled")
}

func consoleMayReconnect(err error) bool {
	switch protocol.AsUpipeError(err).Code {
	case protocol.ExitNoInstance, protocol.ExitConnectionLost, protocol.ExitBusy, protocol.ExitTimeout:
		return true
	default:
		return false
	}
}
