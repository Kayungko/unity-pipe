package assetversion

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

type P4ShelfIdentity struct {
	Changelist string `json:"changelist"`
	Digest     string `json:"digest"`
}

type p4ShelfFile struct {
	Depot, Action, Revision, Digest string
}

type P4Shelf struct {
	*Version
	Source  P4ShelfIdentity
	options P4Options
}

// OpenP4Shelf overlays the files in a shelf onto an explicit, submitted snapshot.
// Only depot reads are issued, so neither a sync nor an unshelve is required.
func OpenP4Shelf(ctx context.Context, options P4Options, base *Version, change string) (*P4Shelf, error) {
	if !ValidP4Root(options.Root) || !ValidChangelist(change) || base == nil || base.Backend != "p4" {
		return nil, fmt.Errorf("invalid P4 depot root, baseline or shelved changelist")
	}
	if err := options.verifyShelfAccess(ctx); err != nil {
		return nil, err
	}
	entries, digest, err := options.describeShelf(ctx, change)
	if err != nil {
		return nil, err
	}
	list, err := options.records(ctx, "files", options.Root+"/...@="+change)
	if err != nil {
		return nil, err
	}
	paths := maps.Clone(base.files)
	shelved := make(map[string]p4ShelfFile)
	seen := make(map[string]bool)
	n := 0
	for _, item := range list {
		name, inScope, err := shelfPath(options.Root, item.DepotFile)
		if err != nil {
			return nil, err
		}
		if !inScope {
			continue
		}
		entry, ok := entries[item.DepotFile]
		if !ok || item.Change != change || item.Action != entry.Action || seen[item.DepotFile] {
			return nil, fmt.Errorf("P4 shelf file listing changed or is incomplete")
		}
		seen[item.DepotFile] = true
		n++
		if err := applyShelfFile(paths, shelved, name, item.Rev, entry, change); err != nil {
			return nil, err
		}
	}
	if n == 0 || n != len(entries) {
		return nil, fmt.Errorf("P4 shelf has no complete, visible Unity files under the selected depot root")
	}

	provenance := P4ShelfIdentity{change, digest}
	version := &Version{
		Identity: Identity{"p4", change},
		shelf:    &provenance,
		files:    paths,
		read: func(ctx context.Context, refs []file, consume func(file, []byte) error) error {
			// Submitted metadata retains the existing batching behavior.
			var submitted []file
			for _, ref := range refs {
				if _, ok := shelved[ref.name]; !ok {
					submitted = append(submitted, ref)
				}
			}
			if err := base.read(ctx, submitted, consume); err != nil {
				return err
			}
			for _, ref := range refs {
				entry, ok := shelved[ref.name]
				if !ok {
					continue
				}
				if err := options.readAssetWithOptions(ctx, ref, []string{"-L", "unix"}, func(ref file, body []byte) error {
					sum := md5.Sum(body) // The depot reports a content MD5 for shelved files.
					if !strings.EqualFold(hex.EncodeToString(sum[:]), entry.Digest) {
						return fmt.Errorf("P4 shelved file changed or content could not be verified: %s", ref.name)
					}
					return consume(ref, body)
				}); err != nil {
					return err
				}
			}
			return nil
		},
	}
	return &P4Shelf{Version: version, Source: provenance, options: options}, nil
}

func applyShelfFile(paths map[string]file, shelved map[string]p4ShelfFile, name, rev string, entry p4ShelfFile, change string) error {
	previous, exists := paths[name]
	switch entry.Action {
	case "add", "branch", "move/add":
		if exists {
			return fmt.Errorf("P4 shelf baseline mismatch for %s: new path already exists", name)
		}
	case "edit", "integrate", "delete", "move/delete":
		if !ValidChangelist(rev) || rev != entry.Revision || !exists || previous.object != entry.Depot+"#"+rev {
			return fmt.Errorf("P4 shelf baseline mismatch for %s: expected its shelved base revision", name)
		}
		if entry.Action == "delete" || entry.Action == "move/delete" {
			delete(paths, name)
			return nil
		}
	default:
		return fmt.Errorf("unsupported action in P4 shelf for %s", name)
	}
	paths[name] = file{name, entry.Depot + "@=" + change}
	shelved[name] = entry
	return nil
}

func (s *P4Shelf) Verify(ctx context.Context) error {
	if err := s.options.verifyShelfAccess(ctx); err != nil {
		return err
	}
	_, digest, err := s.options.describeShelf(ctx, s.Source.Changelist)
	if err != nil {
		return err
	}
	if digest != s.Source.Digest {
		return fmt.Errorf("P4 shelf changed while it was being checked")
	}
	return nil
}

func (p P4Options) describeShelf(ctx context.Context, change string) (map[string]p4ShelfFile, string, error) {
	output, err := p.raw(ctx, "-Mj", "-ztag", "describe", "-S", "-s", change)
	if err != nil {
		return nil, "", err
	}
	var record map[string]any
	if err := json.Unmarshal([]byte(output), &record); err != nil {
		return nil, "", fmt.Errorf("could not read the tagged P4 shelf description")
	}
	if _, shelved := record["shelved"]; !shelved || record["status"] != "pending" || record["change"] != change {
		return nil, "", fmt.Errorf("P4 changelist %s is not visible as a pending shelf", change)
	}
	entries := make(map[string]p4ShelfFile)
	for key, value := range record {
		suffix, isFile := strings.CutPrefix(key, "depotFile")
		if !isFile {
			continue
		}
		if _, err := strconv.ParseUint(suffix, 10, 64); err != nil {
			return nil, "", fmt.Errorf("unexpected P4 shelf file index")
		}
		depot, _ := value.(string)
		_, inScope, err := shelfPath(p.Root, depot)
		if err != nil {
			return nil, "", err
		}
		if !inScope {
			continue
		}
		action, _ := record["action"+suffix].(string)
		rev, _ := record["rev"+suffix].(string)
		digest, _ := record["digest"+suffix].(string)
		if _, duplicate := entries[depot]; duplicate || action == "" {
			return nil, "", fmt.Errorf("incomplete P4 shelf description")
		}
		if action != "delete" && action != "move/delete" {
			decoded, err := hex.DecodeString(digest)
			if err != nil || len(decoded) != md5.Size {
				return nil, "", fmt.Errorf("missing P4 shelved file checksum")
			}
		}
		entries[depot] = p4ShelfFile{depot, action, rev, strings.ToLower(digest)}
	}
	if len(entries) == 0 {
		return nil, "", fmt.Errorf("P4 shelf has no visible Unity files under the selected depot root")
	}
	encoded, err := json.Marshal(entries)
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(encoded)
	return entries, hex.EncodeToString(sum[:]), nil
}

func shelfPath(root, depot string) (string, bool, error) {
	rel, inRoot := strings.CutPrefix(depot, root+"/")
	dir, _, hasDir := strings.Cut(rel, "/")
	if !inRoot || !hasDir || !slices.Contains(p4ProjectRoots[:], dir) {
		return "", false, nil
	}
	name, err := url.PathUnescape(rel)
	if err != nil || !safeProjectPath(name) || strings.ContainsAny(rel, "@#*") || strings.ContainsRune(name, '�') {
		return "", false, fmt.Errorf("invalid or undecodable P4 shelf path")
	}
	return name, true, nil
}
