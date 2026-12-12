package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRejectBadLiveManifest(t *testing.T) {
	for _, input := range []string{`"asset":"Assets/../Other.prefab"`, `"bundleDir":"old"`, `"asset":"Assets/Test.prefab","replacementKind":"invalid"`} {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.json")
		if err := os.WriteFile(path, []byte(`{"playerExe":"test.exe","cases":[{"id":"ui",`+input+`}]}`), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := prepareLivePreview(path, dir); err == nil || !strings.Contains(err.Error(), "case 1") {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}
