package cli_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepoCheckSnapshotContract(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is required for the snapshot test")
	}
	project := filepath.Join(t.TempDir(), "Unity 项目")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		options := []string{"-c", "user.name=Unity Pipe Test", "-c", "user.email=test@example.invalid",
			"-c", "commit.gpgSign=false", "-c", "core.hooksPath=" + os.DevNull}
		cmd := exec.Command("git", append(options, args...)...)
		cmd.Dir = project
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	git("init", "--quiet")
	const settings = "ProjectSettings/EditorSettings.asset"
	const forceTextSettings = "EditorSettings:\n  m_SerializationMode: 2\n"
	write(settings, forceTextSettings)
	write("Packages/manifest.json", `{"dependencies":{}}`)
	write("Packages/packages-lock.json", `{"dependencies":{}}`)
	git("add", "--", ".")
	git("commit", "--quiet", "-m", "Force Text")
	base := git("rev-parse", "HEAD")
	write(settings, "EditorSettings:\n  m_SerializationMode: 1\n")
	git("add", "--", settings)
	git("commit", "--quiet", "-m", "Change serialization mode")

	// The working tree disagrees with HEAD. The review must still use HEAD
	// for its policy decision, and must leave the local edit intact.
	write(settings, forceTextSettings)
	before := git("status", "--porcelain")
	args := []string{"repo-check", "--json", "--project-path", project, "--base", base}
	code, env := runCLI(t, append(args, "--fail-on", "invalid")...)
	if code != 2 || env["ok"] != false || env["data"] != nil || env["error"] == nil {
		t.Fatalf("invalid policy: exit=%d env=%v", code, env)
	}
	code, env = runCLI(t, append(args, "--fail-on", "none")...)
	if code != 0 || env["ok"] != true || env["error"] != nil {
		t.Fatalf("report only: exit=%d env=%v", code, env)
	}
	report, _ := env["data"].(map[string]any)
	if report["blocked"] != false || report["comparison"] == nil {
		t.Fatalf("expected unblocked comparison: %v", env)
	}
	code, env = runCLI(t, args...)
	if code != 20 || env["ok"] != false || env["data"] != nil {
		t.Fatalf("blocking policy: exit=%d env=%v", code, env)
	}
	failure, _ := env["error"].(map[string]any)
	report, _ = failure["data"].(map[string]any)
	comparison, _ := report["comparison"].(map[string]any)
	findings, _ := comparison["new"].([]any)
	if report["blocked"] != true || len(findings) != 1 {
		t.Fatalf("expected one blocking finding: %v", env)
	}
	finding, _ := findings[0].(map[string]any)
	if finding["rule"] != "serialization_not_force_text" || finding["path"] != settings {
		t.Fatalf("unexpected finding: %v", finding)
	}
	actual, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(settings)))
	if err != nil || string(actual) != forceTextSettings || git("status", "--porcelain") != before {
		t.Fatalf("review changed the checkout: %q %v", actual, err)
	}
}
