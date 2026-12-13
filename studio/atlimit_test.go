package studio

import "testing"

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
