package fixturecore

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
)

func TestLadderAnswersAsTheCoreDoes(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"own list without its first route", `{"action":"ladder","loop":"k-docs","order":["claude-sonnet-b","codex-high-a"]}`, "refused"},
		{"unknown route", `{"action":"ladder","loop":"k-docs","order":["primary","claude-sonnet-b","example-gone"]}`, "refused"},
		{"current route left out", `{"action":"ladder","loop":"k-docs","order":["primary","codex-high-a"]}`, "refused"},
		{"first route's value changed", `{"action":"ladder","loop":"k-docs","order":["primary","claude-sonnet-b","codex-high-a"],"switchAt":{"primary":0.5}}`, "refused"},
		{"value for a route not in the order", `{"action":"ladder","order":["claude-opus-a"],"switchAt":{"codex-high-a":0.5}}`, "refused"},
		{"loop that follows the standard list", `{"action":"ladder","loop":"k-api","order":["primary","claude-opus-a"]}`, "refused"},
		{"values left out", `{"action":"ladder","loop":"k-docs","order":["primary","claude-sonnet-b","codex-high-a"]}`, "unchanged"},
		{"same values", `{"action":"ladder","loop":"k-docs","order":["primary","claude-sonnet-b","codex-high-a"],"switchAt":{"claude-sonnet-b":0.8}}`, "unchanged"},
		{"no values", `{"action":"ladder","loop":"k-docs","order":["primary","claude-sonnet-b","codex-high-a"],"switchAt":{}}`, "preview"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := New(nil)
			raw, err := c.PrepareRoutes(context.Background(), "", json.RawMessage(tc.body), c.form)
			if err != nil {
				t.Fatal(err)
			}
			var got studio.ChangeReply
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			if tc.want == "preview" {
				if got.Preview == nil {
					t.Fatalf("no preview: %s", raw)
				}
				return
			}
			if got.Result == nil || got.Result.Outcome != tc.want {
				t.Fatalf("got %s, want %s", raw, tc.want)
			}
		})
	}
}

func TestLadderClearsEveryValueTheRequestLeavesOut(t *testing.T) {
	c := New(nil)
	body := `{"action":"ladder","order":["claude-opus-a","codex-high-a","claude-sonnet-b","cursor-grok"],"disabled":["cursor-grok"],"switchAt":{"claude-opus-a":0.7,"codex-high-a":1}}`
	raw, err := c.PrepareRoutes(context.Background(), "", json.RawMessage(body), c.form)
	if err != nil {
		t.Fatal(err)
	}
	var got studio.ChangeReply
	if err := json.Unmarshal(raw, &got); err != nil || got.Preview == nil {
		t.Fatalf("no preview: %s", raw)
	}
	if raw, err = c.ConfirmRoutes(context.Background(), "", json.RawMessage(`{"action":"ladder"}`), got.Preview.Form); err != nil || !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("confirm: %s %v", raw, err)
	}
	if v := c.standardRoutes[0].switchAt; v == nil || *v != 0.7 {
		t.Errorf("first route's value = %v, want 0.7", v)
	}
	if v := c.standardRoutes[1].switchAt; v != nil {
		t.Errorf("100%% was kept as %v, want none", *v)
	}
}
