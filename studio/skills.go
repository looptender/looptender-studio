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
	Documents     bool         `json:"documents,omitempty"`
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

	RouteFoldersOmitted int    `json:"routeFoldersOmitted,omitempty"`
	RouteFoldersProblem string `json:"routeFoldersProblem,omitempty"`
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

	Routes        []SkillRoute `json:"routes,omitempty"`
	DefaultFolder string       `json:"defaultFolder,omitempty"`
}

type SkillRoute struct {
	Rank         int    `json:"rank"`
	ID           string `json:"id,omitempty"`
	ProviderName string `json:"providerName"`
	Model        string `json:"model"`
	Effort       string `json:"effort,omitempty"`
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
	route  string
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
		route:  skillRouteKey(q.Get("route")),
		skill:  strings.TrimSpace(q.Get("skill")),
	}
}

func skillRouteKey(s string) string {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 1 || n > 999 {
		return ""
	}
	return strconv.Itoa(n)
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
	Routes     []SkillRouteView
	Route      *SkillRouteView
	RouteParam string
	RoutesLeft int
	RoutesDown *Note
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

type SkillRouteView struct {
	Key     string
	Label   string
	Value   string
	Class   string
	Href    string
	Current bool
	Note    *Note
	Summary string
	Default string
	folder  string
	marks   map[string]Cell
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
	RouteMark    *Cell
}

type SkillCopyView struct {
	Personal    bool
	Digest      string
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

func skillsHref(filter, query, route, skill string) string {
	params := url.Values{}
	if filter != "" {
		params.Set("filter", filter)
	}
	if query != "" {
		params.Set("q", query)
	}
	if route != "" {
		params.Set("route", route)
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
	own := []SkillRoot{}
	for _, r := range s.Roots {
		if r.Scope != "route" {
			own = append(own, r)
		}
	}
	v.Harnesses = skillHarnesses(own, notes)
	v.Routes = skillRoutes(s, q, notes)
	v.RoutesLeft = s.RouteFoldersOmitted
	if s.RouteFoldersProblem != "" {
		reason := firstNonEmpty(skillRouteProblems[s.RouteFoldersProblem], words(s.RouteFoldersProblem))
		v.Incomplete = true
		v.Unread = append(v.Unread, "route login folders ("+reason+")")
		v.RoutesDown = notes.note("Route login folders were not read: " + reason + ". The skills a switched route loads are not shown.")
	}
	for i := range v.Routes {
		if v.Routes[i].Current {
			v.Route = &v.Routes[i]
			v.RouteParam = v.Routes[i].Key
		}
	}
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
		gv := skillGroupView(g, q.filter, q.query, v.RouteParam, s.ReadAt, notes)
		if v.Route != nil {
			if c, ok := v.Route.marks[g.Name]; ok {
				gv.RouteMark = &c
			}
		}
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
		{Key: "", Label: "All", Count: len(allGroups), Href: skillsHref("", q.query, v.RouteParam, ""), Current: q.filter == ""},
		{Key: "differing", Label: "Differ", Count: differ, Href: skillsHref("differing", q.query, v.RouteParam, ""), Current: q.filter == "differing"},
		{Key: "multiple", Label: "In several folders", Count: dup, Href: skillsHref("multiple", q.query, v.RouteParam, ""), Current: q.filter == "multiple"},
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
		if v.Route != nil && gv.RouteMark == nil {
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
		parts = append(parts, skillDifferenceCount(differ))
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

func skillGroupView(g SkillGroup, filter, query, route string, now time.Time, notes *noteSet) SkillGroupView {
	gv := SkillGroupView{
		Name:      g.Name,
		Unnamed:   !g.NameDeclared,
		CopyCount: len(g.Installations),
		Duplicate: g.Duplicate,
		Conflict:  g.Conflict,
		Broken:    g.Broken,
		Href:      skillsHref(filter, query, route, g.Name),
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
			Digest:      in.Digest,
			Personal:    in.Scope == "user",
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
		gv.Contents, gv.ContentClass = "Contents differ · newest in "+gv.Copies[newest].Folder, "info"
	case g.Conflict:
		gv.Contents, gv.ContentClass = "Contents differ", "info"
	case len(digests) == 1 && gv.CopyCount > 1:
		gv.Contents, gv.ContentClass = "Identical in "+countPlural(gv.CopyCount, "folder"), "match"
	case len(digests) == 1:
		gv.Contents, gv.ContentClass = "One readable copy", "muted"
	default:
		gv.Contents, gv.ContentClass = "Could not be read", "warn"
	}
	if g.Duplicate {
		state, class := "Identical", "muted"
		if g.Conflict {
			state, class = "Contents differ", "info"
		}
		gv.Tags = append(gv.Tags, Cell{Value: countPlural(len(g.Installations), "folder") + " · " + state, Class: class})
	}
	if g.Broken > 0 {
		gv.Flags = append(gv.Flags, Cell{Value: countPlural(g.Broken, "broken link"), Class: "warn"})
	}
	if gv.Unnamed {
		gv.Flags = append(gv.Flags, Cell{Value: "No name", Class: "muted"})
	}
	gv.Tags = append(gv.Tags, gv.Flags...)
	gv.SearchText = strings.ToLower(strings.Join(searchParts, " "))
	return gv
}

func skillDifferenceCount(n int) string {
	if n == 1 {
		return "1 differs"
	}
	return strconv.Itoa(n) + " differ"
}

func countPlural(n int, word string) string {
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
		return "Same as " + countPlural(same-1, "other")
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
	return harness + " · your folder"
}

func skillScopeLabel(in SkillInstallation) string {
	if in.Scope == "project" {
		return "Project · " + firstNonEmpty(in.Project, "project")
	}
	if in.Scope == "route" {
		return "Route login folder"
	}
	return "Your folder"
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

var skillRouteProblems = map[string]string{
	"routes_unreadable":              "routes.yaml could not be read",
	"catalog_unreadable":             "the accounts list could not be read",
	"accounts_directory_unavailable": "the accounts folder is unavailable",
}

func skillRouteName(routes []SkillRoute) string {
	ranks := []string{}
	for _, r := range routes {
		ranks = append(ranks, strconv.Itoa(r.Rank))
	}
	if len(ranks) == 1 {
		return "Route " + ranks[0]
	}
	return "Routes " + strings.Join(ranks, ", ")
}

func skillRouteModels(routes []SkillRoute) string {
	parts := []string{}
	for _, r := range routes {
		p := "Route " + strconv.Itoa(r.Rank) + ": " + strings.TrimSpace(r.ProviderName+" "+r.Model+" "+r.Effort)
		parts = append(parts, p)
	}
	return strings.Join(parts, " · ")
}

func skillDigests(g SkillGroup, match func(SkillInstallation) bool) (map[string]bool, bool) {
	digests := map[string]bool{}
	found := false
	for _, in := range g.Installations {
		if match(in) {
			found = true
			if in.Digest != "" {
				digests[in.Digest] = true
			}
		}
	}
	return digests, found
}

func sameDigests(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

func skillRoutes(s Skills, q skillsQuery, notes *noteSet) []SkillRouteView {
	out := []SkillRouteView{}
	for _, r := range s.Roots {
		if r.Scope != "route" || len(r.Routes) == 0 {
			continue
		}
		key := strconv.Itoa(r.Routes[0].Rank)
		current := false
		for _, rt := range r.Routes {
			if q.route == strconv.Itoa(rt.Rank) {
				current = true
			}
		}
		rv := SkillRouteView{Key: key, Label: skillRouteName(r.Routes), Default: r.DefaultFolder, folder: r.Folder, marks: map[string]Cell{},
			Current: current, Value: plural(r.Skills, "skill")}
		onlyHere, notHere, differ := 0, 0, 0
		inRoute := func(in SkillInstallation) bool { return in.Scope == "route" && in.Folder == r.Folder }
		inDefault := func(in SkillInstallation) bool { return in.Scope == "user" && in.Folder == r.DefaultFolder }
		for _, g := range s.Skills {
			here, okHere := skillDigests(g, inRoute)
			there, okThere := skillDigests(g, inDefault)
			switch {
			case okHere && !okThere && r.DefaultFolder != "":
				onlyHere++
				rv.marks[g.Name] = Cell{Value: "Only Here", Class: "info"}
			case okThere && !okHere:
				notHere++
				rv.marks[g.Name] = Cell{Value: "Not Loaded", Class: "muted"}
			case okHere && okThere && !sameDigests(here, there):
				differ++
				rv.marks[g.Name] = Cell{Value: "Differs", Class: "info"}
			case okHere:
				rv.marks[g.Name] = Cell{}
			}
		}
		changes := []string{}
		if onlyHere > 0 {
			changes = append(changes, strconv.Itoa(onlyHere)+" only here")
		}
		if notHere > 0 {
			changes = append(changes, strconv.Itoa(notHere)+" not loaded")
		}
		if differ > 0 {
			changes = append(changes, skillDifferenceCount(differ))
		}
		switch {
		case r.State == "missing":
			rv.Value, rv.Class = "missing", "muted"
		case r.State != "observed":
			rv.Value, rv.Class = rv.Value+" · partial", "warn"
		case len(changes) > 0:
			rv.Value += " · " + strings.Join(changes, " · ")
			rv.Class = "info"
		case r.Skills == 0:
			rv.Class = "muted"
		}
		vs := "same as " + firstNonEmpty(r.DefaultFolder, "the default folder")
		if len(changes) > 0 {
			vs = strings.Join(changes, " · ") + " vs " + firstNonEmpty(r.DefaultFolder, "the default folder")
		}
		if r.State == "missing" {
			vs = "no skills folder; loads no personal skills"
		}
		rv.Summary = plural(r.Skills, "skill") + " · " + vs
		rv.Note = notes.note(skillRouteModels(r.Routes) + ". Its login folder's skills/ replaces " + firstNonEmpty(r.DefaultFolder, "the default folder") + ". " + skillRootDetail(r) + ".")
		if rv.Current {
			rv.Href = skillsHref(q.filter, q.query, "", "")
		} else {
			rv.Href = skillsHref(q.filter, q.query, key, "")
		}
		out = append(out, rv)
	}
	return out
}
