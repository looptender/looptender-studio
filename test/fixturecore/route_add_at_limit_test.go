package fixturecore

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/looptender/looptender-studio/studio"
)

func TestRouteAddReviewListsWhatEachLoopDoesAtALimit(t *testing.T) {
	prepare := func(t *testing.T, c *Core, loop string) *studio.Preview {
		body, err := json.Marshal(studio.RouteActionRequest{Action: "add", Loop: loop, Account: "acct-1", Model: "example-model", Limit: "pool-a", Behavior: "headless"})
		if err != nil {
			t.Fatal(err)
		}
		reply := change(t)(c.PrepareRoutes(context.Background(), "", body, "form-session-1"))
		if reply.Preview == nil {
			t.Fatalf("no preview: %+v", reply)
		}
		for _, row := range reply.Preview.LoopsAtLimit {
			if (row.AtLimit == nil) != (row.Problem != "" && row.Text != "") {
				t.Fatalf("a row must carry a line or a problem with its text: %+v", row)
			}
		}
		return reply.Preview
	}
	for _, tc := range []struct {
		value, loop string
		want        map[string]string
	}{
		{"", "", map[string]string{"k-api": "next", "k-site": "held", "k-old": "stopped"}},
		{"unread", "", map[string]string{"k-api": "next", "k-site": "records_unavailable", "k-old": "stopped", "k-held": "configuration_unavailable"}},
		{"older", "", map[string]string{}},
		{"", "k-batch", map[string]string{"k-batch": "waits"}},
		{"unread", "k-batch", map[string]string{"k-batch": "records_unavailable"}},
	} {
		t.Run(tc.value+"/"+tc.loop, func(t *testing.T) {
			c := New(nil)
			if !c.SetRouteAddAtLimit(tc.value) {
				t.Fatalf("value %q is unknown", tc.value)
			}
			rows := prepare(t, c, tc.loop).LoopsAtLimit
			got := map[string]string{}
			for _, row := range rows {
				got[row.Key] = row.Problem
				if row.AtLimit != nil {
					got[row.Key] = row.AtLimit.Kind
				}
			}
			if len(got) != len(tc.want) || len(rows) != len(tc.want) {
				t.Fatalf("rows = %v, want %v", got, tc.want)
			}
			for key, want := range tc.want {
				if got[key] != want {
					t.Errorf("%s = %q, want %q", key, got[key], want)
				}
			}
		})
	}
	if New(nil).SetRouteAddAtLimit("unknown") {
		t.Error("an unknown value was accepted")
	}
}
