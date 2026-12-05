package commands

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestAsyncTestStatusChecksRunIdentityBeforeExport(t *testing.T) {
	st := &scriptedTransport{steps: []protocol.Response{
		execResp(`{"success":true,"result":{"status":"completed","runId":"next","summary":{"total":1,"failed":0}}}`),
	}}
	output := filepath.Join(t.TempDir(), "tests.xml")
	_, err := TestStatusCommand().Run(newJobRuntime(st, time.Second), []string{"--run-id", "original", "--nunit", output})
	if err == nil || protocol.AsUpipeError(err).Code != protocol.ExitProtocol {
		t.Fatalf("unexpected result: %v", err)
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("wrong run wrote NUnit output: %v", err)
	}
	if st.calls != 1 || !strings.Contains(string(st.last.Body), `"run_id":"original"`) {
		t.Fatalf("wrong request: %s", st.last.Body)
	}
}

func TestAsyncTestStatusPreservesTerminalResult(t *testing.T) {
	for _, scenario := range []struct {
		status string
		code   int
	}{
		{"running", 0}, {"cancelled", 22}, {"timed_out", 21}, {"interrupted", 20},
	} {
		t.Run(scenario.status, func(t *testing.T) {
			report := `{"status":"` + scenario.status + `","runId":"current"}`
			st := &scriptedTransport{steps: []protocol.Response{
				execResp(`{"success":true,"result":` + report + `}`),
			}}
			data, err := TestStatusCommand().Run(newJobRuntime(st, time.Second), []string{"--run-id", "current"})
			if scenario.code != 0 {
				if err == nil || protocol.AsUpipeError(err).Code != scenario.code {
					t.Fatalf("result %v, want exit %d", err, scenario.code)
				}
				data = protocol.AsUpipeError(err).Data
			} else if err != nil {
				t.Fatal(err)
			}
			if body, ok := data.(json.RawMessage); !ok || string(body) != report {
				t.Fatalf("snapshot lost: %v", data)
			}
		})
	}
}
