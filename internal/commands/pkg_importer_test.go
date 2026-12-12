package commands

import (
	"strings"
	"testing"
)

func TestUnityExpandedImporter(t *testing.T) {
	const header = "fileFormatVersion: 2\nguid: 6ef72626627670a4eadfccdab20cd9ba"
	for name, block := range map[string]string{"A.cs.meta": defaultMonoImporter, "B.dll.meta": defaultPluginImporter} {
		expanded := header + "\n" + block + "\n"
		windows := strings.ReplaceAll(strings.ReplaceAll(expanded, "userData:\n", "userData: \n"), "\n", "\r\n")
		if !unityExpandedImporter(name, []byte(windows), []byte(header)) {
			t.Fatal(name)
		}
		for _, other := range []string{expanded + "extra: true", strings.Replace(expanded, "userData:", "userData: custom", 1), strings.Replace(expanded, "6ef7", "6ef8", 1)} {
			if unityExpandedImporter(name, []byte(other), []byte(header)) {
				t.Fatal("ignored modified metadata", name)
			}
		}
		if unityExpandedImporter(name, []byte(expanded), []byte(header+"\nMonoImporter:")) || unityExpandedImporter("other.meta", []byte(expanded), []byte(header)) {
			t.Fatal("ignored different importer", name)
		}
	}
}
