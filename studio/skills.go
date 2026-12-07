package studio

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"
)

type SkillsBackend interface {
	Skills(ctx context.Context, identifiers bool) (json.RawMessage, error)
}

type Skills struct {
	SchemaVersion int          `json:"schemaVersion"`
	ReadAt        time.Time    `json:"readAt"`
	Coverage      string       `json:"coverage"`
	Discovery     string       `json:"discovery"`
	Ownership     string       `json:"ownership"`
	Comparison    string       `json:"comparison"`
	Identifiers   bool         `json:"identifiers"`
	Roots         []SkillRoot  `json:"roots"`
	Skills        []SkillGroup `json:"skills"`
	Omitted       int          `json:"omitted"`
}

type SkillRoot struct {
	Harness string `json:"harness"`
	Scope   string `json:"scope"`
	Project string `json:"project,omitempty"`
	Path    string `json:"path,omitempty"`
	State   string `json:"state"`
}

type SkillGroup struct {
	Name          string              `json:"name"`
	NameDeclared  bool                `json:"nameDeclared"`
	Installations []SkillInstallation `json:"installations"`
	Duplicate     bool                `json:"duplicate"`
	Conflict      bool                `json:"conflict"`
	Broken        int                 `json:"broken"`
}

type SkillInstallation struct {
	Harness     string `json:"harness"`
	Scope       string `json:"scope"`
	Project     string `json:"project,omitempty"`
	Path        string `json:"path,omitempty"`
	State       string `json:"state"`
	Description string `json:"description,omitempty"`
	Digest      string `json:"digest,omitempty"`
	LinkTarget  string `json:"linkTarget,omitempty"`
}

type SkillsView struct {
	Available  bool
	Error      string
	Summary    string
	Incomplete bool
	Omitted    int
	Groups     []SkillGroupView
}

type SkillGroupView struct {
	Name        string
	Unnamed     bool
	Description string
	Where       []string
	Tags        []Cell
	Copies      []SkillCopyView
}

type SkillCopyView struct {
	Where       string
	Path        string
	Description string
	Digest      string
	State       Cell
}

func buildSkills(ctx context.Context, b Backend) *SkillsView {
	v := &SkillsView{}
	sb, ok := b.(SkillsBackend)
	if !ok {
		v.Error = "This Looptender does not serve the skill inventory yet."
		return v
	}
	raw, err := sb.Skills(ctx, false)
	if err != nil {
		v.Error = "The skill inventory could not be read."
		return v
	}
	var s Skills
	if json.Unmarshal(raw, &s) != nil || s.SchemaVersion < OldestSchemaVersion || s.SchemaVersion > SchemaVersion {
		v.Error = "The skill inventory is in a form this Studio does not read."
		return v
	}
	v.Available = true
	v.Incomplete = s.Coverage != "complete_selected_scope"
	v.Omitted = s.Omitted
	dup, differ, broken := 0, 0, 0
	for _, g := range s.Skills {
		gv := skillGroupView(g)
		if g.Duplicate {
			dup++
		}
		if g.Conflict {
			differ++
		}
		if g.Broken > 0 {
			broken++
		}
		v.Groups = append(v.Groups, gv)
	}
	parts := []string{plural(len(s.Skills)+s.Omitted, "skill")}
	if dup > 0 {
		parts = append(parts, strconv.Itoa(dup)+" in more than one place")
	}
	if differ > 0 {
		parts = append(parts, strconv.Itoa(differ)+" with differing copies")
	}
	if broken > 0 {
		parts = append(parts, plural(broken, "broken link"))
	}
	v.Summary = strings.Join(parts, " · ")
	return v
}

func skillGroupView(g SkillGroup) SkillGroupView {
	gv := SkillGroupView{Name: g.Name, Unnamed: !g.NameDeclared}
	seen := map[string]bool{}
	for _, in := range g.Installations {
		where := skillWhere(in)
		if !seen[where] {
			seen[where] = true
			gv.Where = append(gv.Where, where)
		}
		if gv.Description == "" {
			gv.Description = in.Description
		}
		description := in.Description
		if description == gv.Description {
			description = ""
		}
		gv.Copies = append(gv.Copies, SkillCopyView{
			Where:       where,
			Path:        in.Path,
			Description: description,
			Digest:      firstNonEmpty(in.Digest, dash),
			State:       skillState(in.State),
		})
	}
	if g.Conflict {
		gv.Tags = append(gv.Tags, Cell{Value: "copies differ", Class: "info"})
	} else if g.Duplicate {
		gv.Tags = append(gv.Tags, Cell{Value: strconv.Itoa(len(g.Installations)) + " copies", Class: "muted"})
	}
	if g.Broken > 0 {
		gv.Tags = append(gv.Tags, Cell{Value: plural(g.Broken, "broken link"), Class: "warn"})
	}
	if gv.Unnamed {
		gv.Tags = append(gv.Tags, Cell{Value: "no name", Class: "muted"})
	}
	return gv
}

func skillWhere(in SkillInstallation) string {
	where := in.Harness
	if in.Scope == "project" {
		return where + " · " + firstNonEmpty(in.Project, "project")
	}
	return where + " · you"
}

var skillStates = map[string]Cell{
	"observed":              {Value: "readable", Class: "muted"},
	"broken_link":           {Value: "broken link", Class: "warn"},
	"link_chain_unknown":    {Value: "link not followed", Class: "warn"},
	"external_link_unknown": {Value: "link outside the folder", Class: "warn"},
	"unreadable":            {Value: "unreadable", Class: "warn"},
	"changed_during_scan":   {Value: "changed while read", Class: "warn"},
}

func skillState(state string) Cell {
	if c, ok := skillStates[state]; ok {
		return c
	}
	return Cell{Value: words(state), Class: "warn"}
}
