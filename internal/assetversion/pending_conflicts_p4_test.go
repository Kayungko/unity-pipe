package assetversion

import "testing"

func TestParseP4PendingFilesSkipsResolvedRecords(t *testing.T) {
	const records = `{"depotFile":"//depot/Test/Assets/A.prefab","unresolved":"","resolveAction0":"ignored","resolveType0":"content","resolveAction1":"unresolved","resolveType1":"delete","resolveBaseRev1":"none","resolveFromFile1":"//depot/Source/Assets/A.prefab","resolveEndFromRev1":"5"}`
	files, err := parseP4PendingFiles(records)
	if err != nil || len(files) != 1 || len(files[0].resolves) != 1 {
		t.Fatalf("expected one pending action, got %+v, error %v", files, err)
	}
	want := pendingResolve{kind: "delete", incoming: "//depot/Source/Assets/A.prefab#5"}
	if got := files[0].resolves[0]; got != want {
		t.Fatalf("pending action = %+v, want %+v", got, want)
	}
}

func TestParseP4PendingFilesDistinguishesEmptyFromError(t *testing.T) {
	files, err := parseP4PendingFiles(`{"severity":2,"generic":17,"data":"No files opened on this client."}`)
	if err != nil || len(files) != 0 {
		t.Fatalf("empty response returned %+v, error %v", files, err)
	}
	if _, err := parseP4PendingFiles(`{"severity":3,"generic":6,"data":"Access denied."}`); err == nil {
		t.Fatal("permission diagnostic was treated as empty")
	}
}
