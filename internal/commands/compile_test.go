package commands

import (
	"strings"
	"testing"
)

func TestCompileDiagnosticsAreStructuredAndDeduplicated(t *testing.T) {
	log := strings.Join([]string{
		`[Licensing::Client] warning: license update delayed`,
		`Assets/Probe (copy).cs(5,13): warning CS0219: The variable 'value' is assigned but its value is never used`,
		`Assets\Probe (copy).cs(5,13): warning CS0219: The variable 'value' is assigned but its value is never used`,
		`D:\Project\Assets\Broken.cs(7,11): error CS1525: Invalid expression term '}'`,
		`CSC : error CS2001: Source file 'Absent.cs' could not be found.`,
		`[UPIPE] Strict script compilation completed.`,
	}, "\r\n")
	got, completed, err := readCompileDiagnostics(strings.NewReader(log))
	if err != nil || len(got) != 3 || !completed {
		t.Fatalf("readCompileDiagnostics: %+v, %v", got, err)
	}
	if d := got[0]; d.File != "Assets/Probe (copy).cs" || d.Line != 5 || d.Column != 13 || d.Severity != "warning" || d.Code != "CS0219" {
		t.Fatalf("warning: %+v", d)
	}
	if d := got[1]; d.File != "D:/Project/Assets/Broken.cs" || d.Line != 7 || d.Column != 11 || d.Severity != "error" || d.Code != "CS1525" {
		t.Fatalf("error: %+v", d)
	}
	if d := got[2]; d.File != "" || d.Line != 0 || d.Code != "CS2001" {
		t.Fatalf("unlocated compiler error: %+v", d)
	}
}
