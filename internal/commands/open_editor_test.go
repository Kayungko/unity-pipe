package commands

import (
	"context"
	"os"
	"testing"

	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestEditorLaunchLockAllowsOnlyOneOwner(t *testing.T) {
	project := t.TempDir()
	release, held, err := tryEditorLaunchLock(project)
	if err != nil || held {
		t.Fatalf("first lock: held=%v err=%v", held, err)
	}
	defer func() {
		if release != nil {
			_ = release()
		}
	}()
	if _, held, err := tryEditorLaunchLock(project); err != nil || !held {
		t.Fatalf("second lock: held=%v err=%v", held, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := waitForEditorLaunchLock(ctx, project, nil); protocol.AsUpipeError(err).Code != protocol.ExitJobCancelled {
		t.Fatalf("cancelled waiter: %v", err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	release, held, err = tryEditorLaunchLock(project)
	if err != nil || held {
		t.Fatalf("lock after release: held=%v err=%v", held, err)
	}
}

func TestOpenIdentifiesTheProjectFromTheDescriptor(t *testing.T) {
	project := t.TempDir()
	desc := &protocol.InstanceDescriptor{ProjectPath: project, Pid: os.Getpid(), Mode: "editor", EvalToken: "test"}
	source := func() (*protocol.InstanceDescriptor, error) { return desc, nil }
	if found, err := activeEditorDescriptor(source, project); err != nil || found != desc {
		t.Fatalf("matching project: %v %v", found, err)
	}
	if _, err := activeEditorDescriptor(source, t.TempDir()); err == nil || protocol.AsUpipeError(err).Code != protocol.ExitProtocol {
		t.Fatalf("descriptor for a different project should fail: %v", err)
	}
}
