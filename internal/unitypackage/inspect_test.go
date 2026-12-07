package unitypackage

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectListsGUIDsAndDistinguishesFolderFromEmptyAsset(t *testing.T) {
	const folder = "abcdef0123456789abcdef0123456789"
	const asset = "0123456789abcdef0123456789abcdef"
	name, original := writePackage(t, []testMember{
		{asset + "/pathname", "Assets/资源/Empty.txt"},
		{asset + "/asset", ""},
		{asset + "/asset.meta", "guid: " + asset},
		{folder + "/asset.meta", "guid: " + folder},
		{folder + "/pathname", "Assets/资源"},
	})
	got, err := Inspect(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	if got.SHA256 != fmt.Sprintf("%x", sha256.Sum256(original)) || got.Bytes != int64(len(original)) {
		t.Fatalf("incorrect package identity: %+v", got)
	}
	if len(got.Assets) != 2 || got.Assets[0].GUID != folder || got.Assets[0].Kind != "folder" ||
		got.Assets[1].GUID != asset || got.Assets[1].Kind != "asset" || !got.Assets[1].HasMeta ||
		got.Assets[1].Path != "Assets/资源/Empty.txt" || got.Assets[1].Bytes != 0 {
		t.Fatalf("incorrect asset list: %+v", got.Assets)
	}
}

func TestInspectChecksGzipTrailer(t *testing.T) {
	const guid = "0123456789abcdef0123456789abcdef"
	name, original := writePackage(t, []testMember{
		{guid + "/pathname", "Assets/Example.txt"},
		{guid + "/asset", "example"},
	})
	original[len(original)-8] ^= 1
	if err := os.WriteFile(name, original, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(context.Background(), name); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("inspection of damaged gzip trailer returned %v", err)
	}
}

type testMember struct{ name, content string }

func writePackage(t *testing.T, members []testMember) (string, []byte) {
	t.Helper()
	var archive bytes.Buffer
	compressed := gzip.NewWriter(&archive)
	tarball := tar.NewWriter(compressed)
	for _, member := range members {
		err := tarball.WriteHeader(&tar.Header{Name: member.name, Mode: 0o644, Size: int64(len(member.content))})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tarball.Write([]byte(member.content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarball.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(t.TempDir(), "fixture.unitypackage")
	if err := os.WriteFile(name, archive.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return name, archive.Bytes()
}
