package assetversion

import (
	"context"
	"strings"
	"testing"
)

func TestRepoCheckPackageLockReportsDriftWithoutExposingURLs(t *testing.T) {
	data := map[string]string{
		manifestPath: `{"dependencies":{"org.registry":"1.2.3","org.git":"https://user:private@example.invalid/src.git","org.absent":"1.0.0"}}`,
		lockPath:     `{"dependencies":{"org.registry":{"version":"1.2.4","depth":0,"source":"registry"},"org.git":{"version":"https://user:private@example.invalid/old.git","depth":0,"source":"git","hash":"not-a-commit"},"org.stale":{"version":"1.0.0","depth":0,"source":"builtin"}}}`,
	}
	v := testRepository(data)
	report := RepoCheckResult{}
	if err := v.checkPackageLock(context.Background(), &report); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"package_not_locked": "error", "package_version_drift": "warning",
		"package_git_source_drift": "error", "package_git_unpinned": "error", "package_lock_stale_direct": "error"}
	if len(report.Issues) != len(want) {
		t.Fatalf("unexpected report: %#v", report)
	}
	for _, finding := range report.Issues {
		if finding.Severity != want[finding.Rule] || finding.Path != lockPath ||
			strings.Contains(finding.Message, "private") {
			t.Fatalf("unexpected finding: %#v", finding)
		}
	}
}

func testRepository(data map[string]string) *Version {
	files := make(map[string]file, len(data))
	for name := range data {
		files[name] = file{name: name}
	}
	return &Version{files: files, read: func(_ context.Context, refs []file, consume func(file, []byte) error) error {
		for _, ref := range refs {
			if err := consume(ref, []byte(data[ref.name])); err != nil {
				return err
			}
		}
		return nil
	}}
}

func TestLFSPointerSize(t *testing.T) {
	header := "version https://git-lfs.github.com/spec/v1\n"
	for _, tc := range []struct {
		data    string
		size    int64
		pointer bool
	}{
		{"a regular text asset", 0, false},
		{header + "oid sha256:" + strings.Repeat("a", 64) + "\nsize 1234567\n", 1234567, true},
		{header + "oid sha256:not-a-digest\nsize 123\n", -1, true},
		{header + "oid sha256:" + strings.Repeat("a", 64) + "\nsize -1\n", -1, true},
	} {
		size, pointer := lfsPointerSize([]byte(tc.data))
		if size != tc.size || pointer != tc.pointer {
			t.Fatalf("unexpected pointer result %d %v for %q", size, pointer, tc.data)
		}
	}
}
