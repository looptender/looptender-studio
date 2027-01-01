package studio_test

import (
	"context"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/contract"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestTheLoopDetailShowsHowToCarryOn(t *testing.T) {
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	ready := []string{`data-carry-on="ready"`, "Carry on meanwhile", "resets at <time datetime=", "uncommitted changes stay behind.", "Show identifiers in Settings</a> to see the command."}
	sentence := []string{"<dt>Brief</dt>", "data-carry-command ", "to see the command."}
	for value, tc := range map[string]struct {
		want, absent []string
		line         string
	}{
		"":             {nil, []string{"data-carry-on"}, ""},
		"ready":        {append(ready, "<dd>Not written yet</dd>"), []string{"<dd>Written</dd>", "<dt>Resets</dt>"}, "Can carry on in a lane"},
		"brief":        {append(ready, "<dd>Written</dd>"), []string{"Not written yet"}, "Can carry on in a lane"},
		"no-reset":     {[]string{"no known reset time", "Not written yet"}, []string{"<dt>Resets</dt>", "resets at"}, "Can carry on in a lane"},
		"needs-setup":  {[]string{`data-carry-on="needs_setup"`, "the loop needs a lane route", "resets at <time datetime="}, sentence, "Lanes not set up to carry on"},
		"routes-spent": {[]string{`data-carry-on="routes_spent"`, "No lane route of this loop can start now", "resets at <time datetime="}, sentence, "No lane route free to carry on"},
	} {
		core := fixturecore.New(nil)
		if !core.SetCarryOn(value) {
			t.Fatalf("the fixture refused %q", value)
		}
		raw, err := core.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate("snapshot", raw); err != nil {
			t.Errorf("%q: %v", value, err)
		}
		hasCommand := strings.Contains(string(raw), "lanes spawn --id")
		if want := value == "ready" || value == "brief" || value == "no-reset"; hasCommand != want {
			t.Errorf("%q: the core sends a command: %v", value, hasCommand)
		}
		for _, path := range []string{"/?loop=k-docs", "/work?loop=k-docs"} {
			body := get(t, studio.New(core), path).Body.String()
			_, detail, _ := strings.Cut(body, `class="loop-detail`)
			for _, want := range tc.want {
				if !strings.Contains(detail, want) {
					t.Errorf("%q: %s lacks %q", value, path, want)
				}
			}
			for _, absent := range append(tc.absent, "lanes spawn", "/private/example", "lane-docs") {
				if strings.Contains(detail, absent) {
					t.Errorf("%q: %s has %q", value, path, absent)
				}
			}
		}
		overview := get(t, studio.New(core), "/").Body.String()
		if tc.line == "" && strings.Contains(overview, "data-carry-on-line") || tc.line != "" && !strings.Contains(overview, "data-carry-on-line>"+tc.line+"<") {
			t.Errorf("%q: Overview does not say %q", value, tc.line)
		}
	}
}
