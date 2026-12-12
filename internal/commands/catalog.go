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

func inspectSource(client protocol.PipelineClient, source protocol.DescriptorSource) catalogSource {
	client.Source = source
	raw, err := client.ListCommandsFull()
	if err == nil && !json.Valid(raw) {
		err = protocol.ErrProtocol("invalid command catalog")
	}
	if err != nil {
		return catalogSource{Failure: protocol.AsUpipeError(err)}
	}
	return catalogSource{Available: true, Commands: raw}
}

// CatalogCommand retains each endpoint's own effects and parameter definitions.
// A missing endpoint must not hide local capabilities or another live source.
func CatalogCommand() SubCommand {
	return SubCommand{Name: "catalog", Synopsis: "discover local CLI, project Editor and optional Player capabilities together", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe catalog")
		player := fs.String("include-player", "", "development Player working directory")
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil || len(rest) > 0 || rt.Opts.ProjectPath == "" || rt.Opts.Timeout < 0 {
			return nil, usageErr("catalog: --project-path DIR [--include-player DIR]")
		}
		local, err := describeCLI("")
		if err != nil {
			return nil, err
		}
		result := map[string]any{"schemaVersion": 1, "cli": local, "editor": inspectSource(*rt.Client, rt.Client.Source),
			"waitFor": map[string]string{"recompile": "wait compile --run-id", "build": "wait build --build-id", "run_tests": "wait test --run-id", "receipt": "wait operation --from"}}
		if *player != "" {
			source, err := PlayerPortFileSource(*player)
			if err != nil {
				return nil, err
			}
			result["player"] = inspectSource(*rt.Client, source)
		}
		return result, nil
	}}
}
