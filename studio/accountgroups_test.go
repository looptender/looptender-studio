package studio

import (
	"strings"
	"testing"
)

func groupNames(groups []AccountGroupView) string {
	var out []string
	for _, g := range groups {
		out = append(out, g.Name+" "+g.Count)
	}
	return strings.Join(out, ", ")
}

func buildGroups(part AccountsPart) []AccountGroupView {
	views := make([]AccountView, len(part.Items))
	for i, a := range part.Items {
		views[i] = AccountView{ID: a.ID, Label: a.Label}
	}
	return buildAccountGroups(part, views, &noteSet{})
}

func TestAccountGroupsKeepThePersonsOrderInsideEachProvider(t *testing.T) {
	part := AccountsPart{Complete: true, Items: []Account{
		{ID: "a1", Label: "codex-b", Provider: "codex", ProviderName: "Codex", State: "reported"},
		{ID: "a2", Label: "claude-b", Provider: "claude", ProviderName: "Claude Code", State: "reported"},
		{ID: "a3", Label: "codex-a", Provider: "codex", ProviderName: "Codex"},
		{ID: "a4", Label: "other-a", Provider: "example", ProviderName: "Example", State: "reported"},
	}}
	groups := buildGroups(part)
	if got := groupNames(groups); got != "Claude Code 1 account, Codex 2 accounts, Antigravity none, Grok Build none, Example 1 account" {
		t.Fatalf("groups = %q", got)
	}
	codex := groups[1]
	if codex.Accounts[0].ID != "a1" || codex.Accounts[1].ID != "a3" {
		t.Fatalf("codex order = %+v", codex.Accounts)
	}
	if codex.Accounts[0].CanMoveUp || !codex.Accounts[0].CanMoveDown || !codex.Accounts[1].CanMoveUp || codex.Accounts[1].CanMoveDown {
		t.Fatal("moves must stop at the edges of the provider's section")
	}
	if only := groups[0].Accounts[0]; only.CanMoveUp || only.CanMoveDown {
		t.Fatal("a provider's only account has nowhere to move")
	}
	if codex.NoReadingText != "codex-a reports no usage reading yet." || groups[0].NoReadingText != "" {
		t.Fatalf("no reading = %q, %q", codex.NoReadingText, groups[0].NoReadingText)
	}
}

func TestAccountGroupsDoNotSayNoneForAnIncompleteList(t *testing.T) {
	items := []Account{{ID: "a1", Provider: "codex", ProviderName: "Codex"}}
	for name, part := range map[string]AccountsPart{
		"partial": {Items: items},
		"omitted": {Complete: true, Omitted: 2, Items: items},
	} {
		if got := groupNames(buildGroups(part)); got != "Codex 1 account" {
			t.Errorf("%s: groups = %q", name, got)
		}
	}
}

func TestSwitchAtALimitSitsOnTheProviderItGoverns(t *testing.T) {
	two := 2
	items := []Account{{ID: "a1", Provider: "claude-code"}, {ID: "a2", Provider: "claude-code"}, {ID: "a3", Provider: "claude-code"}, {ID: "a4", Provider: "codex"}, {ID: "a5", Provider: "antigravity"}}
	sw := &Switching{Provider: "claude-code", ProviderName: "Claude Code", Accounts: &two}
	providers := func(claude string) []ProviderUse {
		return []ProviderUse{{Provider: "claude-code", Switch: claude}, {Provider: "codex", Switch: "cli_only"}, {Provider: "antigravity", Switch: "none"}}
	}

	groups := buildGroups(AccountsPart{Complete: true, Items: items, Switching: sw, Providers: providers("studio")})
	claude, codex, antigravity := groups[0], groups[1], groups[2]
	if claude.Switching != sw || claude.Covers != "covers 2 of 3" || !strings.Contains(claude.SwitchNote.Text, "never to another provider") {
		t.Fatalf("claude = %+v", claude)
	}
	if codex.Switching != nil || codex.Switch != "cli_only" || !strings.Contains(codex.SwitchNote.Text, "command line only") {
		t.Fatalf("codex = %+v", codex)
	}
	if antigravity.Switching != nil || antigravity.Switch != "none" || !strings.Contains(antigravity.SwitchNote.Text, "not available") {
		t.Fatalf("antigravity = %+v", antigravity)
	}

	if g := buildGroups(AccountsPart{Complete: true, Omitted: 2, Items: items, Switching: sw, Providers: providers("studio")})[0]; g.Covers != "" || g.Switching == nil {
		t.Fatalf("a partial account list must not say how many the switch covers: %+v", g)
	}
	if g := buildGroups(AccountsPart{Complete: true, Items: items, Switching: sw, Providers: providers("none")})[0]; g.Switching != nil || g.Switch != "none" {
		t.Fatalf("a build without switching must offer no switch: %+v", g)
	}
	if g := buildGroups(AccountsPart{Complete: true, Items: items, Providers: providers("studio")})[0]; g.Switch != "" || g.SwitchNote != nil {
		t.Fatalf("a switch whose state was not reported must not be shown: %+v", g)
	}
	older := buildGroups(AccountsPart{Complete: true, Items: items, Switching: &Switching{On: true}})
	if older[0].Switching == nil || older[1].Switch != "" {
		t.Fatalf("an older core's switch belongs to Claude Code and says nothing of others: %+v", older)
	}
	if g := buildGroups(AccountsPart{Complete: true, Items: items[3:], Switching: sw})[0]; !g.HasHead() || g.Count != "none" {
		t.Fatalf("the switch must stay reachable with no account yet: %+v", g)
	}
}

func TestRouteOrderNamesEachRouteAndTagsItsAccount(t *testing.T) {
	one := 1
	snap := Snapshot{
		Complete: true,
		Accounts: AccountsPart{DefaultRouteOrder: true, DefaultRoutesDiffer: true, RouteOrderLoops: &one,
			Items: []Account{{ID: "a1", Label: "claude-a"}, {ID: "a2", Label: "codex-a"}, {Label: "unsaved"}},
			DefaultRoutes: []DefaultRoute{
				{Rank: 1, Account: "a1", ProviderName: "Claude Code", Model: "model-one", Enter: "same_conversation"},
				{Rank: 2, Account: "a2", ProviderName: "Codex", Model: "model-two", Effort: "high", Enter: "new_conversation"},
				{Rank: 3, Account: "a1", ProviderName: "Claude Code", Model: "model-three", Enter: "headless", Off: true},
				{Rank: 4, ProviderName: "Codex", Model: "model-two", Enter: "new_conversation"},
			}},
		Loops: []Loop{
			{Key: "k-none", Name: "Example C", RouteMode: "none"},
			{Key: "k-own", Name: "Example B", RouteMode: "own", AtLimit: &AtLimit{Text: "next: Codex"}},
			{Key: "k-follows", Name: "Example A", RouteMode: "standard"},
			{Key: "k-archived", Name: "Example D", RouteMode: "own", Archived: true},
		},
	}
	views := []AccountView{{ID: "a1"}, {ID: "a2"}, {}}
	v := buildRouteOrder(snap, views, &noteSet{})
	var got []string
	for _, r := range v.Routes {
		got = append(got, joinNonEmpty("|", r.Label, r.Enter))
	}
	if strings.Join(got, ", ") != "claude-a · model-one, codex-a|new thread, claude-a · model-three|headless, Codex · model-two|new thread" {
		t.Fatalf("routes = %q", got)
	}
	if !v.Routes[2].Off || v.Routes[1].Title != "Codex · model-two · high" {
		t.Fatalf("routes = %+v", v.Routes)
	}
	if views[0].RouteTag != "routes 1, 3" || views[1].RouteTag != "route 2" || views[2].RouteTag != "" {
		t.Fatalf("tags = %q %q %q", views[0].RouteTag, views[1].RouteTag, views[2].RouteTag)
	}
	if !v.Differ || v.IDs != "a1,a2" || v.Count != "1 loop follows · 2 don't" {
		t.Fatalf("order = %+v", v)
	}
	if len(v.Followers) != 3 || v.Followers[0].Mode != "follows" || v.Followers[1].Mode != "own list" || v.Followers[1].AtLimit != "next: Codex" || v.Followers[2].Mode != "no other routes" {
		t.Fatalf("followers = %+v", v.Followers)
	}
	snap.Complete = false
	if got := buildRouteOrder(snap, views, &noteSet{}).Count; got != "1 loop follows" {
		t.Fatalf("a partial read must not count who does not follow: %q", got)
	}
	snap.Complete = true
	unknown := snap
	unknown.Loops = append(append([]Loop{}, snap.Loops...), Loop{Key: "k-unknown", Name: "Example E"})
	if got := buildRouteOrder(unknown, views, &noteSet{}).Count; got != "1 loop follows" {
		t.Fatalf("a loop with no reported mode must not be left out of a count: %q", got)
	}
	snap.Accounts.DefaultRouteOrder = false
	if buildRouteOrder(snap, views, &noteSet{}).Differ {
		t.Fatal("an order that is not linked cannot differ from the account order")
	}
}

func TestRouteOrderCountSaysWhenNoneFollow(t *testing.T) {
	zero, one, three := 0, 1, 3
	for _, tt := range []struct {
		in   *int
		want string
	}{{nil, ""}, {&zero, "no loop follows"}, {&one, "1 loop follows"}, {&three, "3 loops follow"}} {
		if got := buildRouteOrder(Snapshot{Accounts: AccountsPart{RouteOrderLoops: tt.in}}, nil, &noteSet{}).Count; got != tt.want {
			t.Errorf("count = %q, want %q", got, tt.want)
		}
	}
}
