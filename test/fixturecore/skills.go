package fixturecore

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func (c *Core) Skills(_ context.Context, identifiers bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return json.Marshal(c.skillInventory(identifiers))
}

func (c *Core) sessionSkills(identifiers bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	inventory := c.skillInventory(identifiers)
	inventory.Documents = c.person && c.changes == "all"
	return json.Marshal(inventory)
}

func (c *Core) skillInventory(identifiers bool) studio.Skills {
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
	route := func(id string) string {
		if identifiers {
			return id
		}
		return ""
	}
	routed := func(folder, description, digest string, modified time.Duration) studio.SkillInstallation {
		at := now.Add(-modified)
		return studio.SkillInstallation{Harness: "Claude Code", Scope: "route", Folder: folder, Location: folder, State: "observed", Description: description, Digest: digest, ModifiedAt: &at}
	}
	synced := func(in studio.SkillInstallation, location string) studio.SkillInstallation {
		in.Location = location
		return in
	}
	pdf := "Fill and read example forms."
	deploy := "Ship the example app to its staging host and check the health page."
	review := "Review a pull request in two passes: correctness, then wording."
	s := studio.Skills{
		SchemaVersion: studio.SchemaVersion, ReadAt: now, Coverage: "complete_selected_scope", Discovery: "not_verified",
		Ownership: "unknown", Comparison: "skill_md_bytes_only", Identifiers: identifiers,
		Roots: []studio.SkillRoot{
			{Harness: "Claude Code", Scope: "user", Folder: "~/.claude/skills", Path: path("~/.claude/skills"), State: "observed", Skills: 3, Skipped: []string{".trash"}},
			{Harness: "Codex", Scope: "user", Folder: "~/.codex/skills", Path: path("~/.codex/skills"), State: "observed", Skills: 1},
			{Harness: "Gemini", Scope: "user", Folder: "~/.gemini/skills", Path: path("~/.gemini/skills"), State: "missing"},
			{Harness: "Antigravity", Scope: "user", Folder: "~/.gemini/antigravity-cli/skills", Path: path("~/.gemini/antigravity-cli/skills"), State: "observed", Skills: 1},
			{Harness: "Agents", Scope: "user", Folder: "~/.agents/skills", Path: path("~/.agents/skills"), State: "observed", Skills: 1},
			{Harness: "Grok Build", Scope: "user", Folder: "~/.cursor/skills", Path: path("~/.cursor/skills"), State: "missing"},
			{Harness: "Copilot", Scope: "user", Folder: "~/.copilot/skills", Path: path("~/.copilot/skills"), State: "observed"},
			{Harness: "Claude Code", Scope: "project", Project: "example-app", Folder: "example-app/.claude/skills", Path: path("/work/example-app/.claude/skills"), State: "observed", Skills: 2},
			{Harness: "Claude Code", Scope: "route", Folder: "Routes 2, 4 · skills", State: "observed", Skills: 3, DefaultFolder: "~/.claude/skills", Routes: []studio.SkillRoute{
				{Rank: 2, ID: route("claude-second"), ProviderName: "Claude Code", Model: "example-large", Effort: "medium"},
				{Rank: 4, ID: route("claude-second-small"), ProviderName: "Claude Code", Model: "example-small"},
			}},
			{Harness: "Codex", Scope: "route", Folder: "Route 3 · skills", State: "observed", DefaultFolder: "~/.codex/skills", Routes: []studio.SkillRoute{
				{Rank: 3, ID: route("codex-second"), ProviderName: "Codex", Model: "example-codex"},
			}},
		},
		Skills: []studio.SkillGroup{
			{Name: "changelog-entry", NameDeclared: true, Installations: []studio.SkillInstallation{
				install("Claude Code", "project", "example-app", "example-app/.claude/skills", "/work/example-app/.claude/skills/changelog-entry/SKILL.md", "Write one changelog fragment per change, in the project's words.", "sha256:5d0e3b7a19c4", 30*24*time.Hour),
			}},
			{Name: "deploy", NameDeclared: true, Duplicate: true, Conflict: true, Installations: []studio.SkillInstallation{
				install("Claude Code", "user", "", "~/.claude/skills", "~/.claude/skills/deploy/SKILL.md", deploy, "sha256:3f2a9c0d41be", 2*24*time.Hour),
				install("Agents", "user", "", "~/.agents/skills", "~/.agents/skills/deploy/SKILL.md", deploy, "sha256:91c4e07a2d55", 40*24*time.Hour),
				routed("Routes 2, 4 · skills", deploy, "sha256:91c4e07a2d55", 40*24*time.Hour),
			}},
			{Name: "old-release", NameDeclared: false, Broken: 1, Installations: []studio.SkillInstallation{
				{Harness: "Antigravity", Scope: "user", Folder: "~/.gemini/antigravity-cli/skills", Path: path("~/.gemini/antigravity-cli/skills/old-release"), State: "broken_link", LinkTarget: path("/archive/old-release")},
			}},
			{Name: "pdf", NameDeclared: true, Duplicate: true, Installations: []studio.SkillInstallation{
				synced(install("Claude Code", "user", "", "~/.claude/skills", "~/.claude/skills/synced/aaaaaaaa-1111-2222-3333-444444444444/pdf/SKILL.md", pdf, "sha256:0c7d2e9a5f13", 3*24*time.Hour), "~/.claude/skills/synced/aaaaaaaa…"),
				synced(install("Claude Code", "user", "", "~/.claude/skills", "~/.claude/skills/synced/bbbbbbbb-1111-2222-3333-444444444444/pdf/SKILL.md", pdf, "sha256:0c7d2e9a5f13", 3*24*time.Hour), "~/.claude/skills/synced/bbbbbbbb…"),
				routed("Routes 2, 4 · skills", pdf, "sha256:0c7d2e9a5f13", 3*24*time.Hour),
			}},
			{Name: "release-notes", NameDeclared: true, Installations: []studio.SkillInstallation{
				routed("Routes 2, 4 · skills", "Draft release notes from merged example pull requests.", "sha256:7e1a4c9b03d2", 6*24*time.Hour),
			}},
			{Name: "review", NameDeclared: true, Duplicate: true, Installations: []studio.SkillInstallation{
				install("Codex", "user", "", "~/.codex/skills", "~/.codex/skills/review/SKILL.md", review, "sha256:b81f60c2e7a3", 5*24*time.Hour),
				install("Claude Code", "project", "example-app", "example-app/.claude/skills", "/work/example-app/.claude/skills/review/SKILL.md", review, "sha256:b81f60c2e7a3", 5*24*time.Hour),
			}},
		},
	}
	for _, file := range c.skillFiles {
		digest := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(file.Content)))[:19]
		if file.Action == "create" {
			harness := map[string]string{"~/.agents/skills": "Agents", "~/.codex/skills": "Codex", "~/.claude/skills": "Claude Code"}[file.Folder]
			s.Skills = append(s.Skills, studio.SkillGroup{Name: file.Name, NameDeclared: true, Installations: []studio.SkillInstallation{install(harness, "user", "", file.Folder, file.Folder+"/"+file.Name+"/SKILL.md", "New personal skill.", digest, 0)}})
		}
		for _, g := range s.Skills {
			if g.Name != file.Name {
				continue
			}
			for i, in := range g.Installations {
				if in.Folder == file.location() && in.Location == "" {
					g.Installations[i].Digest = digest
				}
			}
		}
	}
	return s
}

type skillFile struct {
	Action, Name, Folder, Location, Digest, Revision, Content string
}

func (file skillFile) location() string {
	if file.Action == "create" {
		return file.Folder
	}
	return file.Location
}

func (c *Core) skillChange(path, form string, body []byte) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var file skillFile
	if !c.person || c.changes != "all" || json.Unmarshal(body, &file) != nil || file.Name == "" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Use a local session with changes enabled."}
	}
	key := file.location() + "/" + file.Name
	if path == "skills/confirm" {
		if c.skillForm == "" || form != c.skillForm || file != c.skillPending {
			return refused("refused", "Review this change again.", false)
		}
		c.skillForm = ""
		c.skillPending = skillFile{}
		if c.skillFiles[key].Action == "create" {
			file.Action = "create"
			file.Folder = file.Location
		}
		c.skillFiles[key] = file
		return json.RawMessage(`{"result":{"outcome":"done","text":"Saved skill."}}`), nil
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Invalid form."}
	}
	found := false
	for _, group := range c.skillInventory(false).Skills {
		if group.Name != file.Name {
			continue
		}
		if file.Action == "create" {
			return refused("refused", "Choose an unused name.", false)
		}
		for _, in := range group.Installations {
			loc := in.Location
			if loc == "" {
				loc = in.Folder
			}
			if in.Scope != "user" || loc != file.Location || file.Digest == "" || in.Digest != file.Digest {
				continue
			}
			editable := loc == in.Folder
			rev := fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(key+in.Digest)))
			if path == "skills/read" {
				text := c.skillFiles[key].Content
				if text == "" {
					text = "---\nname: " + group.Name + "\ndescription: " + in.Description + "\n---\n\n# " + group.Name + "\n\nReview the example changes in " + in.Harness + ".\nCheck the results before continuing.\n"
				}
				return json.Marshal(map[string]any{"schemaVersion": 1, "content": text, "revision": rev, "editable": editable})
			}
			found = editable && file.Revision == rev && file.Action == "edit"
		}
	}
	if path != "skills/prepare" || (file.Action != "create" && !found) || strings.TrimSpace(file.Content) == "" {
		return refused("refused", "Refresh the list and open this copy again.", false)
	}
	c.nextForm++
	c.skillForm = fmt.Sprintf("skill-%d", c.nextForm)
	c.skillPending = file
	return json.Marshal(map[string]any{"preview": map[string]any{"form": c.skillForm, "title": "Save " + file.Name + "?", "summary": key + "/SKILL.md", "confirm": "Save skill"}})
}
