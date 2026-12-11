package fixturecore

import (
	"context"
	"encoding/json"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func (c *Core) Skills(_ context.Context, identifiers bool) (json.RawMessage, error) {
	now := c.now().UTC()
	path := func(p string) string {
		if identifiers {
			return p
		}
		return ""
	}
	install := func(harness, scope, project, folder, p, description, digest string, modified time.Duration) studio.SkillInstallation {
		at := now.Add(-modified)
		return studio.SkillInstallation{Harness: harness, Scope: scope, Project: project, Folder: folder, Path: path(p), State: "observed", Description: description, Digest: digest, ModifiedAt: &at}
	}
	deploy := "Ship the example app to its staging host and check the health page."
	review := "Review a pull request in two passes: correctness, then wording."
	s := studio.Skills{
		SchemaVersion: studio.SchemaVersion, ReadAt: now, Coverage: "complete_selected_scope", Discovery: "not_verified",
		Ownership: "unknown", Comparison: "skill_md_bytes_only", Identifiers: identifiers,
		Roots: []studio.SkillRoot{
			{Harness: "Claude Code", Scope: "user", Folder: "~/.claude/skills", Path: path("~/.claude/skills"), State: "observed"},
			{Harness: "Codex", Scope: "user", Folder: "~/.codex/skills", Path: path("~/.codex/skills"), State: "observed"},
			{Harness: "Gemini", Scope: "user", Folder: "~/.gemini/skills", Path: path("~/.gemini/skills"), State: "missing"},
			{Harness: "Antigravity", Scope: "user", Folder: "~/.gemini/antigravity-cli/skills", Path: path("~/.gemini/antigravity-cli/skills"), State: "observed"},
			{Harness: "Agents", Scope: "user", Folder: "~/.agents/skills", Path: path("~/.agents/skills"), State: "observed"},
			{Harness: "Claude Code", Scope: "project", Project: "example-app", Folder: "example-app/.claude/skills", Path: path("/work/example-app/.claude/skills"), State: "observed"},
		},
		Skills: []studio.SkillGroup{
			{Name: "changelog-entry", NameDeclared: true, Installations: []studio.SkillInstallation{
				install("Claude Code", "project", "example-app", "example-app/.claude/skills", "/work/example-app/.claude/skills/changelog-entry/SKILL.md", "Write one changelog fragment per change, in the project's words.", "sha256:5d0e3b7a19c4", 30*24*time.Hour),
			}},
			{Name: "deploy", NameDeclared: true, Duplicate: true, Conflict: true, Installations: []studio.SkillInstallation{
				install("Claude Code", "user", "", "~/.claude/skills", "~/.claude/skills/deploy/SKILL.md", deploy, "sha256:3f2a9c0d41be", 2*24*time.Hour),
				install("Agents", "user", "", "~/.agents/skills", "~/.agents/skills/deploy/SKILL.md", deploy, "sha256:91c4e07a2d55", 40*24*time.Hour),
			}},
			{Name: "old-release", NameDeclared: false, Broken: 1, Installations: []studio.SkillInstallation{
				{Harness: "Antigravity", Scope: "user", Folder: "~/.gemini/antigravity-cli/skills", Path: path("~/.gemini/antigravity-cli/skills/old-release"), State: "broken_link", LinkTarget: path("/archive/old-release")},
			}},
			{Name: "review", NameDeclared: true, Duplicate: true, Installations: []studio.SkillInstallation{
				install("Codex", "user", "", "~/.codex/skills", "~/.codex/skills/review/SKILL.md", review, "sha256:b81f60c2e7a3", 5*24*time.Hour),
				install("Claude Code", "project", "example-app", "example-app/.claude/skills", "/work/example-app/.claude/skills/review/SKILL.md", review, "sha256:b81f60c2e7a3", 5*24*time.Hour),
			}},
		},
	}
	return json.Marshal(s)
}
