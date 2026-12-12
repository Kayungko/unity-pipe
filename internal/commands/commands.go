package commands

import (
	"encoding/json"
	"flag"
	"strings"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

// CommandsCommand lists the command surface exposed by the connected editor
// instance (GET /api/commands). This is the dynamic discovery mechanism: new
// server commands appear here without any client change.
func CommandsCommand() SubCommand {
	return SubCommand{
		Name:     "commands",
		Aliases:  []string{"command-list"},
		Synopsis: "list commands on the connected Editor or Player [--group-by flat|tag|package] [--tag <subtree>] [--effect <effect>]",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe commands")
			full := fs.Bool("full", false, "include parameter JSON schemas (default: compact index)")
			query := fs.String("query", "", "case-insensitive substring filter on name/description/tags")
			group := fs.String("group-by", "flat", "flat command list, tag tree, or package groups")
			tag := fs.String("tag", "", "filter to a tag subtree")
			effect := fs.String("effect", "", "filter by declared effect: read_only, stateful, destructive or unknown (Pipeline 0.6.0-2022.45+)")
			attachShared(fs, rt.Opts)
			if err := fs.Parse(args); err != nil {
				return nil, usageErr("commands: " + err.Error())
			}
			if fs.NArg() != 0 {
				return nil, usageErr("commands: use --query to search by name")
			}
			switch *group {
			case "flat", "tag", "package":
			default:
				return nil, usageErr("commands: --group-by must be flat, tag, or package")
			}
			effectSet := false
			fs.Visit(func(f *flag.Flag) { effectSet = effectSet || f.Name == "effect" })
			if effectSet {
				switch *effect {
				case "read_only", "stateful", "destructive", "unknown":
					return rt.Client.CommandCatalogByEffect(*group, *tag, *query, *full, *effect)
				default:
					return nil, usageErr("commands: --effect must be read_only, stateful, destructive, or unknown")
				}
			}
			if *group != "flat" || *tag != "" {
				return rt.Client.CommandCatalog(*group, *tag, *query, *full)
			}

			if *full {
				raw, err := rt.Client.ListCommandsFull()
				if err != nil {
					return nil, err
				}
				if *query != "" {
					raw, err = filterFullCommands(raw, *query)
					if err != nil {
						return nil, err
					}
				}
				return raw, nil
			}
			list, err := rt.Client.ListCommands()
			if err != nil {
				return nil, err
			}
			if *query != "" {
				filterCommandSpecs(list, *query)
			}
			return list, nil
		},
	}
}

// CommandHelp shows the exact schema advertised by the running instance.
func CommandHelp() SubCommand {
	return SubCommand{
		Name:     "help",
		Synopsis: "show command parameters or browse a tag subtree: upipe help <name> [--group <tag>] [--inputs]",
		Run: func(rt *Runtime, args []string) (any, error) {
			fs := newFlagSet("upipe help")
			group := fs.String("group", "", "scope lookup or browse to a tag subtree")
			inputs := fs.Bool("inputs", false, "decode a named command's schema into inputSchema, alongside parameters and defaults")
			attachShared(fs, rt.Opts)
			rest, err := parseArgs(fs, args)
			if err != nil {
				return nil, usageErr("help: " + err.Error())
			}
			if len(rest) == 0 && *group != "" && !*inputs {
				return rt.Client.CommandCatalog("tag", *group, "", false)
			}
			if len(rest) != 1 {
				return nil, usageErr("help: provide one command name from upipe commands")
			}
			var raw json.RawMessage
			if *group == "" {
				raw, err = rt.Client.ListCommandsFull()
			} else {
				raw, err = rt.Client.CommandCatalog("flat", *group, "", true)
			}
			if err != nil {
				return nil, err
			}
			body, err := decodeFullCommandList(raw)
			if err != nil {
				return nil, err
			}
			for _, entry := range body.Commands {
				var command protocol.CommandSpec
				if err := json.Unmarshal(entry, &command); err == nil && command.Name == rest[0] {
					if *inputs {
						return commandInputs(entry)
					}
					return entry, nil
				}
			}
			return nil, usageErr("help: unknown command " + rest[0])
		},
	}
}

// Decode only the schema wrapper. RawMessage preserves integer defaults, unknown
// package extensions and the distinction between an omitted and a null default.
func commandInputs(entry json.RawMessage) (json.RawMessage, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(entry, &fields); err != nil {
		return nil, protocol.ErrProtocol("help: malformed command entry")
	}
	raw := fields["schema"]
	if len(raw) > 0 && raw[0] == '"' {
		var schema string
		if err := json.Unmarshal(raw, &schema); err != nil {
			return nil, protocol.ErrProtocol("help: malformed schema string")
		}
		raw = json.RawMessage(schema)
	}
	var shape struct {
		Type       string                     `json:"type"`
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil || shape.Type != "object" || shape.Properties == nil {
		return nil, protocol.ErrProtocol("help: missing or invalid command input schema")
	}
	delete(fields, "schema")
	fields["inputSchema"] = raw
	return json.Marshal(fields)
}

// filterCommandSpecs drops entries not matching q (case-insensitive substring
// on name, description or tags) in place and rewrites Count to match; Total
// keeps the server-reported total.
func filterCommandSpecs(list *protocol.CommandsResponse, q string) {
	q = strings.ToLower(q)
	kept := make([]protocol.CommandSpec, 0, len(list.Commands))
	for _, c := range list.Commands {
		if specMatchesQuery(c, q) {
			kept = append(kept, c)
		}
	}
	list.Commands = kept
	list.Count = len(kept)
}

// specMatchesQuery reports whether a compact command entry matches the already
// lower-cased query.
func specMatchesQuery(c protocol.CommandSpec, q string) bool {
	if strings.Contains(strings.ToLower(c.Name), q) ||
		strings.Contains(strings.ToLower(c.Description), q) {
		return true
	}
	for _, t := range c.Tags {
		if strings.Contains(strings.ToLower(t), q) {
			return true
		}
	}
	return false
}

// filterFullCommands applies the same query to a full (--full) raw response.
// Entries are handled as raw JSON so unknown schema fields survive untouched.
func filterFullCommands(raw json.RawMessage, q string) (json.RawMessage, error) {
	body, err := decodeFullCommandList(raw)
	if err != nil {
		return nil, err
	}
	lq := strings.ToLower(q)
	kept := make([]json.RawMessage, 0, len(body.Commands))
	for _, entry := range body.Commands {
		var c protocol.CommandSpec
		if err := json.Unmarshal(entry, &c); err != nil {
			continue // tolerate malformed entries: keep them out, don't fail
		}
		if specMatchesQuery(c, lq) {
			kept = append(kept, entry)
		}
	}
	out, err := json.Marshal(map[string]any{
		"commands": kept,
		"total":    body.Total,
		"count":    len(kept),
	})
	if err != nil {
		return nil, protocol.ErrProtocol("commands: " + err.Error())
	}
	return out, nil
}

type fullCommandList struct {
	Commands []json.RawMessage `json:"commands"`
	Total    int               `json:"total"`
}

func decodeFullCommandList(raw json.RawMessage) (fullCommandList, error) {
	var body fullCommandList
	if err := json.Unmarshal(raw, &body); err != nil {
		return body, protocol.ErrProtocol("commands: malformed full index: " + err.Error())
	}
	return body, nil
}
