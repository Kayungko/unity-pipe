package commands

import (
	"encoding/json"
	"net/url"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestCommandsEffect(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		body string
		code int
	}{
		{"legacy", []string{"--effect", "read_only"}, `{"commands":[{"effect":"read_only"}]}`, 30},
		{"ignored", []string{"--effect", "stateful"}, `{"effect":"destructive","commands":[]}`, 30},
		{"wrong leaf", []string{"--effect", "read_only"}, `{"effect":"read_only","commands":[{"effect":"unknown"}]}`, 30},
		{"missing declaration", []string{"--effect", "read_only", "--group-by", "tag"}, `{"effect":"read_only","groups":[{"commands":[],"children":[{"commands":[{"name":"other"}]}]}]}`, 30},
		{"empty", []string{"--effect", "unknown"}, `{"effect":"unknown","count":0,"commands":[]}`, 0},
		{"grouped", []string{"--group-by", "tag", "--effect", "read_only", "--full", "--tag", "runtime/input", "--query", "A & B"}, `{"effect":"read_only","count":1,"groups":[{"commands":[],"children":[{"commands":[{"name":"demo","effect":"read_only","extra":42}]}]}]}`, 0},
		{"original", []string{"--group-by", "package"}, `{"groups":[]}`, 0},
		{"bad", []string{"--effect", "read"}, "", 2},
		{"blank", []string{"--effect="}, "", 2},
		{"positional", []string{"anything", "--effect", "unknown"}, "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr := &scriptedTransport{steps: []protocol.Response{{StatusCode: 200, Body: []byte(tc.body)}}}
			got, err := CommandsCommand().Run(newJobRuntime(tr, 0), tc.args)
			if tc.code == 0 {
				if err != nil || string(got.(json.RawMessage)) != tc.body {
					t.Fatal(got, err)
				}
			} else if err == nil || protocol.AsUpipeError(err).Code != tc.code {
				t.Fatal(err)
			}
			if tc.code == 2 {
				if tr.calls != 0 {
					t.Fatal(tr.calls)
				}
				return
			}
			u, e := url.Parse(tr.last.Path)
			if e != nil || u.Path != "/api/commands" || tr.last.Method != "GET" {
				t.Fatal(tr.last.Path)
			}
			q := u.Query()
			if tc.name == "grouped" && (q.Get("detail") != "full" || q.Get("group_by") != "tag" ||
				q.Get("tag") != "runtime/input" || q.Get("query") != "A & B" || q.Get("effect") != "read_only") {
				t.Fatal(q)
			}
			if tc.name == "original" && q.Has("effect") {
				t.Fatal(q)
			}
			if tr.calls != 1 {
				t.Fatal(tr.calls)
			}
		})
	}
}
