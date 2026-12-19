package studio

import (
	"net/url"
	"strconv"
	"strings"
)

type AccountGroupView struct {
	Provider      string
	Name          string
	Count         string
	Accounts      []*AccountView
	Use           *ProviderUseView
	Switch        string
	SwitchNote    *Note
	Switching     *Switching
	Covers        string
	NoReadingText string
	LoginLines    []LoginLineView
}

func (g AccountGroupView) HasHead() bool { return len(g.Accounts) > 0 || g.Switching != nil }

type DefaultRouteView struct {
	Rank  int
	Label string
	Title string
	Enter string
	Off   bool
}

type RouteFollowerView struct {
	Name    string
	Sub     string
	Href    string
	Mode    string
	AtLimit string
}

type RouteOrderView struct {
	Linked    bool
	Note      *Note
	Routes    []DefaultRouteView
	Differ    bool
	IDs       string
	Count     string
	Followers []RouteFollowerView
}

type accountProvider struct{ id, name string }

var accountProviders = []accountProvider{
	{"claude-code", "Claude Code"},
	{"codex", "Codex"},
	{"antigravity", "Antigravity"},
	{"cursor", "Grok Build"},
}

var routeEnterTags = map[string]string{
	"new_conversation": "new thread",
	"headless":         "headless",
}

var followerModes = map[string]string{
	"standard": "follows",
	"own":      "own list",
	"none":     "no other routes",
}

func accountGroupID(provider, name string) string {
	for _, p := range accountProviders {
		if provider == p.id || name == p.name {
			return p.id
		}
	}
	return firstNonEmpty(provider, name)
}

func connectProviderName(provider string) string {
	for _, p := range accountProviders {
		if provider == p.id {
			return p.name
		}
	}
	return provider
}

func buildConnectProviders(providers []string) []ConnectProviderView {
	if len(providers) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(providers))
	out := make([]ConnectProviderView, 0, len(providers))
	for _, raw := range providers {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, ConnectProviderView{ID: id, Name: connectProviderName(id)})
	}
	return out
}

func buildAccountGroups(part AccountsPart, views []AccountView, notes *noteSet) []AccountGroupView {
	groups := map[string]*AccountGroupView{}
	var order []string
	add := func(id, name string) *AccountGroupView {
		g, ok := groups[id]
		if !ok {
			g = &AccountGroupView{Provider: id, Name: firstNonEmpty(name, id, "Other")}
			groups[id] = g
			order = append(order, id)
		}
		return g
	}
	for _, p := range accountProviders {
		add(p.id, p.name)
	}
	noReading := map[string][]string{}
	for i, a := range part.Items {
		id := accountGroupID(a.Provider, a.ProviderName)
		g := add(id, a.ProviderName)
		g.Accounts = append(g.Accounts, &views[i])
		if a.State != "reported" {
			noReading[id] = append(noReading[id], a.Label)
		}
	}
	for _, pu := range part.Providers {
		g, ok := groups[accountGroupID(pu.Provider, pu.ProviderName)]
		if !ok {
			continue
		}
		v := buildProviderUse(pu, notes)
		g.Use, g.Switch = &v, pu.Switch
	}
	if sw := part.Switching; sw != nil {
		g := add(accountGroupID(firstNonEmpty(sw.Provider, "claude-code"), sw.ProviderName), sw.ProviderName)
		if g.Switch == "" || g.Switch == "studio" {
			g.Switch, g.Switching = "studio", sw
		}
	}
	for _, g := range groups {
		if g.Switch == "studio" && g.Switching == nil {
			g.Switch = ""
		}
	}
	partial := !part.Complete || part.Omitted > 0
	out := make([]AccountGroupView, 0, len(order))
	for _, id := range order {
		g := groups[id]
		n := len(g.Accounts)
		if n == 0 && g.Switching == nil && partial {
			continue
		}
		for i := range g.Accounts {
			g.Accounts[i].CanMoveUp = i > 0
			g.Accounts[i].CanMoveDown = i+1 < n
		}
		g.Count = "none"
		if n > 0 {
			g.Count = plural(n, "account")
		}
		if !partial && g.Switching != nil && g.Switching.Accounts != nil && *g.Switching.Accounts != n {
			g.Covers = "covers " + strconv.Itoa(*g.Switching.Accounts) + " of " + strconv.Itoa(n)
		}
		if n > 0 || g.Switching != nil {
			g.SwitchNote = switchNote(*g, notes)
		}
		g.NoReadingText = noReadingText(noReading[id])
		out = append(out, *g)
	}
	return out
}

func switchNote(g AccountGroupView, notes *noteSet) *Note {
	only := "It moves a session between this provider's accounts only, never to another provider."
	switch {
	case g.Switching != nil:
		return notes.note("At a limit, switching moves a session to another account.", only, "Off, sessions stay on their account.")
	case g.Switch == "cli_only":
		return notes.note("Switching for "+g.Name+" can be set up from the command line only, not here.", only)
	case g.Switch == "none":
		return notes.note("Switching between accounts is not available for " + g.Name + " here. Sessions stay on their account.")
	}
	return nil
}

func buildRouteOrder(snap Snapshot, views []AccountView, notes *noteSet) RouteOrderView {
	part := snap.Accounts
	v := RouteOrderView{Linked: part.DefaultRouteOrder, Differ: part.DefaultRouteOrder && part.DefaultRoutesDiffer}
	text := "Off: the account order below is display only."
	if v.Linked {
		text = "Linked: moving an account within its provider also moves its routes, after a review."
	}
	v.Note = notes.note(text, "Routes move between providers only in Edit order.")
	labels := map[string]string{}
	ids := make([]string, 0, len(part.Items))
	for _, a := range part.Items {
		if a.ID != "" {
			labels[a.ID] = a.Label
			ids = append(ids, a.ID)
		}
	}
	v.IDs = strings.Join(ids, ",")
	perAccount := map[string]int{}
	for _, r := range part.DefaultRoutes {
		perAccount[r.Account]++
	}
	ranks := map[string][]string{}
	for _, r := range part.DefaultRoutes {
		rv := DefaultRouteView{Rank: r.Rank, Enter: routeEnterTags[r.Enter], Off: r.Off}
		rv.Title = joinNonEmpty(" · ", firstNonEmpty(r.ProviderName, r.Provider), r.Model, r.Effort)
		label := labels[r.Account]
		switch {
		case label == "":
			rv.Label = joinNonEmpty(" · ", firstNonEmpty(r.ProviderName, r.Provider), r.Model)
		case perAccount[r.Account] > 1:
			rv.Label = joinNonEmpty(" · ", label, r.Model)
		default:
			rv.Label = label
		}
		if label != "" {
			ranks[r.Account] = append(ranks[r.Account], strconv.Itoa(r.Rank))
		}
		v.Routes = append(v.Routes, rv)
	}
	for i := range views {
		if at := ranks[views[i].ID]; len(at) == 1 {
			views[i].RouteTag = "route " + at[0]
		} else if len(at) > 1 {
			views[i].RouteTag = "routes " + strings.Join(at, ", ")
		}
	}
	if part.RouteOrderLoops == nil {
		return v
	}
	others, allKnown := 0, snap.Complete
	for _, l := range snap.Loops {
		if !l.Archived && !l.Inactive && followerModes[l.RouteMode] == "" {
			allKnown = false
		}
	}
	for _, mode := range []string{"standard", "own", "none"} {
		for _, l := range snap.Loops {
			if l.Archived || l.Inactive || l.RouteMode != mode {
				continue
			}
			f := RouteFollowerView{Name: l.Name, Sub: l.Distinct, Href: "./?loop=" + url.QueryEscape(l.Key), Mode: followerModes[mode]}
			if l.AtLimit != nil {
				f.AtLimit = l.AtLimit.Text
			}
			v.Followers = append(v.Followers, f)
			if mode != "standard" {
				others++
			}
		}
	}
	n := *part.RouteOrderLoops
	v.Count = plural(n, "loop") + " follow"
	if n == 1 {
		v.Count = "1 loop follows"
	}
	if n == 0 {
		v.Count = "no loop follows"
	}
	if !allKnown {
		return v
	}
	if others == 1 {
		v.Count += " · 1 doesn't"
	} else if others > 1 {
		v.Count += " · " + strconv.Itoa(others) + " don't"
	}
	return v
}
