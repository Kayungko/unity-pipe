package commands

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// captureStderr swaps os.Stderr for the duration of fn and returns what was
// written to it.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stderr = w
	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		done <- buf.String()
	}()
	fn()
	os.Stderr = old
	_ = w.Close()
	out := <-done
	_ = r.Close()
	return out
}

func commandsBody() []byte {
	return []byte(`{"commands":[
		{"name":"prefab_census","description":"count prefabs by folder","tags":["assets"],"package":"Unity.Pipeline"},
		{"name":"editor_status","description":"editor state","tags":["core"],"package":"Unity.Pipeline"},
		{"name":"run_tests","description":"run PREFactors","tags":["test"],"package":"Unity.Pipeline"}
	],"total":3,"count":3}`)
}

func TestCatalogInputs(t *testing.T) {
	const schema = `{"type":"object","properties":{"target":{"anyOf":[{"type":"string"},{"type":"integer"}]}}}`
	quoted, _ := json.Marshal(schema)
	for _, shape := range []string{schema, string(quoted)} {
		entry := `{"name":"probe","effect":"stateful","parameters":[{"name":"target","defaultValue":9223372036854775809}],"schema":` + shape + `}`
		body := []byte(`{"total":1,"commands":[` + entry + `],"extension":42}`)
		tr := &scriptedTransport{steps: []protocol.Response{{StatusCode: 200, Body: body}}}
		rt := newJobRuntime(tr, 0)
		raw := inspectSource(*rt.Client, rt.Client.Source, false)
		if !raw.Available || !bytes.Equal(raw.Commands, body) {
			t.Fatalf("default catalog changed: %+v", raw)
		}
		got := inspectSource(*rt.Client, rt.Client.Source, true)
		if !got.Available || tr.calls != 2 {
			t.Fatalf("got %+v after %d calls", got, tr.calls)
		}
		var result struct {
			Extension int
			Commands  []json.RawMessage
		}
		want, err := commandInputs(json.RawMessage(entry))
		if err != nil || json.Unmarshal(got.Commands, &result) != nil || result.Extension != 42 ||
			len(result.Commands) != 1 || !bytes.Equal(result.Commands[0], want) {
			t.Fatalf("catalog disagrees with help: %s", got.Commands)
		}
	}
}

func TestCatalogInputsSourceFailure(t *testing.T) {
	for _, body := range []string{`null`, `{}`, `{"commands":null}`, `{"commands":[{}]}`, `{"commands":[{"name":"probe","schema":"broken"}]}`} {
		tr := &scriptedTransport{steps: []protocol.Response{{StatusCode: 200, Body: []byte(body)}}}
		rt := newJobRuntime(tr, 0)
		got, err := CatalogCommand().Run(rt, []string{"--project-path", t.TempDir(), "--include-player", t.TempDir(), "--inputs"})
		if err != nil {
			t.Fatal(err)
		}
		result := got.(map[string]any)
		editor, player := result["editor"].(catalogSource), result["player"].(catalogSource)
		if editor.Available || editor.Commands != nil || editor.Failure == nil || editor.Failure.Code != protocol.ExitProtocol ||
			player.Available || player.Failure == nil || player.Failure.Code != protocol.ExitNoInstance ||
			len(result["cli"].(cliSchema).Commands) == 0 || tr.calls != 1 {
			t.Fatalf("catalog sources: editor=%+v player=%+v calls=%d", editor, player, tr.calls)
		}
	}
}

func TestHelpInputs(t *testing.T) {
	const schema = `{"type":"object","properties":{"mask":{"x-unity-enum":{"flags":true}}},"required":["mask"]}`
	quoted, _ := json.Marshal(schema)
	for _, tc := range []struct {
		args []string
		raw  string
		code int
	}{
		{[]string{"probe"}, string(quoted), 0},
		{[]string{"probe", "--inputs"}, string(quoted), 0},
		{[]string{"--inputs", "probe", "--group", "qa"}, schema, 0},
		{[]string{"--inputs", "--group", "qa"}, schema, protocol.ExitUsage},
		{[]string{"probe", "--inputs"}, `"broken"`, protocol.ExitProtocol},
		{[]string{"probe", "--inputs"}, `{"type":"object","properties":null}`, protocol.ExitProtocol},
		{[]string{"probe", "--inputs"}, "", protocol.ExitProtocol},
	} {
		entry := `{"name":"probe","parameters":[{"name":"mask","defaultValue":9223372036854775809}]}`
		if tc.raw != "" {
			entry = entry[:len(entry)-1] + `,"schema":` + tc.raw + `}`
		}
		body := []byte(`{"commands":[` + entry + `],"count":1,"total":1}`)
		tr := &scriptedTransport{steps: []protocol.Response{{StatusCode: 200, Body: body}}}
		got, err := CommandHelp().Run(newJobRuntime(tr, 0), tc.args)
		if tc.code != 0 {
			if err == nil || protocol.AsUpipeError(err).Code != tc.code {
				t.Fatalf("%v %q: %v", tc.args, tc.raw, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		result := string(got.(json.RawMessage))
		if len(tc.args) == 1 {
			if result != entry {
				t.Fatal("default help changed", result)
			}
		} else if !strings.Contains(result, `"inputSchema":`+schema) || strings.Contains(result, `"schema":`) ||
			!strings.Contains(result, "9223372036854775809") {
			t.Fatal("lost input metadata", result)
		}
	}
}

// --query must filter the compact index client-side: case-insensitive
// substring match on name/description/tags, Count updated, Total untouched.
func TestCommandsQueryFiltersCompact(t *testing.T) {
	st := &scriptedTransport{steps: []protocol.Response{{StatusCode: 200, Body: commandsBody()}}}
	got, err := CommandsCommand().Run(newJobRuntime(st, 0), []string{"--query", "PREF"})
	if err != nil {
		t.Fatalf("commands --query: %v", err)
	}
	list, ok := got.(*protocol.CommandsResponse)
	if !ok {
		t.Fatalf("want *CommandsResponse, got %T", got)
	}
	if len(list.Commands) != 2 || list.Count != 2 {
		t.Fatalf("want 2 matches (prefab_census, run_tests), got %d: %+v", list.Count, list.Commands)
	}
	if list.Commands[0].Name != "prefab_census" || list.Commands[1].Name != "run_tests" {
		t.Fatalf("wrong survivors: %+v", list.Commands)
	}
	if list.Total != 3 {
		t.Fatalf("Total must keep the server-reported value, got %d", list.Total)
	}
}

// No match yields an empty list, not an error (an agent filters to probe).
func TestCommandsQueryNoMatch(t *testing.T) {
	st := &scriptedTransport{steps: []protocol.Response{{StatusCode: 200, Body: commandsBody()}}}
	got, err := CommandsCommand().Run(newJobRuntime(st, 0), []string{"--query", "zzz-nothing"})
	if err != nil {
		t.Fatalf("commands --query: %v", err)
	}
	list := got.(*protocol.CommandsResponse)
	if len(list.Commands) != 0 || list.Count != 0 {
		t.Fatalf("want empty result, got %+v", list.Commands)
	}
}

// --full --query must filter the raw index while preserving unknown
// per-command fields (parameter schemas etc.) byte-for-byte.
func TestCommandsQueryFiltersFull(t *testing.T) {
	raw := []byte(`{"commands":[
		{"name":"prefab_census","description":"count prefabs","schema":{"params":[{"name":"root"}]}},
		{"name":"editor_status","description":"state","schema":{"params":[]}}
	],"total":2,"count":2}`)
	out, err := filterFullCommands(raw, "prefab")
	if err != nil {
		t.Fatalf("filterFullCommands: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, `"prefab_census"`) || strings.Contains(s, `"editor_status"`) {
		t.Fatalf("wrong filter result: %s", s)
	}
	if !strings.Contains(s, `"schema"`) {
		t.Fatalf("full-mode filtering must preserve schema fields: %s", s)
	}
	if !strings.Contains(s, `"count":1`) {
		t.Fatalf("count must reflect the filtered length: %s", s)
	}
}

// Subcommand --help must print real usage (synopsis + registered flags) and
// return an exit-2 usage error instead of a bare one-liner.
func TestSubCommandHelpPrintsUsage(t *testing.T) {
	rt := newJobRuntime(&scriptedTransport{}, 0)
	var runErr error
	out := captureStderr(t, func() {
		_, runErr = CommandsCommand().Run(rt, []string{"--help"})
	})
	if runErr == nil {
		t.Fatal("--help must surface as a usage error")
	}
	if code := protocol.AsUpipeError(runErr).Code; code != protocol.ExitUsage {
		t.Fatalf("want exit code 2 (ExitUsage), got %d", code)
	}
	for _, want := range []string{
		"Usage: upipe commands [flags] [args]",
		"list commands on the connected Editor or Player",
		"-effect",
		"read_only, stateful, destructive or unknown",
		"-query",
		"-full",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("usage output missing %q:\n%s", want, out)
		}
	}
}

// Sub-subcommand flag sets (e.g. "plugin install") resolve their parent's
// registry entry for the synopsis line.
func TestLookupSubCommandParentFallback(t *testing.T) {
	sc, ok := lookupSubCommand("plugin install")
	if !ok || sc.Name != "plugin" {
		t.Fatalf("want parent `plugin` synopsis fallback, got %+v ok=%v", sc, ok)
	}
	if _, ok := lookupSubCommand("no-such-command"); ok {
		t.Fatal("unknown flag-set name must not resolve")
	}
}

// TestNullWriterDiscardsOutput locks nullWriter's io.Writer contract: it
// reports every byte written (so flag.FlagSet is happy) but produces no
// observable output — it exists solely to silence the flag package's own
// usage/error printing so the cli/commands layers can render their own.
func TestNullWriterDiscardsOutput(t *testing.T) {
	var w nullWriter
	n, err := w.Write([]byte("hello, world"))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if n != len("hello, world") {
		t.Fatalf("Write returned n=%d, want %d", n, len("hello, world"))
	}
}

// TestFirstNonEmpty locks testcmd.go's local firstNonEmpty helper: first
// non-empty argument wins; an all-empty call returns "".
func TestFirstNonEmpty(t *testing.T) {
	if got := firstNonEmpty("", "", "third"); got != "third" {
		t.Fatalf("got %q, want third", got)
	}
	if got := firstNonEmpty("first", "second"); got != "first" {
		t.Fatalf("got %q, want first", got)
	}
	if got := firstNonEmpty("", ""); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
	if got := firstNonEmpty(); got != "" {
		t.Fatalf("got %q, want empty for no args", got)
	}
}
