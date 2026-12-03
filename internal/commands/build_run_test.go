package commands

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestBuildRunConfigRequiresWindowsDevelopment(t *testing.T) {
	for _, tc := range []struct {
		name   string
		target string
		output string
		opts   []string
		valid  bool
	}{
		{"development player", "StandaloneWindows64", "Builds/Player.exe", []string{"Development"}, true},
		{"wrong target", "StandaloneLinux64", "Builds/Player.exe", []string{"Development"}, false},
		{"wrong output", "StandaloneWindows64", "Builds", []string{"Development"}, false},
		{"release player", "StandaloneWindows64", "Builds/Player.exe", []string{"DetailedBuildReport"}, false},
		{"editor auto launch", "StandaloneWindows64", "Builds/Player.exe", []string{"Development", " AutoRunPlayer "}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateBuildRunConfig(namedBuild{Target: tc.target, OutputPath: tc.output, Options: tc.opts})
			if (err == nil) != tc.valid {
				t.Fatalf("validateBuildRunConfig returned %v, valid = %t", err, tc.valid)
			}
		})
	}
}

func TestBuildRunFrameVerifiesRequestedReadiness(t *testing.T) {
	dir := t.TempDir()
	file, err := os.Create(filepath.Join(dir, "frame.png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, image.NewGray(image.Rect(0, 0, buildRunWidth, buildRunHeight))); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	readiness := &buildRunReadiness{WaitForScene: "Assets/Main.unity", SettleFrames: 5}
	for _, tc := range []struct {
		name      string
		receipt   string
		readiness *buildRunReadiness
		valid     bool
	}{
		{"legacy", `{"scene":"Assets/Boot.unity","frame":2,"width":640,"height":480}`, nil, true},
		{"legacy with wait", `{"scene":"Assets/Main.unity","frame":6,"width":640,"height":480}`, readiness, false},
		{"wrong scene", `{"scene":"Assets/Boot.unity","sceneReadyFrame":1,"frame":6,"width":640,"height":480}`, readiness, false},
		{"early frame", `{"scene":"Assets/Main.unity","sceneReadyFrame":2,"frame":6,"width":640,"height":480}`, readiness, false},
		{"ready frame", `{"scene":"Assets/Main.unity","sceneReadyFrame":1,"frame":6,"width":640,"height":480}`, readiness, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "player-result.json"), []byte(tc.receipt), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := readBuildRunFrame(dir, tc.readiness); (err == nil) != tc.valid {
				t.Fatalf("readBuildRunFrame returned %v, valid = %t", err, tc.valid)
			}
		})
	}
}
