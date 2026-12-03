package commands

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path"
	"slices"

	"github.com/Kayungko/unity-pipe/harness"
)

type bundledSkillResult struct {
	Skill      string `json:"skill"`
	Source     string `json:"source"`
	CLIVersion string `json:"cliVersion"`
	Commit     string `json:"commit"`
	SHA256     string `json:"sha256"`
	Content    string `json:"content"`
}

func (r bundledSkillResult) Markdown() string { return r.Content }

func pluginShowCommand() SubCommand {
	return SubCommand{
		Name: "plugin show", NoRuntime: true,
		Synopsis: "print a skill bundled with this CLI",
		Run: func(rt *Runtime, args []string) (any, error) {
			flags := newFlagSet("upipe plugin show")
			skill := flags.String("skill", "unity-pipeline", "name of the bundled skill")
			attachShared(flags, rt.Opts)
			rest, err := parseArgs(flags, args)
			if err != nil || len(rest) != 0 {
				return nil, usageErr("plugin show: expected --skill <name>")
			}
			bundle := harness.Skills()
			skills, err := listSkillDirs(bundle)
			if err != nil {
				return nil, err
			}
			if !slices.Contains(skills, *skill) {
				return nil, usageErr(fmt.Sprintf("plugin show: unknown bundled skill %q", *skill))
			}
			content, err := fsReadSkill(bundle, *skill)
			if err != nil {
				return nil, err
			}
			return bundledSkillResult{
				Skill: *skill, Source: "bundled", CLIVersion: Version, Commit: Commit,
				SHA256: fmt.Sprintf("%x", sha256.Sum256(content)), Content: string(content),
			}, nil
		},
	}
}

func fsReadSkill(source fs.FS, skill string) ([]byte, error) {
	return fs.ReadFile(source, path.Join(skill, "SKILL.md"))
}
