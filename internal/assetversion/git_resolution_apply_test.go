package assetversion

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestInstallResolutionRestoresAssetWhenIndexCommitFails(t *testing.T) {
	dir := t.TempDir()
	asset := filepath.Join(dir, "Conflict.prefab")
	original := []byte("original conflict")
	if err := os.WriteFile(asset, original, 0600); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(dir, "occupied-index")
	if err := os.Mkdir(index, 0700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, "index.lock")
	if err := os.WriteFile(lock, []byte("new index"), 0600); err != nil {
		t.Fatal(err)
	}
	state := resolutionState{project: dir, name: "Conflict.prefab", index: index, original: original, permissions: 0600}
	status, backup, err := installResolution(state, []byte("resolved asset"), "100644", func() error { return os.Rename(lock, index) })
	if err == nil || status != "rolled_back" || backup != "" {
		t.Fatalf("status %q, recovery %q, error %v", status, backup, err)
	}
	actual, err := os.ReadFile(asset)
	if err != nil || !bytes.Equal(actual, original) {
		t.Fatalf("asset after rollback = %q, error %v", actual, err)
	}
	files, err := filepath.Glob(filepath.Join(dir, ".upipe-resolve-*"))
	if err != nil || len(files) != 0 {
		t.Fatalf("transaction temp files = %v, error %v", files, err)
	}
}
