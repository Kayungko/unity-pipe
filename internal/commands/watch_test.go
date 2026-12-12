package commands

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchDebouncesAndConsumesChanges(t *testing.T) {
	start := time.Unix(100, 0)
	quiet := 750 * time.Millisecond
	initial := map[string]watchedFile{"Test.cs": {size: 10}}
	firstSave := map[string]watchedFile{"Test.cs": {size: 11}}
	secondSave := map[string]watchedFile{"Test.cs": {size: 12}}
	state := watchChanges{files: initial}
	for _, step := range []struct {
		after time.Duration
		files map[string]watchedFile
		ready bool
	}{
		{0, initial, false},
		{time.Second, firstSave, false},
		{1500 * time.Millisecond, secondSave, false},
		{1750 * time.Millisecond, secondSave, false},
		{2250 * time.Millisecond, secondSave, true},
		{3 * time.Second, secondSave, false},
		{4 * time.Second, firstSave, false},
		{5 * time.Second, firstSave, true},
	} {
		if got := state.ready(step.files, start.Add(step.after), quiet); got != step.ready {
			t.Fatalf("ready at %s = %t, want %t", step.after, got, step.ready)
		}
	}
}

func TestWatchSnapshotTracksAuthoringFiles(t *testing.T) {
	project := t.TempDir()
	for _, name := range []string{
		"Assets/Subfolder/Test.cs",
		"Assets/Tests.asmdef",
		"Assets/Texture.png",
		"Packages/manifest.json",
		"Packages/test-package/package.json",
		"Packages/packages-lock.json",
		"Library/Generated.cs",
		"Logs/round-001/nunit.xml",
	} {
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	all, err := scanWatchFiles(context.Background(), project, true)
	if err != nil || len(all) != 5 || all[filepath.Join(project, "Assets", "Texture.png")].size == 0 {
		t.Fatalf("assets=%v %v", all, err)
	}
	want := []string{"Assets/Subfolder/Test.cs", "Assets/Tests.asmdef", "Packages/manifest.json", "Packages/test-package/package.json"}
	files, err := readWatchFiles(context.Background(), project)
	if err != nil || len(files) != len(want) {
		t.Fatalf("snapshot = %v, error = %v", files, err)
	}
	for _, name := range want {
		path := filepath.Join(project, filepath.FromSlash(name))
		if files[path].size != int64(len(name)) {
			t.Fatalf("snapshot missed %s", name)
		}
	}
}
