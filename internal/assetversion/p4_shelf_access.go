package assetversion

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

var p4ProjectRoots = [...]string{"Assets", "Packages", "ProjectSettings"}

// P4 can silently omit denied paths from both shelf listings. Require a broad
// read grant and reject later exclusions that could hide any in-scope file.
func (p P4Options) verifyShelfAccess(ctx context.Context) error {
	rules, err := p.records(ctx, "protects", "-H")
	if err != nil {
		return err
	}
	for _, root := range p4ProjectRoots {
		scope := p.Root + "/" + root + "/"
		if !completeP4ReadScope(scope, rules) {
			return fmt.Errorf("cannot verify full P4 read access for %s", strings.TrimSuffix(scope, "/"))
		}
	}
	return nil
}

func completeP4ReadScope(scope string, rules []p4Record) bool {
	grant, deny := -1, -1
	for _, rule := range rules {
		line, err := strconv.Atoi(rule.ProtectionLine)
		if err != nil || line < 0 || !strings.HasPrefix(rule.DepotFile, "//") {
			return false
		}
		if rule.Unmap != nil {
			switch rule.Permission {
			case "=open", "=write", "=branch":
				// These exclusions do not remove read or list access.
			default:
				if p4ProtectionMayOverlap(rule.DepotFile, scope) {
					deny = max(deny, line)
				}
			}
			continue
		}
		switch rule.Permission {
		case "read", "open", "write", "admin", "super", "review":
			prefix, recursive := strings.CutSuffix(rule.DepotFile, "...")
			if recursive && !strings.Contains(prefix, "...") && !strings.Contains(prefix, "*") && strings.HasPrefix(scope, prefix) {
				grant = max(grant, line)
			}
		}
	}
	return grant > deny
}

func p4ProtectionMayOverlap(pattern, scope string) bool {
	pattern, scope = strings.ToLower(pattern), strings.ToLower(scope)
	prefix, _, glob := strings.Cut(pattern, "...")
	if i := strings.IndexByte(prefix, '*'); i >= 0 {
		prefix, glob = prefix[:i], true
	}
	return strings.HasPrefix(prefix, scope) || (glob && strings.HasPrefix(scope, prefix))
}
