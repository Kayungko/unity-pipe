// Package harness contains the agent skills shipped with the CLI.
package harness

import (
	"embed"
	"io/fs"
)

//go:embed skills
var files embed.FS

// Skills returns the release's skill tree rooted at harness/skills.
func Skills() fs.FS {
	tree, _ := fs.Sub(files, "skills") // The embedded directory is present at build time.
	return tree
}
