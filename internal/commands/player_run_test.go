package commands

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveIL2CPPPlayerRequiresCompleteBuild(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "Demo Player.exe")
	metadata := filepath.Join(dir, "Demo Player_Data", "il2cpp_data", "Metadata", "global-metadata.dat")
	for _, file := range []string{exe, filepath.Join(dir, "UnityPlayer.dll")} {
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := resolveIL2CPPPlayer(exe); err == nil || !strings.Contains(err.Error(), "GameAssembly.dll") {
		t.Fatalf("missing GameAssembly.dll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "GameAssembly.dll"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveIL2CPPPlayer(exe); err == nil || !strings.Contains(err.Error(), "global-metadata.dat") {
		t.Fatalf("missing metadata: %v", err)
	}
	if err := os.MkdirAll(filepath.Dir(metadata), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(metadata, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveIL2CPPPlayer(exe); err != nil {
		t.Fatal(err)
	}
}

func TestPlayerRunOutputStaysOutsideTheBuild(t *testing.T) {
	root := t.TempDir()
	build := filepath.Join(root, "build")
	if err := os.MkdirAll(filepath.Join(build, "nested"), 0755); err != nil {
		t.Fatal(err)
	}
	// player-run passes the resolved Player directory, even when the caller's
	// output path uses a short Windows path or a symlinked temporary directory.
	resolvedBuild, err := filepath.EvalSymlinks(build)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePlayerOutput(filepath.Join(build, "nested", "capture"), resolvedBuild); err == nil || !strings.Contains(err.Error(), "outside the Player build") {
		t.Fatalf("expected rejection for capture inside the build, got %v", err)
	}
	if err := validatePlayerOutput(filepath.Join(root, "capture"), resolvedBuild); err != nil {
		t.Fatal(err)
	}
}
