package commands

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestTestCancelRejectsLegacyCatalogBeforeMutation(t *testing.T) {
	transport := &scriptedTransport{steps: []protocol.Response{
		execResp(`{"commands":[{"name":"cancel_tests","parameters":[]}]}`),
	}}
	_, err := TestCancelCommand().Run(newJobRuntime(transport, time.Second), []string{"--run-id", "current"})
	if failure := protocol.AsUpipeError(err); failure == nil || failure.Code != protocol.ExitProtocol {
		t.Fatalf("result %v, want unsupported package", err)
	}
	if transport.calls != 1 || transport.last.Method != "GET" {
		t.Fatalf("legacy package received %d requests ending with %s", transport.calls, transport.last.Method)
	}
}

func TestTestCancelDoesNotReplayLostReceipt(t *testing.T) {
	catalog := &scriptedTransport{steps: []protocol.Response{
		execResp(`{"commands":[{"name":"cancel_tests","parameters":[{"name":"run_id"}]}]}`),
	}}
	transport := &lostTestCancelReceipt{scriptedTransport: catalog}
	rt := newJobRuntime(catalog, time.Second)
	rt.Client.Transport = transport
	_, err := TestCancelCommand().Run(rt, []string{"--run-id", "current"})
	failure := protocol.AsUpipeError(err)
	if failure == nil || failure.Code != protocol.ExitConnectionLost || failure.Retryable {
		t.Fatalf("result %v, want a non-retryable connection loss", err)
	}
	if details, ok := failure.Data.(map[string]string); !ok || details["outcome"] != "unknown" {
		t.Fatalf("result details %v, want outcome unknown", failure.Data)
	}
	if transport.posts != 1 || !strings.Contains(string(transport.request.Body), `"run_id":"current"`) {
		t.Fatalf("cancel called %d times with %s", transport.posts, transport.request.Body)
	}
}

type lostTestCancelReceipt struct {
	*scriptedTransport
	posts   int
	request protocol.Request
}

func (transport *lostTestCancelReceipt) Do(request protocol.Request) (protocol.Response, error) {
	if request.Method == "POST" {
		transport.posts++
		transport.request = request
		return protocol.Response{}, io.ErrUnexpectedEOF
	}
	return transport.scriptedTransport.Do(request)
}
