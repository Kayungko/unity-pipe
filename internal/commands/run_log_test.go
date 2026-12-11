package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type observedEditorLog struct {
	buffer     bytes.Buffer
	firstWrite chan struct{}
}

func (log *observedEditorLog) Write(p []byte) (int, error) {
	n, err := log.buffer.Write(p)
	select {
	case log.firstWrite <- struct{}{}:
	default:
	}
	return n, err
}

func TestFollowEditorLogStreamsOnceAndFlushesFinalBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "editor.log")
	first := []byte("before completion\r\n")
	last := []byte("完成")
	if err := os.WriteFile(path, first, 0600); err != nil {
		t.Fatal(err)
	}
	log := &observedEditorLog{firstWrite: make(chan struct{}, 1)}
	func() {
		stop := followEditorLog(path, log)
		defer stop()
		select {
		case <-log.firstWrite:
		case <-time.After(5 * time.Second):
			t.Fatal("Editor log was not streamed while the follower was active")
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := file.Write(last)
		closeErr := file.Close()
		if writeErr != nil || closeErr != nil {
			t.Fatalf("append final bytes: write %v, close %v", writeErr, closeErr)
		}
	}()
	if want := string(first) + string(last); log.buffer.String() != want {
		t.Fatalf("streamed %q, want %q", log.buffer.String(), want)
	}
}
