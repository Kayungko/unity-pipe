package cli_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/cli"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// mockEditor implements enough of the pipeline HTTP API to exercise the CLI
// end-to-end: bearer auth, status, editor_status, commands and exec.
type mockEditor struct {
	srv        *httptest.Server
	project    string
	token      string
	statusBody string
	// execHandler lets individual tests override /api/exec behavior.
	execHandler func(command string, params map[string]any, job bool) (int, string)
}

func newMockEditor(t *testing.T) *mockEditor {
	t.Helper()
	m := &mockEditor{token: "test-token", statusBody: `{"status":"running","version":"mock"}`}
	dir := t.TempDir()
	m.project = filepath.Join(dir, "FakeProj")
	if err := os.MkdirAll(filepath.Join(m.project, "Library", "Pipeline"), 0o755); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		m.authed(w, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(m.statusBody))
	})
	mux.HandleFunc("/api/editor_status", func(w http.ResponseWriter, r *http.Request) {
		m.authed(w, r)
		if strings.Contains(m.statusBody, "blocked_by_dialog") {
			http.Error(w, "editor main thread is blocked", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"command":"editor_status","result":{"state":"ready"}}`))
	})
	mux.HandleFunc("/api/commands", func(w http.ResponseWriter, r *http.Request) {
		m.authed(w, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"commands":[{"name":"editor_status","description":"state","tags":["core"],"package":"Unity.Pipeline"}],"total":1,"count":1}`))
	})
	m.execHandler = func(command string, params map[string]any, job bool) (int, string) {
		if command == "" {
			return 400, `{"error":"Bad Request","errorDetails":"command required"}`
		}
		result, _ := json.Marshal(map[string]any{"echo": command, "params": params, "job": job})
		return 200, `{"success":true,"command":"` + command + `","result":` + string(result) + `}`
	}
	mux.HandleFunc("/api/exec", func(w http.ResponseWriter, r *http.Request) {
		m.authed(w, r)
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Command    string         `json:"command"`
			Parameters map[string]any `json:"parameters"`
			Job        bool           `json:"job"`
		}
		_ = json.Unmarshal(body, &req)
		status, payload := m.execHandler(req.Command, req.Parameters, req.Job)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(payload))
	})

	m.srv = httptest.NewServer(mux)
	t.Cleanup(m.srv.Close)

	// Write the port file pointing at the mock server.
	portJSON := `{"pid": 1, "port": ` + portOf(m.srv.URL) + `, "projectPath": "` + strings.ReplaceAll(m.project, `\`, `\\`) +
		`", "projectName": "FakeProj", "unityVersion": "2022.3.23f1", "mode": "editor", "evalToken": "` + m.token + `"}`
	if err := os.WriteFile(filepath.Join(m.project, "Library", "Pipeline", ".unity-pipeline-port"), []byte(portJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	return m
}

func (m *mockEditor) authed(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+m.token {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":"Unauthorized"}`))
	}
}

func portOf(url string) string {
	return url[strings.LastIndex(url, ":")+1:]
}

func TestExplicitPlayerDescriptor(t *testing.T) {
	m := newMockEditor(t)
	player := t.TempDir()
	file := filepath.Join(player, ".unity-pipeline-runtime-port")
	body := "\xef\xbb\xbf" + `{"pid":42,"port":` + portOf(m.srv.URL) + `,"evalToken":"` + m.token + `"}`
	if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	code, env := runCLI(t, "--json", "status", "--player-path", player)
	if code != 0 {
		t.Fatalf("exit=%d env=%v", code, env)
	}
	data := env["data"].(map[string]any)
	instance := data["instance"].(map[string]any)
	if instance["mode"] != "player" || instance["pid"] != float64(42) || instance["evalToken"] != nil || data["editor"] != nil {
		t.Fatalf("unexpected Player status: %v", data)
	}
	code, _ = runCLI(t, "--json", "--player-path", player, "--project-path", m.project, "status")
	if code != protocol.ExitUsage {
		t.Fatalf("ambiguous instance options returned %d", code)
	}
}

// runCLI invokes cli.Main capturing stdout; returns exit code + decoded envelope.
func runCLI(t *testing.T, args ...string) (int, map[string]any) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	// The full schema exceeds the pipe buffer on Windows.
	output := make(chan []byte, 1)
	go func() {
		out, _ := io.ReadAll(r)
		output <- out
	}()
	os.Stdout = w
	code := cli.Main(args)
	os.Stdout = old
	_ = w.Close()
	out := <-output
	env := map[string]any{}
	if len(out) > 0 {
		if err := json.Unmarshal(out, &env); err != nil {
			t.Fatalf("stdout is not a JSON envelope: %q (%v)", string(out), err)
		}
	}
	return code, env
}

func TestStatusEndToEnd(t *testing.T) {
	m := newMockEditor(t)
	code, env := runCLI(t, "--project-path", m.project, "--json", "status")
	if code != 0 {
		t.Fatalf("exit=%d env=%v", code, env)
	}
	if env["ok"] != true {
		t.Fatalf("ok missing: %v", env)
	}
	data := env["data"].(map[string]any)
	ins := data["instance"].(map[string]any)
	if ins["port"].(float64) != 7802 && ins["port"].(float64) <= 0 {
		t.Fatalf("bad instance: %v", ins)
	}
	if _, has := ins["evalToken"]; has {
		t.Fatal("evalToken must never appear in output")
	}
}

func TestStatusReportsModalWithoutMainThread(t *testing.T) {
	m := newMockEditor(t)
	m.statusBody = `{"status":"blocked_by_dialog","dialog":{"title":"Fixture"}}`
	code, env := runCLI(t, "--project-path", m.project, "--json", "status")
	if code != 0 || env["ok"] != true {
		t.Fatalf("exit=%d env=%v", code, env)
	}
	data := env["data"].(map[string]any)
	server := data["server"].(map[string]any)
	dialog := server["dialog"].(map[string]any)
	if server["status"] != "blocked_by_dialog" || dialog["title"] != "Fixture" || data["editor"] != nil {
		t.Fatalf("unexpected modal status: %v", data)
	}
}

func TestExecEndToEnd(t *testing.T) {
	m := newMockEditor(t)
	code, env := runCLI(t, "--project-path", m.project, "--json", "exec", "set_autotick", "--set", "enable=true", "--set", "fps=60")
	if code != 0 {
		t.Fatalf("exit=%d env=%v", code, env)
	}
	data := env["data"].(map[string]any)
	res := data["result"].(map[string]any)
	if res["echo"] != "set_autotick" {
		t.Fatalf("bad echo: %v", res)
	}
	params := res["params"].(map[string]any)
	if params["enable"] != true || params["fps"].(float64) != 60 {
		t.Fatalf("type coercion failed: %v", params)
	}
}

func TestCommandsEndToEnd(t *testing.T) {
	m := newMockEditor(t)
	code, env := runCLI(t, "--project-path", m.project, "--json", "commands")
	if code != 0 {
		t.Fatalf("exit=%d env=%v", code, env)
	}
	data := env["data"].(map[string]any)
	if data["total"].(float64) != 1 {
		t.Fatalf("bad commands payload: %v", data)
	}
}

func TestNoInstanceExitCode(t *testing.T) {
	empty := t.TempDir()
	code, env := runCLI(t, "--project-path", empty, "--json", "status")
	if code != 10 {
		t.Fatalf("want exit 10 (NoInstance), got %d env=%v", code, env)
	}
	if env["ok"] != false {
		t.Fatal("expected ok=false envelope")
	}
}

func TestUnknownCommandExitCode(t *testing.T) {
	code, _ := runCLI(t, "definitely-not-a-command")
	if code != 2 {
		t.Fatalf("want exit 2 (usage), got %d", code)
	}
}

func TestOfflineReportExportEnvelope(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "review.html")
	report := `{"target":"Player","status":"disconnected","exitCode":11,"completed":0,"failedStep":1,
		"message":"connection lost","steps":[{"index":1,"op":"click","status":"disconnected","outcome":"unknown"}]}`
	if err := os.WriteFile(filepath.Join(dir, "report.json"), []byte(report), 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"report-export", "--json", "--report-dir", dir, "--output", out}
	code, env := runCLI(t, args...)
	if code != 0 || env["ok"] != true {
		t.Fatal(code, env)
	}
	data := env["data"].(map[string]any)
	if data["sequenceExitCode"] != float64(11) || data["sequenceStatus"] != "disconnected" || data["failedStep"] != float64(1) {
		t.Fatal(data)
	}
	if code, env = runCLI(t, args...); code != 20 || env["ok"] != false {
		t.Fatal("duplicate output", code, env)
	}
	if code, env = runCLI(t, "report-export", "--json"); code != 2 || env["ok"] != false {
		t.Fatal("missing flags", code, env)
	}
}

func TestSchemaAdvertisedInvocations(t *testing.T) {
	code, env := runCLI(t, "schema", "--json")
	if code != 0 {
		t.Fatal(env)
	}
	for _, entry := range env["data"].(map[string]any)["commands"].([]any) {
		cmd := entry.(map[string]any)
		args := []string{"schema"}
		for _, part := range cmd["invocation"].([]any) {
			args = append(args, part.(string))
		}
		code, result := runCLI(t, append(args, "--json")...)
		if code != 0 {
			t.Fatalf("%v: %v", args, result)
		}
		got := result["data"].(map[string]any)["commands"].([]any)
		if len(got) == 0 || got[0].(map[string]any)["name"] != cmd["name"] {
			t.Fatalf("%v did not resolve %s", args, cmd["name"])
		}
	}
}

func TestRecompilePollingEndToEnd(t *testing.T) {
	m := newMockEditor(t)
	// Stateful recompile behavior: trigger → compiling → completed.
	polls := 0
	m.execHandler = func(command string, params map[string]any, job bool) (int, string) {
		switch command {
		case "recompile":
			return 200, `{"success":true,"command":"recompile","result":{"status":"triggered"}}`
		case "recompile_status":
			polls++
			if polls < 2 {
				return 200, `{"success":true,"command":"recompile_status","result":{"status":"compiling"}}`
			}
			return 200, `{"success":true,"command":"recompile_status","result":{"status":"completed","failed":false,"errors":[]}}`
		default:
			return 400, `{"error":"unknown"}`
		}
	}
	code, env := runCLI(t, "--project-path", m.project, "--json", "recompile")
	if code != 0 {
		t.Fatalf("exit=%d env=%v", code, env)
	}
	data := env["data"].(map[string]any)
	if data["status"] != "completed" || polls != 2 {
		t.Fatalf("want status=completed after 2 polls, got %v polls=%d", data, polls)
	}
}

func TestRecompileReloadResponse(t *testing.T) {
	defer protocol.SetReloadLadder(protocol.ReloadLadder)
	t.Setenv("UPIPE_RELOAD_LADDER", "1ms,1ms,1ms")
	for _, tc := range []struct {
		name        string
		replies     []string
		code, polls int
	}{
		{"recover", []string{"", `{"success":true,"result":`}, 0, 3},
		{"invalid", []string{`{"success":!}`}, protocol.ExitProtocol, 1},
		{"exhausted", []string{"", "", ""}, protocol.ExitProtocol, 3},
		{"trigger lost", nil, protocol.ExitProtocol, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := newMockEditor(t)
			triggers, polls := 0, 0
			m.execHandler = func(command string, params map[string]any, _ bool) (int, string) {
				switch command {
				case "recompile":
					triggers++
					if tc.replies == nil {
						return 200, ""
					}
					return 200, `{"success":true,"result":{"runId":"run-42"}}`
				case "recompile_status":
					if params["run_id"] != "run-42" {
						t.Errorf("lost run ID: %v", params)
					}
					polls++
					if polls <= len(tc.replies) {
						return 200, tc.replies[polls-1]
					}
					return 200, `{"success":true,"result":{"runId":"run-42","status":"completed","failed":false,"errors":[]}}`
				}
				return 400, "{}"
			}
			code, env := runCLI(t, "--project-path", m.project, "--json", "recompile")
			if code != tc.code || triggers != 1 || polls != tc.polls {
				t.Fatalf("exit=%d triggers=%d polls=%d env=%v", code, triggers, polls, env)
			}
			if tc.replies == nil && env["error"].(map[string]any)["data"].(map[string]any)["outcome"] != "unknown" {
				t.Fatalf("lost outcome: %v", env)
			}
		})
	}
}

func TestRecompileCompletedWithCompilerErrors(t *testing.T) {
	m := newMockEditor(t)
	m.execHandler = func(command string, _ map[string]any, _ bool) (int, string) {
		switch command {
		case "recompile":
			return 200, `{"success":true,"result":{"status":"compiling"}}`
		case "recompile_status":
			return 200, `{"success":true,"result":"{\"status\":\"completed\",\"failed\":true,\"errors\":[\"Assets/Probe.cs(4,33): error CS0029\"]}"}`
		default:
			return 400, `{"error":"unknown"}`
		}
	}
	code, env := runCLI(t, "--project-path", m.project, "--json", "recompile")
	if code != protocol.ExitCommandFailed || env["ok"] != false {
		t.Fatalf("want exit 20 and ok=false, got %d %v", code, env)
	}
	failure := env["error"].(map[string]any)
	detail := failure["data"].(map[string]any)
	diagnostics := detail["errors"].([]any)
	if failure["kind"] != "CommandFailed" || detail["status"] != "completed" || detail["failed"] != true ||
		len(diagnostics) != 1 || diagnostics[0] != "Assets/Probe.cs(4,33): error CS0029" {
		t.Fatalf("compiler diagnostics lost: %v", env)
	}
}

func TestTestCommandPassAndFail(t *testing.T) {
	m := newMockEditor(t)
	// Async test run whose terminal body is the raw status-file JSON —
	// crucially WITHOUT a top-level "success" field (real server behavior;
	// regression for the false-failure bug).
	m.execHandler = func(command string, params map[string]any, job bool) (int, string) {
		switch command {
		case "list_open_scenes":
			return 200, `{"success":true,"result":{"scenes":[{"name":"Clean","isDirty":false}]}}`
		case "run_tests":
			return 200, `{"success":true,"command":"run_tests","result":{"status":"running"}}`
		case "test_status":
			return 200, `{"success":true,"command":"test_status","result":{"status":"completed","summary":{"total":1,"passed":1,"failed":0},"results":[{"FullName":"T.Passes","Status":"Passed"}]}}`
		default:
			return 400, `{"error":"unknown"}`
		}
	}
	code, env := runCLI(t, "--project-path", m.project, "--json", "test", "--mode", "editor", "--filter", "T")
	if code != 0 {
		t.Fatalf("passing run must exit 0, got %d env=%v", code, env)
	}

	// Same shape, one failure → exit 20 with structured data.
	m.execHandler = func(command string, params map[string]any, job bool) (int, string) {
		switch command {
		case "list_open_scenes":
			return 200, `{"success":true,"result":{"scenes":[{"name":"Clean","isDirty":false}]}}`
		case "run_tests":
			return 200, `{"success":true,"command":"run_tests","result":{"status":"running"}}`
		case "test_status":
			return 200, `{"success":true,"command":"test_status","result":{"status":"completed","summary":{"total":1,"passed":0,"failed":1},"results":[{"FullName":"T.Fails","Status":"Failed","Message":"boom"}]}}`
		default:
			return 400, `{"error":"unknown"}`
		}
	}
	code, env = runCLI(t, "--project-path", m.project, "--json", "test", "--mode", "editor", "--filter", "T")
	if code != 20 {
		t.Fatalf("failing run must exit 20, got %d", code)
	}
	e := env["error"].(map[string]any)
	if e["kind"] != "CommandFailed" {
		t.Fatalf("kind mismatch: %v", e)
	}
	data := e["data"].(map[string]any)
	summary := data["summary"].(map[string]any)
	if summary["failed"].(float64) != 1 {
		t.Fatalf("summary must carry failure count: %v", summary)
	}
}

func TestAllModeTestTimeoutKeepsRunIdentity(t *testing.T) {
	m := newMockEditor(t)
	m.execHandler = func(command string, params map[string]any, job bool) (int, string) {
		switch command {
		case "list_open_scenes":
			return 200, `{"success":true,"result":{"scenes":[]}}`
		case "run_tests":
			if params["mode"] != "all" || params["async_tests"] != true || params["timeout"] != float64(3) {
				t.Errorf("unexpected test submission: %v", params)
			}
			return 200, `{"success":true,"result":{"result":"running","runId":"test-run"}}`
		case "test_status":
			if params["run_id"] != "test-run" {
				t.Errorf("poll lost the submitted identity: %v", params)
			}
			return 200, `{"success":true,"result":{"status":"timed_out","runId":"test-run","summary":{"total":1,"failed":0},"phases":{"editMode":{"passed":1},"playMode":null}}}`
		default:
			return 400, `{"error":"unknown"}`
		}
	}
	code, env := runCLI(t, "--project-path", m.project, "--json", "test", "--test-timeout", "3")
	if code != protocol.ExitTimeout || env["ok"] != false {
		t.Fatalf("want timeout envelope, got %d %v", code, env)
	}
	data := env["error"].(map[string]any)["data"].(map[string]any)
	if data["runId"] != "test-run" || data["summary"].(map[string]any)["total"] != float64(1) {
		t.Fatalf("partial results missing from timeout: %v", env)
	}
}

// Regression: shared flags AFTER the subcommand (the documented shape
// `upipe status --project-path X`) must reach the runtime before project
// resolution — this shape silently failed with NoInstance before v0.1.6.
func TestStatusProjectPathAfterSubcommand(t *testing.T) {
	m := newMockEditor(t)
	code, env := runCLI(t, "--json", "status", "--project-path", m.project)
	if code != 0 {
		t.Fatalf("exit %d: %v", code, env)
	}
	data, ok := env["data"].(map[string]any)
	if !ok {
		t.Fatalf("no data envelope: %v", env)
	}
	if _, ok := data["instance"]; !ok {
		t.Fatal("no instance in status output — project-path after subcommand was ignored")
	}
}

// Same regression for value flags with = form after the subcommand.
func TestProjectPathEqualsFormAfterSubcommand(t *testing.T) {
	m := newMockEditor(t)
	code, env := runCLI(t, "--json", "status", "--project-path="+m.project)
	if code != 0 {
		t.Fatalf("exit %d: %v", code, env)
	}
	data, _ := env["data"].(map[string]any)
	if _, ok := data["instance"]; !ok {
		t.Fatalf("instance missing: %v", env)
	}
}

// captureStderrCLI runs cli.Main capturing stderr; returns exit code + output.
func captureStderrCLI(t *testing.T, args ...string) (int, string) {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	captured := make(chan []byte, 1)
	go func() {
		out, _ := io.ReadAll(r)
		captured <- out
	}()
	code := cli.Main(args)
	os.Stderr = old
	_ = w.Close()
	out := <-captured
	_ = r.Close()
	return code, string(out)
}

// Top-level --help must show the command table, not only shared flag defaults.
func TestTopLevelHelpShowsCommandTable(t *testing.T) {
	code, out := captureStderrCLI(t, "--help")
	if code != 2 {
		t.Fatalf("want exit 2 (usage), got %d", code)
	}
	for _, want := range []string{
		"Usage:\n  upipe [global flags] <command> [flags] [args]",
		"Commands:",
		"eval-file",   // registry entry
		"pkg-install", // registry entry
		"preview",     // registry entry
		"-project-path",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("top-level help missing %q:\n%s", want, out)
		}
	}
}

// Subcommand --help must print that command's real flag list WITHOUT a
// running editor instance (help is read before instance resolution).
func TestSubCommandHelpWithoutInstance(t *testing.T) {
	code, out := captureStderrCLI(t, "eval", "--help")
	if code != 2 {
		t.Fatalf("want exit 2 (usage), got %d; output:\n%s", code, out)
	}
	for _, want := range []string{
		"Usage: upipe eval [flags] [args]",
		"-eval-timeout",
		"-project-path",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("eval --help missing %q:\n%s", want, out)
		}
	}
}

// Any successful command registers its project in ~/.upipe/projects.txt
// (best-effort) so `upipe instances` can discover it — deduplicated on repeat.
func TestSuccessfulCommandRegistersProject(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	m := newMockEditor(t)
	for i := 0; i < 2; i++ { // second run must not duplicate the line
		code, env := runCLI(t, "--project-path", m.project, "--json", "status")
		if code != 0 {
			t.Fatalf("run %d: exit=%d env=%v", i, code, env)
		}
	}
	data, err := os.ReadFile(filepath.Join(home, ".upipe", "projects.txt"))
	if err != nil {
		t.Fatalf("project not registered after a successful command: %v", err)
	}
	if got := strings.Count(string(data), m.project); got != 1 {
		t.Fatalf("want exactly one registry line for the project, got %d:\n%s", got, data)
	}
}

// TestSharedFlagPrepassSilentForSubcommandFlags locks the fix for the
// "flag provided but not defined: -source" stderr noise: the shared-flag
// pre-parse deliberately discards errors (the subcommand's own flag pass is
// the authority), so it must not print usage for flags it doesn't know.
// A subcommand flag in either dash form (Go's flag treats -x/--x equally)
// must leave stderr clean while still reaching the command.
func TestSharedFlagPrepassSilentForSubcommandFlags(t *testing.T) {
	m := newMockEditor(t)

	for _, dash := range []string{"-", "--"} {
		code, stderr := captureStderrCLI(t, "--project-path", m.project, "--json",
			"exec", "set_autotick", dash+"set", "enable=true")
		if code != 0 {
			t.Fatalf("dash %q: exit=%d stderr=%s", dash, code, stderr)
		}
		if strings.Contains(stderr, "flag provided but not defined") {
			t.Errorf("dash %q: shared pre-pass leaked usage noise to stderr:\n%s", dash, stderr)
		}
		if strings.Contains(stderr, "Usage of upipe") {
			t.Errorf("dash %q: usage banner leaked by the pre-pass:\n%s", dash, stderr)
		}
	}
}

// TestVersionCommandIgnoresProjectPathNoise pins the pre-pass silencing for a
// NoRuntime command with a subcommand flag after it — same leak path.
func TestVersionCommandIgnoresProjectPathNoise(t *testing.T) {
	code, stderr := captureStderrCLI(t, "--json", "version")
	if code != 0 {
		t.Fatalf("exit=%d stderr=%s", code, stderr)
	}
	if strings.Contains(stderr, "flag provided but not defined") {
		t.Errorf("stderr noise leaked:\n%s", stderr)
	}
}

// TestReloadLadderEnvOverride locks the UPIPE_RELOAD_LADDER wiring: a valid
// override is applied to protocol.ReloadLadder before any command runs.
func TestReloadLadderEnvOverride(t *testing.T) {
	t.Setenv("UPIPE_RELOAD_LADDER", "1ms,2ms")
	orig := append([]time.Duration(nil), protocol.ReloadLadder...)
	defer protocol.SetReloadLadder(orig)

	code, _ := runCLI(t, "--json", "version")
	if code != 0 {
		t.Fatalf("version should succeed regardless of ladder override, got %d", code)
	}
	if len(protocol.ReloadLadder) != 2 || protocol.ReloadLadder[0] != time.Millisecond {
		t.Fatalf("UPIPE_RELOAD_LADDER override not applied: %v", protocol.ReloadLadder)
	}
}

// TestReloadLadderEnvOverrideRejectsGarbage locks the fail-fast contract: a
// malformed UPIPE_RELOAD_LADDER must exit 2 (usage) before any command runs,
// not silently fall back to the default ladder.
func TestReloadLadderEnvOverrideRejectsGarbage(t *testing.T) {
	t.Setenv("UPIPE_RELOAD_LADDER", "not-a-duration")
	orig := append([]time.Duration(nil), protocol.ReloadLadder...)
	defer protocol.SetReloadLadder(orig)

	code, stderr := captureStderrCLI(t, "version")
	if code != 2 {
		t.Fatalf("want exit 2 (usage) for a malformed ladder, got %d stderr=%s", code, stderr)
	}
	if !strings.Contains(stderr, "UPIPE_RELOAD_LADDER") {
		t.Errorf("error should name the offending variable, got: %s", stderr)
	}
}
