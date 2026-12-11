package studio

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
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
	Harness string   `json:"harness"`
	Scope   string   `json:"scope"`
	Project string   `json:"project,omitempty"`
	Folder  string   `json:"folder,omitempty"`
	Path    string   `json:"path,omitempty"`
	State   string   `json:"state"`
	Skills  int      `json:"skills"`
	Skipped []string `json:"skipped,omitempty"`
	Stopped string   `json:"stoppedAt,omitempty"`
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
	Harness     string     `json:"harness"`
	Scope       string     `json:"scope"`
	Project     string     `json:"project,omitempty"`
	Folder      string     `json:"folder,omitempty"`
	Location    string     `json:"location,omitempty"`
	Path        string     `json:"path,omitempty"`
	State       string     `json:"state"`
	Description string     `json:"description,omitempty"`
	Digest      string     `json:"digest,omitempty"`
	ModifiedAt  *time.Time `json:"modifiedAt,omitempty"`
	LinkTarget  string     `json:"linkTarget,omitempty"`
}

type skillsQuery struct {
	filter string
	query  string
	skill  string
}

func parseSkillsQuery(q url.Values) skillsQuery {
	filter := q.Get("filter")
	if filter != "differing" && filter != "multiple" {
		filter = ""
	}
	return skillsQuery{
		filter: filter,
		query:  cleanSkillsSearch(q.Get("q")),
		skill:  strings.TrimSpace(q.Get("skill")),
	}
}

func cleanSkillsSearch(s string) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, ""))
	if len(s) <= 200 {
		return s
	}
	n := 200
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return strings.TrimSpace(s[:n])
}

type SkillsView struct {
	Available  bool
	Error      string
	Summary    string
	Incomplete bool
	Unread     []string
	Harnesses  []SkillHarnessView
	Omitted    int
	Filter     string
	Query      string
	Filters    []SkillFilterView
	TotalCount int
	ShownCount int
	Groups     []SkillGroupView
	Selected   *SkillGroupView
	Caveat     *Note
}

type SkillHarnessView struct {
	Harness string
	Value   string
	Class   string
	Note    *Note
}

type SkillFilterView struct {
	Key     string
	Label   string
	Count   int
	Href    string
	Current bool
}

type SkillGroupView struct {
	Name         string
	Unnamed      bool
	Description  string
	Where        []string
	Tags         []Cell
	Flags        []Cell
	Copies       []SkillCopyView
	CopyCount    int
	HarnessCount int
	Meta         string
	Duplicate    bool
	Conflict     bool
	Broken       int
	Contents     string
	ContentClass string
	Href         string
	Selected     bool
	SearchText   string
}

type SkillCopyView struct {
	Folder      string
	Harness     string
	Scope       string
	Path        string
	Description string
	Modified    string
	Newest      bool
	Content     string
	ContentNote *Note
	State       Cell
	Readable    bool
}

func skillsHref(filter, query, skill string) string {
	params := url.Values{}
	if filter != "" {
		params.Set("filter", filter)
	}
	if query != "" {
		params.Set("q", query)
	}
	if skill != "" {
		params.Set("skill", skill)
	}
	if len(params) == 0 {
		return "skills"
	}
	return "skills?" + params.Encode()
}

func buildSkills(ctx context.Context, b Backend, q skillsQuery) *SkillsView {
	v := &SkillsView{Filter: q.filter, Query: q.query}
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
	for _, r := range s.Roots {
		if r.State != "observed" && r.State != "missing" {
			v.Unread = append(v.Unread, skillUnread(r))
		}
	}
	notes := &noteSet{next: 2000}
	v.Harnesses = skillHarnesses(s.Roots, notes)
	found := 0
	for _, r := range s.Roots {
		if r.State != "missing" {
			found++
		}
	}
	v.Caveat = notes.note("Compares SKILL.md only, never the rest of the skill folder. Being in a folder does not prove a harness loads the skill.")
	v.Omitted = s.Omitted
	v.TotalCount = len(s.Skills)

	dup, differ, broken := 0, 0, 0
	allGroups := make([]SkillGroupView, 0, len(s.Skills))
	for _, g := range s.Skills {
		gv := skillGroupView(g, q.filter, q.query, s.ReadAt, notes)
		if g.Duplicate {
			dup++
		}
		if g.Conflict {
			differ++
		}
		if g.Broken > 0 {
			broken++
		}
		allGroups = append(allGroups, gv)
	}

	v.Filters = []SkillFilterView{
		{Key: "", Label: "All", Count: len(allGroups), Href: skillsHref("", q.query, ""), Current: q.filter == ""},
		{Key: "differing", Label: "Differ", Count: differ, Href: skillsHref("differing", q.query, ""), Current: q.filter == "differing"},
		{Key: "multiple", Label: "In Several Folders", Count: dup, Href: skillsHref("multiple", q.query, ""), Current: q.filter == "multiple"},
	}

	needle := strings.ToLower(q.query)
	for _, gv := range allGroups {
		if q.filter == "differing" && !gv.Conflict {
			continue
		}
		if q.filter == "multiple" && !gv.Duplicate {
			continue
		}
		if needle != "" && !strings.Contains(gv.SearchText, needle) {
			continue
		}
		v.Groups = append(v.Groups, gv)
	}
	v.ShownCount = len(v.Groups)

	selectedIndex := -1
	if q.skill != "" {
		for i := range v.Groups {
			if v.Groups[i].Name == q.skill {
				selectedIndex = i
				break
			}
		}
	}
	if selectedIndex < 0 && len(v.Groups) > 0 {
		selectedIndex = 0
		for i := range v.Groups {
			if v.Groups[i].Conflict {
				selectedIndex = i
				break
			}
		}
	}
	if selectedIndex >= 0 {
		v.Groups[selectedIndex].Selected = true
		selectedCopy := v.Groups[selectedIndex]
		v.Selected = &selectedCopy
	}

	parts := []string{plural(len(s.Skills)+s.Omitted, "skill")}
	if dup > 0 {
		parts = append(parts, strconv.Itoa(dup)+" in several folders")
	}
	if differ > 0 {
		parts = append(parts, strconv.Itoa(differ)+" differ")
	}
	if broken > 0 {
		parts = append(parts, plural(broken, "broken link"))
	}
	if len(s.Roots) > 0 {
		parts = append(parts, strconv.Itoa(found)+" of "+plural(len(s.Roots), "folder")+" found")
	}
	v.Summary = strings.Join(parts, " · ")
	return v
}

var skillReasons = map[string]string{
	"depth_limit":         "too deep",
	"entry_limit":         "too many entries",
	"unreadable":          "no permission",
	"path_limit":          "path too long",
	"changed_during_scan": "changed while read",
}

func skillReason(state string) string {
	if r, ok := skillReasons[state]; ok {
		return r
	}
	return words(state)
}

func skillUnread(r SkillRoot) string {
	at := skillFolder(r.Folder, r.Harness, r.Scope, r.Project)
	if r.Stopped != "" && r.Folder != "" {
		at += "/" + r.Stopped
	}
	return at + " (" + skillReason(r.State) + ")"
}

func skillRootDetail(r SkillRoot) string {
	at := skillFolder(r.Folder, r.Harness, r.Scope, r.Project)
	var d string
	switch {
	case r.State == "missing":
		d = "missing"
	case r.State != "observed":
		d = plural(r.Skills, "skill") + ", partial: " + skillReason(r.State)
		if r.Stopped != "" {
			d += " at " + r.Stopped
		}
	case r.Skills == 0:
		d = "empty"
	default:
		d = plural(r.Skills, "skill")
	}
	if len(r.Skipped) > 0 {
		d += ", skipped " + strings.Join(r.Skipped, ", ")
	}
	return at + ": " + d
}

func skillHarnesses(roots []SkillRoot, notes *noteSet) []SkillHarnessView {
	type acc struct {
		skills, found int
		partial       bool
		detail        []string
	}
	order := []string{}
	by := map[string]*acc{}
	for _, r := range roots {
		a := by[r.Harness]
		if a == nil {
			a = &acc{}
			by[r.Harness] = a
			order = append(order, r.Harness)
		}
		a.skills += r.Skills
		if r.State != "missing" {
			a.found++
		}
		if r.State != "observed" && r.State != "missing" {
			a.partial = true
		}
		a.detail = append(a.detail, skillRootDetail(r))
	}
	out := []SkillHarnessView{}
	for _, h := range order {
		a := by[h]
		hv := SkillHarnessView{Harness: h, Value: strconv.Itoa(a.skills), Class: ""}
		switch {
		case a.partial:
			hv.Value, hv.Class = hv.Value+" · partial", "warn"
		case a.found == 0:
			hv.Value, hv.Class = "missing", "muted"
		case a.skills == 0:
			hv.Class = "muted"
		}
		hv.Note = notes.note(strings.Join(a.detail, " · "))
		out = append(out, hv)
	}
	return out
}

func skillGroupView(g SkillGroup, filter, query string, now time.Time, notes *noteSet) SkillGroupView {
	gv := SkillGroupView{
		Name:      g.Name,
		Unnamed:   !g.NameDeclared,
		CopyCount: len(g.Installations),
		Duplicate: g.Duplicate,
		Conflict:  g.Conflict,
		Broken:    g.Broken,
		Href:      skillsHref(filter, query, g.Name),
	}
	digests := map[string]int{}
	for _, in := range g.Installations {
		if in.Digest != "" {
			digests[in.Digest]++
		}
	}
	newest := -1
	if g.Conflict {
		var at time.Time
		tie := false
		for i, in := range g.Installations {
			if in.ModifiedAt == nil {
				continue
			}
			switch {
			case in.ModifiedAt.After(at):
				newest, at, tie = i, *in.ModifiedAt, false
			case in.ModifiedAt.Equal(at):
				tie = true
			}
		}
		if tie {
			newest = -1
		}
	}
	seenWhere := map[string]bool{}
	locations := map[string]bool{}
	harnesses := map[string]bool{}
	searchParts := []string{g.Name}
	for i, in := range g.Installations {
		folder := skillFolder(in.Folder, in.Harness, in.Scope, in.Project)
		if !seenWhere[folder] {
			seenWhere[folder] = true
			gv.Where = append(gv.Where, folder)
			searchParts = append(searchParts, folder, in.Harness)
		}
		harnesses[in.Harness] = true
		location := firstNonEmpty(in.Location, folder)
		locations[location] = true
		if gv.Description == "" {
			gv.Description = in.Description
		}
		if in.Description != "" {
			searchParts = append(searchParts, in.Description)
		}
		description := in.Description
		if description == gv.Description {
			description = ""
		}
		c := SkillCopyView{
			Folder:      location,
			Harness:     in.Harness,
			Scope:       skillScopeLabel(in),
			Path:        in.Path,
			Description: description,
			Newest:      i == newest,
			State:       skillState(in.State),
			Readable:    in.State == "observed",
		}
		if in.ModifiedAt != nil {
			c.Modified = "Modified " + age(now, *in.ModifiedAt) + " ago"
		}
		if in.Digest != "" {
			c.Content = skillContentLabel(digests[in.Digest], len(digests), len(g.Installations))
			c.ContentNote = notes.note("Content hash " + in.Digest + ", from SKILL.md only.")
		}
		gv.Copies = append(gv.Copies, c)
	}
	gv.HarnessCount = len(harnesses)
	gv.Meta = "In " + plural(len(locations), "folder") + " · " + plural(gv.HarnessCount, "harness")
	if gv.HarnessCount != 1 {
		gv.Meta = "In " + plural(len(locations), "folder") + " · " + strconv.Itoa(gv.HarnessCount) + " harnesses"
	}
	switch {
	case g.Conflict && newest >= 0:
		gv.Contents, gv.ContentClass = "Contents Differ · Newest in "+gv.Copies[newest].Folder, "info"
	case g.Conflict:
		gv.Contents, gv.ContentClass = "Contents Differ", "info"
	case len(digests) == 1 && gv.CopyCount > 1:
		gv.Contents, gv.ContentClass = "Identical in "+titlePlural(gv.CopyCount, "Folder"), "match"
	case len(digests) == 1:
		gv.Contents, gv.ContentClass = "One Readable Copy", "muted"
	default:
		gv.Contents, gv.ContentClass = "Could Not Be Read", "warn"
	}
	if g.Duplicate {
		state, class := "Identical", "muted"
		if g.Conflict {
			state, class = "Contents Differ", "info"
		}
		gv.Tags = append(gv.Tags, Cell{Value: titlePlural(len(g.Installations), "Folder") + " · " + state, Class: class})
	}
	if g.Broken > 0 {
		gv.Flags = append(gv.Flags, Cell{Value: titlePlural(g.Broken, "Broken Link"), Class: "warn"})
	}
	if gv.Unnamed {
		gv.Flags = append(gv.Flags, Cell{Value: "No Name", Class: "muted"})
	}
	gv.Tags = append(gv.Tags, gv.Flags...)
	gv.SearchText = strings.ToLower(strings.Join(searchParts, " "))
	return gv
}

func titlePlural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

func skillContentLabel(same, distinct, total int) string {
	switch {
	case total == 1:
		return "Hash"
	case distinct == 1:
		return "Identical"
	case same > 1:
		return "Same as " + titlePlural(same-1, "Other")
	}
	return "Differs"
}

func skillFolder(folder, harness, scope, project string) string {
	if folder != "" {
		return folder
	}
	if scope == "project" {
		return harness + " · " + firstNonEmpty(project, "project")
	}
	return harness + " · Your Folder"
}

func skillScopeLabel(in SkillInstallation) string {
	if in.Scope == "project" {
		return "Project · " + firstNonEmpty(in.Project, "project")
	}
	return "Your Folder"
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
