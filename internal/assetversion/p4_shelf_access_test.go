package assetversion

import "testing"

func TestShelfReadScopeRequiresAnUnbrokenGrant(t *testing.T) {
	exclusion := ""
	scope := "//depot/Game/Assets/"
	read := p4Record{DepotFile: "//depot/Game/...", Permission: "read", ProtectionLine: "2"}
	list := p4Record{DepotFile: "//...", Permission: "list", ProtectionLine: "1"}
	hidden := p4Record{DepotFile: "//depot/*/Assets/Hidden.meta", Permission: "=read", ProtectionLine: "3", Unmap: &exclusion}
	hiddenCase := p4Record{DepotFile: "//Depot/game/assets/Hidden.meta", Permission: "=read", ProtectionLine: "3", Unmap: &exclusion}
	sibling := p4Record{DepotFile: "//depot/Game/Assets2/...", Permission: "list", ProtectionLine: "3", Unmap: &exclusion}
	writeOnly := p4Record{DepotFile: "//depot/Game/Assets/...", Permission: "=write", ProtectionLine: "3", Unmap: &exclusion}
	regrant := p4Record{DepotFile: "//depot/Game/Assets/...", Permission: "read", ProtectionLine: "4"}
	for _, tc := range []struct {
		name  string
		rules []p4Record
		want  bool
	}{
		{"list only", []p4Record{list}, false},
		{"read", []p4Record{list, read}, true},
		{"hidden file", []p4Record{read, hidden}, false},
		{"hidden file on a case-insensitive server", []p4Record{read, hiddenCase}, false},
		{"sibling exclusion", []p4Record{read, sibling}, true},
		{"write exclusion", []p4Record{read, writeOnly}, true},
		{"complete regrant", []p4Record{read, hidden, regrant}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := completeP4ReadScope(scope, tc.rules); got != tc.want {
				t.Fatalf("complete P4 read scope = %v, want %v", got, tc.want)
			}
		})
	}
}
