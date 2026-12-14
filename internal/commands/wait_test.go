package commands

import (
	"context"
	"encoding/json"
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

func TestWaitReadyStatusDuringReload(t *testing.T) {
	project := t.TempDir()
	bad := protocol.Response{StatusCode: 400, Body: []byte("Bad Request")}
	good := execResp(`{"phase":"ready","editorState":{"codeLoadCount":2}}`)
	matched := execResp(`{"success":true,"result":{"status":"matched"}}`)
	for _, tc := range []struct {
		name  string
		steps []protocol.Response
		code  int
	}{
		{"one bare status 400", []protocol.Response{bad, good, good, matched, good}, 0},
		{"final probe 400", []protocol.Response{good, good, matched, bad, good, good, matched, good}, 0},
		{"persistent 400", []protocol.Response{bad, bad}, 20},
		{"reported error", []protocol.Response{{StatusCode: 400, Body: []byte(`{"error":"invalid status"}`)}}, 20},
		{"main thread failure", []protocol.Response{good, good, bad}, 20},
		{"authentication", []protocol.Response{{StatusCode: 401}}, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tr := &scriptedExecTransport{steps: tc.steps}
			rt := &Runtime{ProjectPath: project, Client: &protocol.PipelineClient{Transport: tr, Source: func() (*protocol.InstanceDescriptor, error) {
				return &protocol.InstanceDescriptor{ProjectPath: project, Pid: os.Getpid(), Port: 7810, Mode: "editor", EvalToken: "test"}, nil
			}}}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			out, err := waitEditorReady(ctx, rt, -1)
			code := 0
			if err != nil {
				code = protocol.AsUpipeError(err).Code
			}
			if code != tc.code || tr.calls != len(tc.steps) || (code == 0 && out.Phase != "ready") {
				t.Fatalf("code=%d, calls=%d, phase=%s, error=%v", code, tr.calls, out.Phase, err)
			}
		})
	}
}

func TestCompileWaitsForNewDomainBeforeReturning(t *testing.T) {
	project := t.TempDir()
	old := protocol.InstanceDescriptor{ProjectPath: project, Pid: os.Getpid(), Mode: "editor", Port: 7801, EvalToken: "test", StartedAt: time.Now()}
	good := execResp(`{"phase":"ready","editorState":{"codeLoadCount":2}}`)
	tr := &scriptedExecTransport{steps: []protocol.Response{
		execResp(`{"success":true,"result":{"status":"compiling","runId":"r"}}`),
		execResp(`{"success":true,"result":{"status":"completed","runId":"r","failed":false}}`),
		good, good, good, good, execResp(`{"success":true,"result":{"status":"matched"}}`), good,
	}}
	rt := newRecompileRuntime(tr)
	rt.Opts.Timeout = 4 * time.Second
	rt.ProjectPath = project
	rt.Client.Source = func() (*protocol.InstanceDescriptor, error) {
		d := old
		if tr.calls >= 4 {
			d.StartedAt = d.StartedAt.Add(time.Second)
		}
		return &d, nil
	}
	_, err := RecompileCommand().Run(rt, nil)
	if err != nil || tr.calls != 8 {
		t.Fatalf("err=%v calls=%d", err, tr.calls)
	}
}

func TestStrictWarningWaitsForReloadButCompilerErrorDoesNot(t *testing.T) {
	for _, tc := range []struct {
		name      string
		errors    string
		wantCalls int
	}{
		{"warning", "[]", 9},
		{"compiler error and warning", `["CS0103"]`, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := t.TempDir()
			before := protocol.InstanceDescriptor{ProjectPath: project, Pid: os.Getpid(), Mode: "editor", Port: 7801, EvalToken: "fixture", StartedAt: time.Now()}
			ready := execResp(`{"phase":"ready","editorState":{"codeLoadCount":2}}`)
			detail := `{"status":"completed","runId":"r","failed":true,"errors":` + tc.errors + `,"warnings":[{"code":"CS1030"}]}`
			tr := &scriptedExecTransport{steps: []protocol.Response{
				execResp(`{"commands":[{"name":"recompile","parameters":[{"name":"strict"}]}]}`),
				execResp(`{"success":true,"result":{"status":"triggered","runId":"r"}}`),
				execResp(`{"success":true,"result":` + detail + `}`),
				ready, ready, ready, ready, execResp(`{"success":true,"result":{"status":"matched"}}`), ready,
			}}
			rt := newRecompileRuntime(tr)
			rt.Opts.Timeout = 4 * time.Second
			rt.ProjectPath = project
			rt.Client.Source = func() (*protocol.InstanceDescriptor, error) {
				d := before
				if tr.calls >= 5 {
					d.StartedAt = d.StartedAt.Add(time.Second)
				}
				return &d, nil
			}
			got, err := RecompileCommand().Run(rt, []string{"--strict"})
			if got != nil || err == nil || tr.calls != tc.wantCalls {
				t.Fatalf("got=%v err=%v calls=%d, want command failure after %d calls", got, err, tr.calls, tc.wantCalls)
			}
			failure := protocol.AsUpipeError(err)
			data, ok := failure.Data.(json.RawMessage)
			if failure.Code != protocol.ExitCommandFailed || !ok || string(data) != detail {
				t.Fatalf("lost compiler diagnostics: %+v", failure)
			}
		})
	}
}

func TestOldDomainFailedWithoutReload(t *testing.T) {
	project := t.TempDir()
	desc := &protocol.InstanceDescriptor{ProjectPath: project, Pid: os.Getpid(), Mode: "batchmode", Port: 7801, EvalToken: "test", StartedAt: time.Now()}
	tr := &scriptedExecTransport{steps: []protocol.Response{execResp(`{"phase":"compile_failed"}`)}}
	rt := newRecompileRuntime(tr)
	rt.ProjectPath = project
	rt.Client.Source = func() (*protocol.InstanceDescriptor, error) { return desc, nil }
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := waitEditorGeneration(ctx, rt, -1, desc)
	if err == nil || protocol.AsUpipeError(err).Code != 20 {
		t.Fatalf("err=%v", err)
	}
}
