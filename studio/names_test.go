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
	want := []string{"Example App · Coordinator · claude-a", "Example App · Coordinator · Antigravity", "Docs"}
	for i, l := range loops {
		if l.Name != want[i] {
			t.Errorf("loop %s title %q, want %q", l.Key, l.Name, want[i])
		}
	}
	if loops[1].InternalName != "example-app-coordinator-ag" || loops[2].InternalName != "docs" {
		t.Errorf("internal names changed: %+v", loops)
	}
}
