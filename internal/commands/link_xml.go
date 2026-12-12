package commands

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func LinkXMLCommand() SubCommand {
	return SubCommand{Name: "link-xml", Synopsis: "generate or verify the development Player Method Reload linker descriptor", Run: func(rt *Runtime, args []string) (any, error) {
		fs := newFlagSet("upipe link-xml")
		output := fs.String("output", "", "write to a new XML file")
		check := fs.String("check", "", "compare SHA256 with a local XML file")
		attachShared(fs, rt.Opts)
		rest, err := parseArgs(fs, args)
		if err != nil || len(rest) != 0 || (*output == "") == (*check == "") {
			return nil, usageErr("link-xml: provide exactly one of --output or --check")
		}
		reply, err := rt.execSimple("method_reload_link_xml", map[string]any{})
		if err != nil {
			return nil, err
		}
		var data struct{ XML, Stats string }
		if json.Unmarshal(protocol.UnwrapJSONString(reply.Result), &data) != nil || data.XML == "" {
			return nil, protocol.ErrProtocol("missing Method Reload linker descriptor")
		}
		raw := []byte(data.XML)
		sum := sha256.Sum256(raw)
		result := map[string]any{"stats": data.Stats, "sha256": fmt.Sprintf("%x", sum), "bytes": len(raw)}
		if *check != "" {
			body, err := os.ReadFile(*check)
			if err != nil {
				return nil, usageErr("link-xml: " + err.Error())
			}
			actual := sha256.Sum256(body)
			result["file"] = *check
			result["matches"] = sum == actual
			result["actualSha256"] = fmt.Sprintf("%x", actual)
			if sum != actual {
				failure := batchErr("LinkXmlMismatch", "linker descriptor differs from the current Editor output")
				failure.Data = result
				return nil, failure
			}
		} else {
			f, err := os.OpenFile(*output, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				return nil, usageErr("link-xml: " + err.Error())
			}
			_, err = f.Write(raw)
			if closeErr := f.Close(); err == nil {
				err = closeErr
			}
			if err != nil {
				_ = os.Remove(*output)
				return nil, err
			}
			result["file"] = *output
		}
		return result, nil
	}}
}
