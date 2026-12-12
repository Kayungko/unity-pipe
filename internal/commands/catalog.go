package commands

import (
	"encoding/json"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

type catalogSource struct {
	Available bool                 `json:"available"`
	Commands  json.RawMessage      `json:"catalog,omitempty"`
	Failure   *protocol.UpipeError `json:"error,omitempty"`
}

func inspectSource(client protocol.PipelineClient, source protocol.DescriptorSource, inputs bool) catalogSource {
	client.Source = source
	raw, err := client.ListCommandsFull()
	if err == nil {
		raw, err = catalogEntries(raw, inputs)
	}
	if err != nil {
		return catalogSource{Failure: protocol.AsUpipeError(err)}
	}
	return catalogSource{Available: true, Commands: raw}
}

// Use the same input contract as help --inputs, without an extra request for
// each command. Preserve source-specific extensions and large integer defaults.
func catalogEntries(raw json.RawMessage, inputs bool) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	var entries []json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || json.Unmarshal(fields["commands"], &entries) != nil || entries == nil {
		return nil, protocol.ErrProtocol("catalog: expected a commands array")
	}
	if !inputs {
		return raw, nil
	}
	for i, entry := range entries {
		var header struct{ Name string }
		if json.Unmarshal(entry, &header) != nil || header.Name == "" {
			return nil, protocol.ErrProtocol("catalog: missing command name")
		}
		decoded, err := commandInputs(entry)
		if err != nil {
			return nil, protocol.ErrProtocol("catalog: invalid input schema for " + header.Name)
		}
		entries[i] = decoded
	}
	commands, err := json.Marshal(entries)
	if err != nil {
		return nil, err
	}
	fields["commands"] = commands
	return json.Marshal(fields)
}

// CatalogCommand retains each endpoint's own effects and parameter definitions.
// A missing endpoint must not hide local capabilities or another live source.
func CatalogCommand() SubCommand {
	return SubCommand{Name: "catalog", Synopsis: "discover local CLI, project Editor and optional Player capabilities together", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe catalog")
		player := fs.String("include-player", "", "development Player working directory")
		inputs := fs.Bool("inputs", false, "decode Editor and Player schemas into inputSchema as in help --inputs")
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil || len(rest) > 0 || rt.Opts.ProjectPath == "" || rt.Opts.Timeout < 0 {
			return nil, usageErr("catalog: --project-path DIR [--include-player DIR] [--inputs]")
		}
		local, err := describeCLI("")
		if err != nil {
			return nil, err
		}
		result := map[string]any{"schemaVersion": 1, "cli": local, "editor": inspectSource(*rt.Client, rt.Client.Source, *inputs),
			"waitFor": map[string]string{"recompile": "wait compile --run-id", "build": "wait build --build-id", "run_tests": "wait test --run-id", "receipt": "wait operation --from"}}
		if *player != "" {
			source, err := PlayerPortFileSource(*player)
			if err != nil {
				return nil, err
			}
			result["player"] = inspectSource(*rt.Client, source, *inputs)
		}
		return result, nil
	}}
}
