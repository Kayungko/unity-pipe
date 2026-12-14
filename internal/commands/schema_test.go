package commands

import (
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestSchemaUsesLocalCommandFlags(t *testing.T) {
	schema, err := describeCLI("")
	if err != nil || len(schema.Commands) != len(All())+13 {
		t.Fatalf("incomplete schema: %d commands, %v", len(schema.Commands), err)
	}
	byName := make(map[string]cliCommandSchema, len(schema.Commands))
	for _, command := range schema.Commands {
		byName[command.Name] = command
	}
	watch := byName["watch"]
	if len(watch.Invocation) != 2 || watch.Invocation[1] != "test" || watch.RequiresUnityInstance || !watch.RequiresProjectPath {
		t.Fatalf("wrong watch invocation: %+v", watch)
	}
	for _, item := range []struct {
		command, flag, typ string
		value              any
		required           bool
	}{
		{"watch", "debounce", "duration", "750ms", false},
		{"watch", "filter", "string", "", false},
		{"wait ready", "after-code-load", "integer", -1, false},
		{"wait test", "run-id", "string", "", true},
		{"wait runtime", "condition", "string", "", true},
		{"sequence", "file", "string", "", true},
		{"sequence", "report-dir", "string", "", false},
		{"report-export", "report-dir", "string", "", true},
		{"report-export", "output", "string", "", true},
		{"report-export", "include-logs", "boolean", false, false},
		{"commands", "effect", "string", "", false},
		{"help", "inputs", "boolean", false, false},
		{"build-run", "settle-frames", "integer", 0, false},
		{"player-run", "player-exe", "string", "", true},
		{"player-run", "settle-frames", "integer", 0, false},
		{"preview-batch", "html", "boolean", false, false},
		{"preview-batch", "reuse-player", "boolean", false, false},
		{"preview", "clip", "string", "", false},
		{"preview", "capture-node", "string", "", false},
		{"preview", "time", "number", float64(0), false},
		{"run -- preview-pack", "asset", "string", "", true},
	} {
		option, found := schemaOption(byName[item.command], item.flag)
		if !found || option.Type != item.typ || option.Default != item.value || option.Required != item.required {
			t.Errorf("%s --%s: %+v", item.command, item.flag, option)
		}
	}
	if !byName["commands"].RequiresUnityInstance || !byName["commands"].AcceptsPlayerPath || byName["pkg-install"].RequiresUnityInstance {
		t.Fatal("wrong live-instance metadata")
	}
	if option, ok := schemaOption(byName["run -- build"], "scene"); !ok || !option.Repeatable {
		t.Fatal("nested build lost its repeatable scene flag")
	}
	if _, ok := schemaOption(byName["run -- build"], "no-wait"); ok {
		t.Fatal("schema exposed a flag rejected by batchmode")
	}
}

func TestSchemaFiltersCanonicalNamesAndInvocations(t *testing.T) {
	for _, tc := range []struct{ key, name string }{
		{"workflow run", "workflow"}, {"watch preview", "watch preview"}, {"watch workflow", "watch workflow"}, {"catalog", "catalog"}, {"watch test", "watch"}, {"plugin install", "plugin"}, {"pkg", "pkg-status"},
		{"plugin uninstall", "plugin-uninstall"}, {"plugin show", "plugin show"},
		{"run -- preview-pack", "run -- preview-pack"},
		{"wait ready", "wait ready"}, {"wait test", "wait test"},
		{"wait runtime", "wait runtime"},
	} {
		result, err := describeCLI(tc.key)
		if err != nil || len(result.Commands) != 1 || result.Commands[0].Name != tc.name {
			t.Errorf("%q returned %v, %v", tc.key, result, err)
		}
	}
	if _, err := describeCLI("unknown-command"); err == nil || protocol.AsUpipeError(err).Code != protocol.ExitUsage {
		t.Fatalf("unknown command should produce a usage error: %v", err)
	}
}

func schemaOption(command cliCommandSchema, name string) (cliFlagSchema, bool) {
	for _, option := range command.Options {
		if option.Name == name {
			return option, true
		}
	}
	return cliFlagSchema{}, false
}
