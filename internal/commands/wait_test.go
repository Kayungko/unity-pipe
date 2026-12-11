package commands

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestWaitReadyChecksMainThreadGateAcrossReload(t *testing.T) {
	project := t.TempDir()
	ready := func(count string) protocol.Response {
		return execResp(`{"phase":"ready","editorState":{"codeLoadCount":` + count + `}}`)
	}
	transport := &scriptedExecTransport{steps: []protocol.Response{
		ready("1"), ready("1"),
		execResp(`{"success":true,"result":{"status":"transitioning"}}`),
		execResp(`{"phase":"reloading","editorState":{"codeLoadCount":1}}`),
		ready("2"), ready("2"),
		execResp(`{"success":true,"result":{"status":"matched"}}`), ready("2"),
	}}
	rt := &Runtime{ProjectPath: project, Client: &protocol.PipelineClient{
		Transport: transport,
		Source: func() (*protocol.InstanceDescriptor, error) {
			return &protocol.InstanceDescriptor{ProjectPath: project, Pid: os.Getpid(), Port: 7810, Mode: "editor", EvalToken: "test"}, nil
		},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := waitEditorReady(ctx, rt, -1)
	if err != nil || result.Phase != "ready" || result.CodeLoadCount == nil || *result.CodeLoadCount != 2 || transport.calls != 8 {
		t.Fatalf("readiness after reload: %+v, %v after %d requests", result, err, transport.calls)
	}
}
