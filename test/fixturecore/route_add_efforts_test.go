package fixturecore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/contract"
)

func TestRoutesOfferTheEffortsANewRouteTakes(t *testing.T) {
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := New(nil)
	read := func(t *testing.T, identifiers bool) (studio.RoutesDoc, map[string]studio.RouteAddEfforts) {
		t.Helper()
		raw, err := c.Routes(context.Background(), identifiers)
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate("routes", raw); err != nil {
			t.Fatal(err)
		}
		var doc studio.RoutesDoc
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		out := map[string]studio.RouteAddEfforts{}
		for _, e := range doc.AddEfforts {
			out[e.Provider] = e
		}
		return doc, out
	}
	set := func(t *testing.T, value string) {
		t.Helper()
		if !c.SetRouteAddEfforts(value) {
			t.Fatalf("value %q is unknown", value)
		}
	}

	_, got := read(t, true)
	if len(got) != 2 || !slices.Contains(got["codex"].Efforts, "minimal") || slices.Contains(got["claude-code"].Efforts, "minimal") || len(got["codex"].Models) == 0 {
		t.Fatalf("normal: %+v", got)
	}
	if _, got = read(t, false); got["codex"].Models != nil {
		t.Fatalf("models without identifiers: %+v", got)
	}
	set(t, "first")
	if _, got = read(t, true); got["codex"].Models != nil || len(got["codex"].Efforts) == 0 {
		t.Fatalf("first read: %+v", got)
	}
	if _, got = read(t, true); got["codex"].Models == nil {
		t.Fatalf("second read: %+v", got)
	}
	set(t, "ceiling")
	if _, got = read(t, true); !slices.Equal(got["codex"].Efforts, []string{"minimal", "low", "medium"}) || len(got["codex"].Models[2].Efforts) != 0 {
		t.Fatalf("ceiling: %+v", got)
	}
	set(t, "ceiling-unread")
	if _, got = read(t, true); len(got) != 2 || len(got["codex"].Efforts) != 0 {
		t.Fatalf("unreadable ceiling: %+v", got)
	}
	set(t, "older")
	if doc, _ := read(t, true); doc.AddEfforts != nil || len(doc.AddAccounts) == 0 {
		t.Fatalf("older: %+v", doc.AddEfforts)
	}
	if c.SetRouteAddEfforts("unknown") {
		t.Error("an unknown value was accepted")
	}
}

func TestRouteAddReviewTakesAnEffortOnEitherList(t *testing.T) {
	for _, tc := range []struct {
		value, loop, account, effort, refusal string
	}{
		{"", "", "acct-3", "high", ""},
		{"", "k-batch", "acct-3", "high", ""},
		{"", "k-batch", "acct-1", "high", ""},
		{"", "", "acct-1", "minimal", `"minimal" is not an effort Looptender knows for a Claude Code route`},
		{"ceiling", "", "acct-3", "medium", ""},
		{"ceiling", "k-batch", "acct-3", "high", "runs effort high, above the ceiling medium"},
		{"ceiling", "", "acct-3", "ultra", "is not on the scale"},
		{"ceiling-unread", "", "acct-3", "low", "the file cannot be read"},
		{"ceiling-unread", "", "acct-3", "", ""},
		{"older", "", "acct-1", "high", ""},
		{"older", "", "acct-3", "high", "Codex CLI routes have no effort override."},
		{"older", "k-batch", "acct-1", "high", "A loop's own list takes a headless route with no effort."},
	} {
		t.Run(strings.Join([]string{tc.value, tc.loop, tc.account, tc.effort}, "/"), func(t *testing.T) {
			c := New(nil)
			c.SetRouteAddEfforts(tc.value)
			body, err := json.Marshal(studio.RouteActionRequest{Action: "add", Loop: tc.loop, Account: tc.account, Model: "example-model", Effort: tc.effort, Limit: "pool-a", Behavior: "headless"})
			if err != nil {
				t.Fatal(err)
			}
			reply := change(t)(c.PrepareRoutes(context.Background(), "", body, "form-session-1"))
			if tc.refusal != "" {
				if reply.Preview != nil || reply.Result == nil || !strings.Contains(reply.Result.Text, tc.refusal) || !strings.HasSuffix(reply.Result.Text, " Nothing was changed.") {
					t.Fatalf("got %+v", reply)
				}
				return
			}
			want := tc.effort
			if want == "" {
				want = "the provider's default"
			}
			if reply.Preview == nil || !slices.ContainsFunc(reply.Preview.Lines, func(line []studio.TextPart) bool {
				return strings.Contains(line[0].T, "Effort: "+want+".")
			}) {
				t.Fatalf("the review does not show the effort: %+v", reply)
			}
		})
	}
}
