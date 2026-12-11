package studio

import "testing"

func TestLoopTitlesAreProjectAndRole(t *testing.T) {
	cases := []struct {
		loop Loop
		want string
	}{
		{Loop{Name: "Example App · Coordinator", InternalName: "example-app-coordinator-ag-2", Project: "example-app", NameSource: "set"}, "Example App · Coordinator"},
		{Loop{Name: "example-app · COORDINATOR", InternalName: "example-app-c", Project: "example-app", NameSource: "set"}, "Example-app · Coordinator"},
		{Loop{Name: "ExampleKit Coordinator", InternalName: "examplekit-coord", Project: "examplekit", NameSource: "set"}, "ExampleKit · Coordinator"},
		{Loop{Name: "EXA · Focused contributions", InternalName: "exa-focused", NameSource: "set"}, "EXA · Focused contributions"},
		{Loop{Name: "Release train", InternalName: "rt", Project: "example-app", NameSource: "set"}, "Example-app · Release train"},
		{Loop{Name: "example-app-coordinator-antigravity-2", InternalName: "example-app-coordinator-antigravity-2", Project: "example-app", NameSource: "slug"}, "Example app · Coordinator antigravity"},
		{Loop{Name: "example-docs"}, "Example docs"},
		{Loop{Name: "Nightly report", NameSource: "set"}, "Nightly report"},
		{Loop{Key: "k-x"}, "k-x"},
		{Loop{Name: "Example App · ACP", InternalName: "example-app-acp", Project: "example-app", NameSource: "set"}, "Example App · ACP"},
		{Loop{Name: "example-app · ACP COORDINATOR", InternalName: "example-app-acp-c", Project: "example-app", NameSource: "set"}, "Example-app · ACP coordinator"},
		{Loop{Name: "example-app - QA and CI", InternalName: "example-app-qa", NameSource: "set"}, "Example-app · QA and CI"},
		{Loop{Name: "Fix: login bug", InternalName: "example-fix", NameSource: "set"}, "Fix: login bug"},
	}
	for _, tc := range cases {
		if got := loopTitle(tc.loop); got != tc.want {
			t.Errorf("loopTitle(%q) = %q, want %q", tc.loop.Name, got, tc.want)
		}
	}
}

func TestSameTitlesAreToldApartByRoute(t *testing.T) {
	loops := []Loop{
		{Key: "a", Name: "Example App · Coordinator", InternalName: "example-app-coordinator", Project: "example-app", Account: "claude-a"},
		{Key: "b", Name: "example-app · coordinator", InternalName: "example-app-coordinator-ag", Project: "example-app", Provider: "antigravity", ProviderName: "Antigravity"},
		{Key: "c", Name: "Docs", InternalName: "docs"},
	}
	titleLoops(loops)
	want := []string{"Example App · Coordinator", "Example App · Coordinator", "Docs"}
	distinct := []string{"claude-a", "Antigravity", ""}
	for i, l := range loops {
		if l.Name != want[i] || l.Distinct != distinct[i] {
			t.Errorf("loop %s title %q, want %q", l.Key, l.Name, want[i])
		}
	}
	if loops[1].InternalName != "example-app-coordinator-ag" || loops[2].InternalName != "docs" {
		t.Errorf("internal names changed: %+v", loops)
	}
}

func TestSuccessorsOnTheSameRouteFallBackToTheInternalName(t *testing.T) {
	loops := []Loop{
		{Key: "a", Name: "example-app-coordinator", InternalName: "example-app-coordinator", Project: "example-app", NameSource: "slug", Account: "claude-a"},
		{Key: "b", Name: "example-app-coordinator-2", InternalName: "example-app-coordinator-2", Project: "example-app", NameSource: "slug", Account: "claude-a"},
		{Key: "c", Name: "example-app-coordinator-3", InternalName: "example-app-coordinator-3", Project: "example-app", NameSource: "slug", Account: "codex-a"},
	}
	titleLoops(loops)
	want := []string{"claude-a", "claude-a", "codex-a"}
	twin := []bool{true, true, false}
	for i, l := range loops {
		if l.Name != "Example app · Coordinator" || l.Distinct != want[i] || l.Twin != twin[i] {
			t.Errorf("loop %s title %q distinct %q twin %t, want %q %t", l.Key, l.Name, l.Distinct, l.Twin, want[i], twin[i])
		}
	}
}

func TestAnAllCapsProjectSpellingDoesNotWin(t *testing.T) {
	loops := []Loop{
		{Key: "a", Name: "EXAMPLE-APP · Coordinator", InternalName: "example-app-c", Project: "example-app", NameSource: "set"},
		{Key: "b", Name: "Example-App · Docs", InternalName: "example-app-d", Project: "example-app", NameSource: "set"},
	}
	titleLoops(loops)
	if loops[0].Name != "Example-App · Coordinator" || loops[1].Name != "Example-App · Docs" {
		t.Errorf("titles %q, %q", loops[0].Name, loops[1].Name)
	}
}

func TestAnOlderCoreGetsNoInternalName(t *testing.T) {
	loops := []Loop{{Key: "a", Name: "Example API"}, {Key: "b", Name: "example-docs"}}
	titleLoops(loops)
	for _, l := range loops {
		if l.InternalName != "" {
			t.Errorf("loop %s: a display name was taken for the CLI name: %q", l.Key, l.InternalName)
		}
	}
}
