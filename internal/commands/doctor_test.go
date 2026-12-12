package commands

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Kayungko/unity-pipe/harness"
	"github.com/Kayungko/unity-pipe/internal/options"
	"github.com/Kayungko/unity-pipe/internal/protocol"
)

func TestDoctorOffline(t *testing.T) {
	project := t.TempDir()
	target := filepath.Join(t.TempDir(), "skills")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	check := func(source string, expected map[string]string) {
		t.Helper()
		got, err := diagnoseInstall(exe, project, target, source)
		if len(expected) > 0 {
			if err == nil || protocol.AsUpipeError(err).Code != protocol.ExitCommandFailed {
				t.Fatalf("want exit 20, got %v", err)
			}
			got = protocol.AsUpipeError(err).Data
		} else if err != nil {
			t.Fatal(err)
		}
		report := got.(installDiagnosis)
		issues := 0
		for _, item := range report.Checks {
			want := expected[item.Component]
			if want == "" {
				want = "ok"
			} else {
				issues++
			}
			if item.Status != want || (want != "ok" && item.Hint == "") {
				t.Fatalf("%s: got %+v want %s", item.Component, item, want)
			}
			if want == "ok" && item.Component != "project" && len(item.SHA256) != 64 {
				t.Fatalf("missing digest: %+v", item)
			}
		}
		if issues != len(expected) {
			t.Fatal("missing check")
		}
	}
	check(filepath.Join(project, "absent.tgz"), map[string]string{"project": "missing", "archive": "missing", "upm": "missing", "skill": "missing"})
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("doctor created the Skill directory")
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	root := filepath.Join(project, "Packages", "com.unity.pipeline")
	write(filepath.Join(project, "ProjectSettings", "ProjectVersion.txt"), "\ufeffm_EditorVersion: 2022.3.23f1\r\n")
	write(filepath.Join(root, "package.json"), `{"name":"com.unity.pipeline","version":"old"}`)
	if _, _, _, err := installSkills(harness.Skills(), []string{"unity-pipeline"}, target); err != nil {
		t.Fatal(err)
	}
	check("", map[string]string{"upm": "version_mismatch"})
	meta := `{"name":"com.unity.pipeline","version":"` + VendoredPkgRef + `"}`
	write(filepath.Join(root, "package.json"), meta)
	check("", nil)
	check(buildTgz(t, map[string]string{"package/other": "x"}), map[string]string{"archive": "invalid"})
	archive := buildTgz(t, map[string]string{"package/package.json": meta, "package/info.txt": "sample"})
	check(archive, map[string]string{"upm": "content_mismatch"})
	write(filepath.Join(root, "info.txt"), "sample")
	check(archive, nil)
	write(filepath.Join(root, "info.txt"), "modified")
	write(filepath.Join(target, "unity-pipeline", "references", "extra.md"), "user content")
	check(archive, map[string]string{"upm": "content_mismatch", "skill": "content_mismatch"})
	check("", map[string]string{"skill": "content_mismatch"})
}

func TestDoctorOptions(t *testing.T) {
	rt := &Runtime{Opts: &options.Options{}}
	for _, args := range [][]string{{}, {"--project-path", t.TempDir()}, {"--target-dir", t.TempDir(), "--extra"}} {
		if _, err := DoctorCommand().Run(rt, args); err == nil || protocol.AsUpipeError(err).Code != protocol.ExitUsage {
			t.Fatalf("%v: %v", args, err)
		}
	}
}
