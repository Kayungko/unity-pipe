package commands

import (
	"github.com/Kayungko/unity-pipe/internal/protocol"
	"os"
	"path/filepath"
	"testing"
)

func TestLinkXMLNeverOverwrites(t *testing.T) {
	rt := newRecompileRuntime(&scriptedExecTransport{steps: []protocol.Response{execResp(`{"success":true,"result":{"xml":"<linker/>","stats":"test"}}`)}})
	file := filepath.Join(t.TempDir(), "link.xml")
	run := func(flag string) error { _, err := LinkXMLCommand().Run(rt, []string{flag, file}); return err }
	if err := run("--output"); err != nil {
		t.Fatal(err)
	}
	if err := run("--check"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if run("--output") == nil {
		t.Fatal("overwrote existing file")
	}
	if err := run("--check"); err == nil || protocol.AsUpipeError(err).Code != 20 {
		t.Fatalf("missing comparison failure: %v", err)
	}
}
