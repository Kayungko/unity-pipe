package commands

import (
	"flag"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type cliSchema struct {
	SchemaVersion int                `json:"schemaVersion"`
	CLIVersion    string             `json:"cliVersion"`
	Commands      []cliCommandSchema `json:"commands"`
}

type cliCommandSchema struct {
	Name                  string          `json:"name"`
	Invocation            []string        `json:"invocation"`
	Aliases               []string        `json:"aliases,omitempty"`
	Description           string          `json:"description"`
	RequiresUnityInstance bool            `json:"requiresUnityInstance"`
	RequiresProjectPath   bool            `json:"requiresProjectPath"`
	AcceptsPlayerPath     bool            `json:"acceptsPlayerPath"`
	Options               []cliFlagSchema `json:"options"`
}

type cliFlagSchema struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Default     any    `json:"default"`
	Required    bool   `json:"required,omitempty"`
	Repeatable  bool   `json:"repeatable,omitempty"`
}

// SchemaCommand exposes the local CLI surface independently of /api/commands.
func SchemaCommand() SubCommand {
	return SubCommand{
		Name: "schema", NoRuntime: true,
		Synopsis: "describe local CLI commands and flags without Unity: upipe schema [COMMAND] --json",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe schema")
			attachShared(fs, rt.Opts)
			// In an advertised batch invocation the separator is part of
			// the command name. Keep trailing schema flags (notably --json).
			if len(args) >= 3 && args[0] == "run" && args[1] == "--" {
				args = append([]string{strings.Join(args[:3], " ")}, args[3:]...)
			}
			rest, err := parseArgs(fs, args)
			if err != nil {
				return nil, usageErr("schema: " + err.Error())
			}
			return describeCLI(strings.Join(rest, " "))
		},
	}
}

func describeCLI(query string) (cliSchema, error) {
	result := cliSchema{SchemaVersion: 1, CLIVersion: Version, Commands: []cliCommandSchema{}}
	add := func(sc SubCommand, invocation []string, batch bool) error {
		waitChild := (query == "wait" || query == "watch") && len(invocation) == 2 && invocation[0] == query
		if query != "" && query != sc.Name && query != strings.Join(invocation, " ") && !waitChild && !slices.Contains(sc.Aliases, query) {
			return nil
		}
		entry, err := describeCLICommand(sc, invocation, batch)
		if err == nil {
			result.Commands = append(result.Commands, entry)
		}
		return err
	}
	for _, sc := range All() {
		invocation := []string{sc.Name}
		switch sc.Name {
		case "watch":
			invocation = []string{"watch", "test"}
		case "workflow":
			invocation = []string{"workflow", "run"}
		case "plugin":
			invocation = []string{"plugin", "install"}
		case "plugin-uninstall":
			invocation = []string{"plugin", "uninstall"}
		}
		if err := add(sc, invocation, false); err != nil {
			return result, err
		}
	}
	for _, sub := range []SubCommand{liveWatchCommand("preview"), liveWatchCommand("workflow"), waitReadyCommand(), waitOperationCommand("compile"), waitOperationCommand("build"), waitOperationCommand("operation"), testStatusCommand("wait test", true), WaitRuntimeCommand()} {
		if err := add(sub, strings.Fields(sub.Name), false); err != nil {
			return result, err
		}
	}
	for _, sub := range []SubCommand{ExecCommand(), TestCommand(), BuildCommand(), previewPackCommand()} {
		invocation := []string{"run", "--", sub.Name}
		sub.Name = strings.Join(invocation, " ")
		sub.Aliases = nil
		if sub.Synopsis == "" {
			sub.Synopsis = "package a Prefab, Sprite, or Material for a dedicated preview Player"
		}
		if err := add(sub, invocation, true); err != nil {
			return result, err
		}
	}
	show := pluginShowCommand()
	if err := add(show, []string{"plugin", "show"}, false); err != nil {
		return result, err
	}
	if len(result.Commands) == 0 {
		return result, usageErr(fmt.Sprintf("schema: unknown local command %q", query))
	}
	return result, nil
}

func describeCLICommand(sc SubCommand, invocation []string, batch bool) (cliCommandSchema, error) {
	entry := cliCommandSchema{
		Name: sc.Name, Invocation: invocation, Aliases: sc.Aliases, Description: sc.Synopsis,
		RequiresUnityInstance: requiresLiveUnity(sc) && !batch,
		RequiresProjectPath:   sc.RequiresProjectPath(),
		AcceptsPlayerPath:     sc.AcceptsPlayerPath(),
		Options:               []cliFlagSchema{},
	}
	var flags *flag.FlagSet
	opts := &options.Options{CaptureHelp: func(fs *flag.FlagSet) { flags = fs }}
	if sc.Name == "version" {
		// Version consumes only the flags parsed by the outer CLI.
		flags = flag.NewFlagSet("version", flag.ContinueOnError)
		options.Attach(flags, opts)
	} else {
		// The same help path as the regular CLI stops at flag parsing,
		// before resolving a project, making a request or starting a process.
		_, _ = sc.Run(&Runtime{Opts: opts}, []string{"--help"})
	}
	if flags == nil {
		return entry, protocol.ErrProtocol("schema: could not read flags for " + sc.Name)
	}
	flags.VisitAll(func(f *flag.Flag) {
		if (batch && !allowsBatchCommandFlag(f.Name)) || (f.Name == "player-path" && !entry.AcceptsPlayerPath) {
			return
		}
		info := describeCLIFlag(f)
		info.Required = requiredCLIFlag(sc.Name, f.Name)
		entry.Options = append(entry.Options, info)
	})
	return entry, nil
}

func requiresLiveUnity(sc SubCommand) bool {
	if sc.Name == "link-xml" || sc.Name == "workflow" || sc.Name == "watch workflow" || sc.Name == "watch preview" || sc.Name == "wait test" || sc.Name == "wait compile" || sc.Name == "wait build" || sc.Name == "wait operation" {
		return true
	}
	if sc.NoRuntime || sc.RequiresProjectPath() {
		return false
	}
	switch sc.Name {
	case "pkg-status", "pkg-install", "asset-guid", "asset-refs", "asset-diff",
		"asset-check", "repo-check", "asset-impact", "asset-summary", "asset-blame",
		"asset-conflict", "asset-conflicts", "asset-resolve", "asset-merge-preview":
		return false
	default:
		return true
	}
}

func requiredCLIFlag(command, flag string) bool {
	switch command {
	case "doctor":
		return flag == "project-path" || flag == "target-dir"
	case "pkg-install":
		return flag == "source"
	case "wait runtime":
		return flag == "condition"
	case "wait operation":
		return flag == "project-path"
	case "wait build":
		return flag == "project-path" || flag == "build-id"
	case "wait compile", "wait test":
		return flag == "run-id" || flag == "project-path"
	case "test-status", "test-cancel":
		return flag == "run-id"
	case "asset-package-inspect", "asset-package-import", "sequence":
		return flag == "file"
	case "report-export":
		return flag == "report-dir" || flag == "output"
	case "asset-package-export":
		return flag == "asset" || flag == "output"
	case "link-xml", "catalog", "open", "wait", "wait ready":
		return flag == "project-path"
	case "run", "compile":
		return flag == "project-path" || flag == "unity"
	case "workflow", "watch workflow", "watch preview":
		return flag == "confirm" || flag == "config" || flag == "project-path" || flag == "output-dir"
	case "watch":
		return flag == "project-path" || flag == "unity" || flag == "output-dir"
	case "build-run":
		return flag == "project-path" || flag == "unity" || flag == "config" || flag == "output-dir"
	case "player-run":
		return flag == "player-exe" || flag == "output-dir"
	case "preview":
		return flag == "player-exe" || flag == "bundle-dir" || flag == "output-path"
	case "preview-batch":
		return flag == "config" || flag == "output-dir"
	case "profiler-compare":
		return flag == "before" || flag == "after"
	case "run -- preview-pack":
		return flag == "asset" || flag == "output-dir" || flag == "confirm"
	default:
		return false
	}
}

func describeCLIFlag(f *flag.Flag) cliFlagSchema {
	entry := cliFlagSchema{Name: f.Name, Description: f.Usage, Type: "string", Default: f.DefValue}
	if _, ok := f.Value.(*multiFlag); ok {
		entry.Default, entry.Repeatable = []string{}, true
		return entry
	}
	if getter, ok := f.Value.(flag.Getter); ok {
		switch value := getter.Get().(type) {
		case bool:
			entry.Type, entry.Default = "boolean", value
		case int, int64, uint, uint64:
			entry.Type, entry.Default = "integer", value
		case float64:
			entry.Type, entry.Default = "number", value
		case time.Duration:
			entry.Type = "duration"
		}
	}
	return entry
}
