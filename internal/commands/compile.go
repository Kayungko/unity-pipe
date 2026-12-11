package commands

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type compileDiagnostic struct {
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Message  string `json:"message"`
}

type compileResult struct {
	ProjectPath    string              `json:"projectPath"`
	LogFile        string              `json:"logFile,omitempty"`
	EditorPID      int                 `json:"editorPid,omitempty"`
	EditorExitCode *int                `json:"editorExitCode,omitempty"`
	Strict         bool                `json:"strict"`
	Status         string              `json:"status"`
	Errors         int                 `json:"errors"`
	Warnings       int                 `json:"warnings"`
	Diagnostics    []compileDiagnostic `json:"diagnostics"`
}

func CompileCommand() SubCommand {
	return SubCommand{
		Name:     "compile",
		Synopsis: "compile scripts in a temporary Editor: upipe compile --unity PATH --project-path DIR [--strict]",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe compile")
			unity := flags.String("unity", "", "path to the Unity Editor executable")
			logFile := flags.String("log-file", "", "new Editor log path (default: unique log in the project's Logs directory)")
			strict := flags.Bool("strict", false, "recompile all scripts and fail on compiler warnings (requires updated Pipeline package)")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil {
				return nil, usageErr("compile: " + err.Error())
			}
			if len(rest) != 0 || *unity == "" || rt.Opts.ProjectPath == "" || rt.Opts.Timeout < 0 {
				return nil, usageErr("compile: provide --unity, --project-path, and a non-negative --timeout")
			}
			if info, err := os.Stat(*unity); err != nil || !info.Mode().IsRegular() {
				return nil, usageErr("compile: --unity must point to an Editor executable")
			}
			if info, err := os.Stat(filepath.Join(rt.ProjectPath, "ProjectSettings", "ProjectVersion.txt")); err != nil || !info.Mode().IsRegular() {
				return nil, usageErr("compile: --project-path must contain a Unity project")
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return compileProject(ctx, rt, *unity, *logFile, *strict)
		},
	}
}

func compileProject(parent context.Context, rt *Runtime, unity, logPath string, strict bool) (out compileResult, err error) {
	out = compileResult{ProjectPath: rt.ProjectPath, Strict: strict, Status: "starting", Diagnostics: []compileDiagnostic{}}
	defer func() {
		if err != nil {
			failure := *protocol.AsUpipeError(err)
			failure.Data = out
			err = &failure
		}
	}()
	budget := rt.Opts.Timeout
	if budget == 0 {
		budget = options.DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(parent, budget)
	defer cancel()

	unlock, busy, err := tryEditorLaunchLock(rt.ProjectPath)
	if err != nil {
		return out, batchErr("EditorStartupFailed", "could not lock Editor launch: "+err.Error())
	}
	if busy {
		return out, protocol.ErrBusy("this project already has an Editor launch or temporary Editor run in progress", nil)
	}
	defer unlock()
	existing, err := activeEditorDescriptor(rt.Client.Source, rt.ProjectPath)
	if err != nil {
		return out, err
	}
	if existing != nil {
		return out, protocol.ErrBusy("this project already has a running Editor; use recompile", nil)
	}
	release, held, err := tryEditorFileLock(filepath.Join(rt.ProjectPath, "Temp", "UnityLockfile"), false)
	if err != nil {
		return out, batchErr("EditorStartupFailed", "could not check the Unity project lock: "+err.Error())
	}
	if held {
		return out, protocol.ErrBusy("this project already has a running Editor", nil)
	}
	if release != nil {
		_ = release()
	}

	out.LogFile, err = reserveLog(rt.ProjectPath, logPath)
	if err != nil {
		return out, usageErr("compile: could not reserve Editor log: " + err.Error())
	}
	if ctx.Err() != nil {
		err := compileContextError(ctx.Err(), &out)
		return out, err
	}
	editorArgs := []string{"-quit"}
	if strict {
		editorArgs = []string{"-executeMethod", "Unity.Pipeline.Editor.Commands.RecompileCommand.CompileStrictBatch"}
	}
	editor, err := startBatchEditor(unity, rt.ProjectPath, out.LogFile, editorArgs...)
	if err != nil {
		out.Status = "editor_failed"
		return out, batchErr("EditorStartupFailed", "could not start the compilation Editor: "+err.Error())
	}
	out.EditorPID = editor.process.Pid
	select {
	case <-editor.done:
	case <-ctx.Done():
	}
	reapEditor(editor)
	out.EditorExitCode = editor.exitCode()
	if ctx.Err() != nil {
		err := compileContextError(ctx.Err(), &out)
		return out, err
	}

	file, err := os.Open(out.LogFile)
	if err != nil {
		return out, batchErr("EditorLogFailed", err.Error())
	}
	defer file.Close()
	diagnostics, strictCompleted, err := readCompileDiagnostics(file)
	if err != nil {
		return out, batchErr("EditorLogFailed", err.Error())
	}
	out.Diagnostics = diagnostics
	for _, d := range out.Diagnostics {
		if d.Severity == "error" {
			out.Errors++
		} else {
			out.Warnings++
		}
	}
	switch {
	case out.Errors > 0:
		out.Status = "compile_failed"
		return out, batchErr("CompilationFailed", fmt.Sprintf("script compilation reported %d error(s)", out.Errors))
	case out.EditorExitCode == nil || *out.EditorExitCode != 0:
		out.Status = "editor_failed"
		if strict && !strictCompleted {
			return out, batchErr("EditorCompileFailed", "strict compile did not complete; verify that Pipeline is up to date and inspect the Editor log")
		}
		return out, batchErr("EditorCompileFailed", "Unity exited unsuccessfully; inspect the Editor log")
	case strict && !strictCompleted:
		out.Status = "editor_failed"
		return out, batchErr("EditorCompileFailed", "Unity exited before the strict compilation finished")
	case strict && out.Warnings > 0:
		out.Status = "warnings_as_errors"
		return out, batchErr("CompilationWarnings", fmt.Sprintf("script compilation reported %d warning(s) in strict mode", out.Warnings))
	default:
		out.Status = "completed"
		return out, nil
	}
}

func compileContextError(err error, out *compileResult) error {
	out.Status = "cancelled"
	if err == context.DeadlineExceeded {
		out.Status = "timed_out"
	}
	return batchContextError(err, "compilation")
}

var compilerLocation = regexp.MustCompile(`^(.+)\((\d+)(?:,(\d+))?\):\s+(error|warning)\s+((?:CS|BC)\d+):\s*(.+)$`)
var compilerGeneral = regexp.MustCompile(`^(?:CSC\s*:\s*)?(error|warning)\s+((?:CS|BC)\d+):\s*(.+)$`)

// parseCompileDiagnostic recognizes location-bearing or global C# and Burst diagnostics.
func parseCompileDiagnostic(text string) *compileDiagnostic {
	text = strings.TrimSpace(strings.TrimPrefix(text, "\\uFEFF"))
	if match := compilerLocation.FindStringSubmatch(text); match != nil {
		line, _ := strconv.Atoi(match[2])
		column, _ := strconv.Atoi(match[3])
		return &compileDiagnostic{
			File: strings.ReplaceAll(match[1], "\\", "/"), Line: line, Column: column,
			Severity: match[4], Code: match[5], Message: match[6],
		}
	}
	if match := compilerGeneral.FindStringSubmatch(text); match != nil {
		return &compileDiagnostic{Severity: match[1], Code: match[2], Message: match[3]}
	}
	return nil
}

func readCompileDiagnostics(log io.Reader) ([]compileDiagnostic, bool, error) {
	result := []compileDiagnostic{}
	strictCompleted := false
	seen := map[compileDiagnostic]bool{}
	reader := bufio.NewReader(log)
	for {
		text, err := reader.ReadString('\n')
		text = strings.TrimSpace(strings.TrimPrefix(text, "\uFEFF"))
		if text == "[UPIPE] Strict script compilation completed." {
			strictCompleted = true
		}
		if diagnostic := parseCompileDiagnostic(text); diagnostic != nil && !seen[*diagnostic] {
			result = append(result, *diagnostic)
			seen[*diagnostic] = true
		}
		if err == io.EOF {
			return result, strictCompleted, nil
		}
		if err != nil {
			return result, strictCompleted, err
		}
	}
}
