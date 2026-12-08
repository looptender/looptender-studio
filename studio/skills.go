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
	Omitted    int
	Filter     string
	Query      string
	Filters    []SkillFilterView
	TotalCount int
	ShownCount int
	Groups     []SkillGroupView
	Selected   *SkillGroupView
}

type SkillFilterView struct {
	Key     string
	Label   string
	Count   int
	Href    string
	Current bool
}

type SkillGroupView struct {
	Name            string
	Unnamed         bool
	Description     string
	Where           []string
	Tags            []Cell
	Copies          []SkillCopyView
	ByHarness       []SkillHarnessGroupView
	CopyCount       int
	HarnessCount    int
	Duplicate       bool
	Conflict        bool
	Broken          int
	DistinctDigests int
	DigestSummary   string
	DigestClass     string
	Href            string
	Selected        bool
	SearchText      string
}

type SkillHarnessGroupView struct {
	Harness string
	Count   int
	Copies  []SkillCopyView
}

type SkillCopyView struct {
	Harness       string
	Scope         string
	ScopeLabel    string
	Where         string
	Path          string
	Description   string
	Digest        string
	DigestVariant string
	DigestClass   string
	State         Cell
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
	v.Omitted = s.Omitted
	v.TotalCount = len(s.Skills)

	dup, differ, broken := 0, 0, 0
	allGroups := make([]SkillGroupView, 0, len(s.Skills))
	for _, g := range s.Skills {
		gv := skillGroupView(g, q.filter, q.query)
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
		{Key: "differing", Label: "Differing copies", Count: differ, Href: skillsHref("differing", q.query, ""), Current: q.filter == "differing"},
		{Key: "multiple", Label: "Multiple copies", Count: dup, Href: skillsHref("multiple", q.query, ""), Current: q.filter == "multiple"},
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

func skillGroupView(g SkillGroup, filter, query string) SkillGroupView {
	gv := SkillGroupView{
		Name:      g.Name,
		Unnamed:   !g.NameDeclared,
		CopyCount: len(g.Installations),
		Duplicate: g.Duplicate,
		Conflict:  g.Conflict,
		Broken:    g.Broken,
		Href:      skillsHref(filter, query, g.Name),
	}

	digestIndex := map[string]int{}
	digestCounts := map[string]int{}
	digestOrder := []string{}
	for _, in := range g.Installations {
		if in.Digest == "" {
			continue
		}
		if _, exists := digestIndex[in.Digest]; !exists {
			digestIndex[in.Digest] = len(digestOrder)
			digestOrder = append(digestOrder, in.Digest)
		}
		digestCounts[in.Digest]++
	}
	gv.DistinctDigests = len(digestOrder)

	seenWhere := map[string]bool{}
	harnessOrder := []string{}
	harnessMap := map[string][]SkillCopyView{}
	var searchParts []string
	searchParts = append(searchParts, g.Name)

	for _, in := range g.Installations {
		where := skillWhere(in)
		if !seenWhere[where] {
			seenWhere[where] = true
			gv.Where = append(gv.Where, where)
			searchParts = append(searchParts, where)
		}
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

		variant, digestClass := skillDigestBadge(in.Digest, digestIndex, digestCounts, len(digestOrder), len(g.Installations))
		copyView := SkillCopyView{
			Harness:       in.Harness,
			Scope:         in.Scope,
			ScopeLabel:    skillScopeLabel(in),
			Where:         where,
			Path:          in.Path,
			Description:   description,
			Digest:        firstNonEmpty(in.Digest, dash),
			DigestVariant: variant,
			DigestClass:   digestClass,
			State:         skillState(in.State),
		}
		gv.Copies = append(gv.Copies, copyView)
		if _, ok := harnessMap[in.Harness]; !ok {
			harnessOrder = append(harnessOrder, in.Harness)
		}
		harnessMap[in.Harness] = append(harnessMap[in.Harness], copyView)
	}

	for _, h := range harnessOrder {
		copies := harnessMap[h]
		gv.ByHarness = append(gv.ByHarness, SkillHarnessGroupView{
			Harness: h,
			Count:   len(copies),
			Copies:  copies,
		})
	}
	gv.HarnessCount = len(harnessOrder)

	switch {
	case gv.Conflict && gv.DistinctDigests > 1:
		gv.DigestSummary = strconv.Itoa(gv.DistinctDigests) + " distinct digests across " + strconv.Itoa(gv.CopyCount) + " copies"
		gv.DigestClass = "info"
	case gv.CopyCount > 1 && gv.DistinctDigests == 1:
		gv.DigestSummary = "All " + strconv.Itoa(gv.CopyCount) + " copies share the same digest"
		gv.DigestClass = "match"
	case gv.DistinctDigests == 1:
		gv.DigestSummary = "Single readable copy"
		gv.DigestClass = "muted"
	default:
		gv.DigestSummary = "No readable digest"
		gv.DigestClass = "warn"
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
	gv.SearchText = strings.ToLower(strings.Join(searchParts, " "))
	return gv
}

func skillDigestBadge(digest string, index map[string]int, counts map[string]int, distinct int, total int) (string, string) {
	if digest == "" {
		return "no digest", "warn"
	}
	if distinct > 1 {
		letter := digestVariantLabel(index[digest])
		if counts[digest] > 1 {
			return "Variant " + letter + " · " + strconv.Itoa(counts[digest]) + " match", "info"
		}
		return "Variant " + letter + " · differs", "attn"
	}
	if total > 1 {
		return "matches", "good"
	}
	return "", "muted"
}

func digestVariantLabel(i int) string {
	if i >= 0 && i < 26 {
		return string(rune('A' + i))
	}
	return strconv.Itoa(i + 1)
}

func skillScopeLabel(in SkillInstallation) string {
	if in.Scope == "project" {
		return "project · " + firstNonEmpty(in.Project, "project")
	}
	return "you"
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
