package commands

import "testing"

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
