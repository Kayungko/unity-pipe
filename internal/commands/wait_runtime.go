package commands

import (
	"context"
	"encoding/json"
	"flag"
	"math"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type runtimeCondition struct {
	kind     string
	params   map[string]any
	expected any
	changed  bool
}

func WaitRuntimeCommand() SubCommand {
	return SubCommand{Name: "wait runtime", Synopsis: "wait for a live condition on --project-path or --player-path", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe wait runtime")
		kind := fs.String("condition", "", "present | absent | active | text | interactable | is-on | value | scene")
		path := fs.String("path", "", "exact GameObject hierarchy path")
		name := fs.String("name", "", "exact GameObject name")
		id := fs.Int("instance-id", 0, "GameObject instance ID from runtime_query")
		scene := fs.String("scene", "", "restrict node lookup to a scene name or asset path")
		expected := fs.String("expected", "", "exact text, boolean, slider value or active scene name/path")
		changed := fs.Bool("changed", false, "wait for a change from the first observed value instead of --expected")
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil {
			return nil, usageErr("wait runtime: " + err.Error())
		}
		if len(rest) != 0 || rt.Opts.Timeout < 0 {
			return nil, usageErr("wait runtime: unexpected arguments or negative timeout")
		}
		var supplied bool
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "expected" {
				supplied = true
			}
		})
		c := runtimeCondition{kind: *kind, params: map[string]any{}, changed: *changed}
		if *path != "" {
			c.params["path"] = *path
		}
		if *name != "" {
			c.params["name"] = *name
		}
		if *id != 0 {
			c.params["instanceId"] = *id
		}
		if *kind == "scene" {
			if len(c.params) != 0 || *scene != "" {
				return nil, usageErr("wait runtime: scene condition takes no node filters")
			}
			c.params["sceneOnly"] = true
		} else {
			if len(c.params) == 0 || *id < math.MinInt32 || *id > math.MaxInt32 {
				return nil, usageErr("wait runtime: specify --path, --name or a valid --instance-id")
			}
			if *scene != "" {
				c.params["scene"] = *scene
			}
			c.params["limit"] = 1
		}
		if err := c.setExpectation(*expected, supplied); err != nil {
			return nil, usageErr("wait runtime: " + err.Error())
		}
		budget := rt.Opts.Timeout
		if budget == 0 {
			budget = options.DefaultTimeout
		}
		parent, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		ctx, cancel := context.WithTimeout(parent, budget)
		defer cancel()
		return waitRuntime(ctx, rt.Client, c)
	}}
}

func (c *runtimeCondition) setExpectation(expected string, supplied bool) error {
	if c.kind == "present" || c.kind == "absent" {
		if supplied || c.changed {
			return usageErr("present and absent take no expected value")
		}
	} else if supplied == c.changed {
		return usageErr("specify exactly one of --expected or --changed")
	}
	switch c.kind {
	case "present", "absent":
	case "text", "scene":
		if c.kind == "scene" && supplied && expected == "" {
			return usageErr("empty scene name")
		}
		if supplied {
			c.expected = expected
		}
	case "active", "interactable", "is-on":
		if supplied {
			if expected != "true" && expected != "false" {
				return usageErr("expected true or false")
			}
			c.expected = expected == "true"
		}
	case "value":
		if supplied {
			v, err := strconv.ParseFloat(expected, 32)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return usageErr("expected a finite slider value")
			}
			c.expected = float32(v)
		}
	default:
		return usageErr("unsupported condition")
	}
	return nil
}

type runtimeSnapshot struct {
	Frame       *int
	ActiveScene *struct {
		Name, Path string
		Handle     int
		IsLoaded   bool
	}
	Matched *int
	Nodes   []struct {
		InstanceID        int
		ActiveInHierarchy *bool
		Components        []struct {
			Text    *string
			Control *struct {
				Text               *string
				Interactable, IsOn *bool
				Value              *float32
			}
		}
	}
}

type runtimeObservation struct {
	Frame       int    `json:"frame"`
	InstanceID  int    `json:"instanceId,omitempty"`
	Matched     *int   `json:"matched,omitempty"`
	SceneHandle int    `json:"sceneHandle,omitempty"`
	ScenePath   string `json:"scenePath,omitempty"`
	Value       any    `json:"value"`
}

type runtimeWaitResult struct {
	Condition string              `json:"condition"`
	Status    string              `json:"status"`
	Attempts  int                 `json:"attempts"`
	Expected  any                 `json:"expected,omitempty"`
	Initial   *runtimeObservation `json:"initial,omitempty"`
	Last      *runtimeObservation `json:"last,omitempty"`
}

func (c runtimeCondition) observe(raw json.RawMessage) (*runtimeObservation, error) {
	var s runtimeSnapshot
	if json.Unmarshal(raw, &s) != nil || s.Frame == nil {
		return nil, protocol.ErrProtocol("invalid runtime_query snapshot")
	}
	o := &runtimeObservation{Frame: *s.Frame, Matched: s.Matched}
	if c.kind == "scene" {
		a := s.ActiveScene
		if a == nil {
			return nil, protocol.ErrProtocol("active scene requires Pipeline 0.6.0-2022.43 or later")
		}
		if a.IsLoaded {
			o.Value = a.Name
			o.ScenePath = a.Path
			o.SceneHandle = a.Handle
		}
		return o, nil
	}
	if s.Matched == nil || *s.Matched < 0 || s.Nodes == nil || len(s.Nodes) != min(*s.Matched, 1) {
		return nil, protocol.ErrProtocol("invalid runtime_query match count")
	}
	if *s.Matched > 1 {
		return o, batchErr("CommandFailed", "ambiguous runtime node; narrow the filters or use --instance-id")
	}
	if *s.Matched == 0 {
		if c.kind == "present" || c.kind == "absent" {
			o.Value = false
		}
		return o, nil
	}
	n := s.Nodes[0]
	o.InstanceID = n.InstanceID
	if n.InstanceID == 0 || n.ActiveInHierarchy == nil {
		return nil, protocol.ErrProtocol("incomplete runtime node")
	}
	switch c.kind {
	case "present", "absent":
		o.Value = true
	case "active":
		o.Value = *n.ActiveInHierarchy
	default:
		for _, part := range n.Components {
			var v any
			if c.kind == "text" && part.Text != nil {
				v = *part.Text
			}
			if control := part.Control; control != nil {
				switch {
				case c.kind == "text" && control.Text != nil:
					v = *control.Text
				case c.kind == "is-on" && control.IsOn != nil:
					v = *control.IsOn
				case c.kind == "interactable" && control.Interactable != nil:
					v = *control.Interactable
				case c.kind == "value" && control.Value != nil:
					v = *control.Value
				}
			}
			if v != nil {
				if o.Value != nil {
					return o, batchErr("CommandFailed", "multiple components expose this property")
				}
				o.Value = v
			}
		}
		if o.Value == nil {
			return o, batchErr("CommandFailed", "node does not expose the requested property")
		}
	}
	return o, nil
}

func (c runtimeCondition) matches(out *runtimeWaitResult) bool {
	o := out.Last
	if o.Value == nil {
		return false
	}
	if c.changed {
		if out.Initial == nil {
			out.Initial = o
			return false
		}
		return o.Value != out.Initial.Value || o.SceneHandle != out.Initial.SceneHandle
	}
	switch c.kind {
	case "present", "absent":
		return o.Value == (c.kind == "present")
	case "scene":
		return o.Value == c.expected || o.ScenePath == c.expected
	case "value":
		return math.Abs(float64(o.Value.(float32)-c.expected.(float32))) <= 1e-5
	default:
		return o.Value == c.expected
	}
}

// Share the same identity across polls and sequence steps. Each call checks the
// current descriptor, then sends to that exact instance without a retry ladder.
type runtimeSession struct {
	source   *protocol.PipelineClient
	pinned   *protocol.InstanceDescriptor
	attempts int
}

func (s *runtimeSession) exec(ctx context.Context, command string, params map[string]any) (*protocol.ExecResponse, error) {
	d, err := s.source.Source()
	if err != nil || d == nil || d.Pid <= 0 || !processAlive(d.Pid) {
		if s.pinned == nil {
			return nil, protocol.ErrNoInstance("no live runtime target")
		}
		return nil, protocol.ErrConnectionLost("runtime target disappeared")
	}
	if s.pinned == nil {
		initial := *d
		s.pinned = &initial
	}
	p := s.pinned
	if d.Pid != p.Pid || d.Port != p.Port || !d.StartedAt.Equal(p.StartedAt) || d.EvalToken != p.EvalToken {
		return nil, protocol.ErrConnectionLost("runtime session changed")
	}
	client := *s.source
	client.Context = ctx
	client.Source = func() (*protocol.InstanceDescriptor, error) { return p, nil }
	s.attempts++
	return client.Exec(command, protocol.ExecOptions{Parameters: params})
}

func waitRuntime(ctx context.Context, source *protocol.PipelineClient, c runtimeCondition) (runtimeWaitResult, error) {
	return (&runtimeSession{source: source}).poll(ctx, c, false)
}

func (s *runtimeSession) poll(ctx context.Context, c runtimeCondition, assertOnce bool) (out runtimeWaitResult, err error) {
	out = runtimeWaitResult{Condition: c.kind, Expected: c.expected, Status: "waiting"}
	defer func() {
		if err == nil {
			return
		}
		failure := *protocol.AsUpipeError(err)
		switch failure.Code {
		case protocol.ExitTimeout:
			out.Status = "timed_out"
		case protocol.ExitJobCancelled:
			out.Status = "cancelled"
		case protocol.ExitConnectionLost:
			out.Status = "disconnected"
		default:
			out.Status = "failed"
		}
		failure.Data = out
		err = &failure
	}()
	start := s.attempts
	for ctx.Err() == nil {
		reply, callErr := s.exec(ctx, "runtime_query", c.params)
		out.Attempts = s.attempts - start
		if ctx.Err() != nil {
			break
		}
		if callErr != nil {
			return out, callErr
		}
		observed, observeErr := c.observe(reply.Result)
		if observed != nil {
			out.Last = observed
		}
		if observeErr != nil {
			return out, observeErr
		}
		if c.matches(&out) {
			out.Status = "matched"
			return out, nil
		}
		if assertOnce {
			return out, batchErr("CommandFailed", "runtime assertion did not match")
		}
		select {
		case <-ctx.Done():
		case <-time.After(150 * time.Millisecond):
		}
	}
	if ctx.Err() == context.DeadlineExceeded {
		timeout := protocol.ErrTimeout("runtime condition was not met before the deadline")
		timeout.Retryable = false
		return out, timeout
	}
	return out, protocol.ErrJobCancelled("runtime wait cancelled")
}
