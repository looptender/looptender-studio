package studio

import (
	"strings"
	"testing"
)

func TestSwitchingCoversNamesProviderCountAndOthers(t *testing.T) {
	two := 2
	a := AccountsPart{
		Switching: &Switching{Provider: "claude-code", ProviderName: "Claude Code", Accounts: &two},
		Items:     []Account{{Provider: "claude-code", ProviderName: "Claude Code"}, {Provider: "codex", ProviderName: "Codex"}, {Provider: "antigravity", ProviderName: "Antigravity"}, {Provider: "codex", ProviderName: "Codex"}},
	}
	covers, note := switchingCovers(a, &noteSet{})
	if covers != "Claude Code only · 2 accounts" {
		t.Fatalf("covers = %q", covers)
	}
	if note == nil || note.Text != "Moves a Claude Code session between Claude Code accounts only, never to another provider. Not covered: Codex, Antigravity." {
		t.Fatalf("note = %+v", note)
	}
	alias := AccountsPart{Switching: a.Switching, Items: []Account{{Provider: "claude", ProviderName: "Claude Code"}}}
	if _, note := switchingCovers(alias, &noteSet{}); note == nil || strings.Contains(note.Text, "Not covered") {
		t.Fatalf("the covered provider must never be listed as not covered: %+v", note)
	}
	if covers, note := switchingCovers(AccountsPart{Switching: &Switching{On: true}}, &noteSet{}); covers != "" || note != nil {
		t.Fatalf("an older core that names no provider must add nothing: %q %+v", covers, note)
	}
}

func TestRouteOrderLoopsSaysWhenNoneFollow(t *testing.T) {
	zero, three, one := 0, 3, 1
	for _, tt := range []struct {
		in   *int
		want string
	}{{nil, ""}, {&zero, "no loop follows it"}, {&one, "1 loop follows it"}, {&three, "3 loops follow it"}} {
		if got, _ := routeOrderLoops(AccountsPart{RouteOrderLoops: tt.in}, &noteSet{}); got != tt.want {
			t.Fatalf("routeOrderLoops(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestStandardRoutesHeaderHasOneTruthfulState(t *testing.T) {
	route := []StandardRoute{{Rank: 1, Provider: "codex", Model: "gpt-5.3-codex"}}
	for _, tt := range []struct {
		name   string
		state  string
		linked bool
		routes []StandardRoute
		label  string
		link   string
	}{
		{"missing and linked", "missing", true, nil, "Empty", "Linked to account order · nothing to order yet"},
		{"missing, not linked", "missing", false, nil, "Not configured", ""},
		{"written but empty", "ok", true, nil, "Empty", "Linked to account order · nothing to order yet"},
		{"configured and linked", "ok", true, route, "Configured", "Linked to account order"},
		{"configured, not linked", "ok", false, route, "Configured", ""},
		{"unreadable and linked", "unreadable", true, nil, "Unreadable", "Linked to account order"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var doc RoutesDoc
			doc.SchemaVersion = SchemaVersion
			doc.Standard.State, doc.Standard.DefaultRouteOrder, doc.Standard.Routes = tt.state, tt.linked, tt.routes
			v := buildRoutesFromDoc(doc)
			if v.StandardLabel != tt.label || v.StandardLink != tt.link {
				t.Fatalf("label %q link %q, want %q %q", v.StandardLabel, v.StandardLink, tt.label, tt.link)
			}
		})
	}
}

func TestAtLimitLineOnLoopsAndAccounts(t *testing.T) {
	loops := []Loop{
		{Key: "k-a", Name: "Example A", InternalName: "example-a", AtLimit: &AtLimit{Kind: "next", Text: "next: Codex · gpt-5.3-codex", Detail: "First ready route."}},
		{Key: "k-b", Name: "Example B", InternalName: "example-b"},
	}
	v := buildAtLimit(loops[0].AtLimit, &noteSet{})
	if v == nil || v.Class != "good" || v.Text != "next: Codex · gpt-5.3-codex" || v.Note == nil {
		t.Fatalf("buildAtLimit = %+v", v)
	}
	if buildAtLimit(nil, &noteSet{}) != nil {
		t.Fatal("a loop with no line from core must show none")
	}
	got := accountLoopsAtLimit(Account{Loops: []string{"example-a", "example-b"}}, loopsAtLimit(loops))
	if got != "At a limit: Example A: next: Codex · gpt-5.3-codex; example-b" {
		t.Fatalf("account loops = %q", got)
	}
	if got := accountLoopsAtLimit(Account{Loops: []string{"example-b"}}, loopsAtLimit(loops)); got != "" {
		t.Fatalf("no line known must keep the plain list: %q", got)
	}
	for _, c := range loopDirectory(loops).Loops {
		if (c.Key == "k-a") != (c.AtLimit != nil) {
			t.Fatalf("the loop directory must carry exactly the loops' lines: %+v", c)
		}
	}
}

func TestAccountLoopsCellCarriesAtLimitNote(t *testing.T) {
	snap := Snapshot{
		Loops: []Loop{
			{Key: "k-a", Name: "Example A", InternalName: "example-a", AtLimit: &AtLimit{Kind: "holds", Why: "new_thread_cap", Text: "holds for you · new-thread cap used"}},
		},
		Accounts: AccountsPart{Items: []Account{
			{ID: "acct-a", Label: "example-a-account", Provider: "codex", Loops: []string{"example-a"}},
			{ID: "acct-b", Label: "example-b-account", Provider: "codex", Loops: []string{"example-a"}, Warning: "Sign-in expired."},
		}},
	}
	b := buildBoard(snap, testNow, "")
	if n := b.Accounts[0].Loops.Note; n == nil || n.Text != "At a limit: Example A: holds for you · new-thread cap used" {
		t.Fatalf("loops note = %+v", n)
	}
	if n := b.Accounts[1].Loops.Note; n != nil && n.Text == "At a limit: Example A: holds for you · new-thread cap used" {
		t.Fatalf("a warning must keep its own note: %+v", n)
	}
	if v := buildAtLimit(snap.Loops[0].AtLimit, &noteSet{}); v == nil || v.Class != "attn" || v.Note != nil {
		t.Fatalf("holds line = %+v", v)
	}
}

func TestRouteCardAtLimitWithoutDetailHasNoNote(t *testing.T) {
	var doc RoutesDoc
	doc.SchemaVersion = SchemaVersion
	doc.Loops = []LoopRoutes{{Key: "k-a"}}
	v := buildRoutesFromDoc(doc)
	arrangeRouteLoops(v, LoopDirectory{Loops: []LoopChoice{{Key: "k-a", Title: "Example A", AtLimit: &AtLimit{Kind: "waits", Text: "waits for reset · no other route"}}}})
	if len(v.Loops) != 1 || v.Loops[0].AtLimit == nil || v.Loops[0].AtLimit.Note != nil {
		t.Fatalf("route card = %+v", v.Loops)
	}
}
