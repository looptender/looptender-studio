package fixturecore

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/looptender/looptender-studio/studio"
)

func TestAnErrorIsTreatedAsALimitOnce(t *testing.T) {
	ctx := context.Background()
	ask := json.RawMessage(`{"action":"resume","asLimit":"` + unknownErrorQuestion + `"}`)
	valid(t, "actionRequest")(ask, nil)
	decode := func(raw json.RawMessage) studio.ChangeReply {
		var out studio.ChangeReply
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, tc := range []struct{ start, between, prepare, confirm string }{
		{"limit", "", "", "done"},
		{"unread", "", "", "done"},
		{"not-offered", "", "as_limit_not_offered", ""},
		{"", "", "question_changed", ""},
		{"limit", "replaced", "", "question_changed"},
		{"limit", "closed", "", "question_changed"},
		{"limit", "unsaved", "", "as_limit_unsaved"},
		{"limit", "window-reset", "", "window_reset"},
	} {
		c := New(nil)
		c.SetUnknownError(tc.start)
		got := decode(valid(t, "changeReply")(c.Prepare(ctx, "", unknownErrorLoop, ask, c.form)))
		if tc.prepare != "" {
			if got.Result == nil || got.Result.Code != tc.prepare {
				t.Errorf("%+v: prepare gave %+v", tc, got.Result)
			}
			continue
		}
		if got.Preview == nil {
			t.Fatalf("%+v: no review: %+v", tc, got.Result)
		}
		if tc.between != "" {
			c.SetUnknownError(tc.between)
		}
		if _, err := c.Confirm(ctx, "", unknownErrorLoop, ask, got.Preview.Form); err == nil {
			t.Errorf("%+v: confirm accepted asLimit", tc)
		}
		end := decode(valid(t, "changeReply")(c.Confirm(ctx, "", unknownErrorLoop, json.RawMessage(resume), got.Preview.Form))).Result
		if end == nil || end.Code != tc.confirm && end.Outcome != tc.confirm {
			t.Errorf("%+v: confirm gave %+v", tc, end)
		}
		if left := c.loops[c.loopIndex(unknownErrorLoop)].NeedsYou; left == (tc.confirm == "done") {
			t.Errorf("%+v: needsYou is %v", tc, left)
		}
	}
	c := New(nil)
	c.SetUnknownError("limit")
	c.changes = "remote"
	if _, err := c.Prepare(ctx, "", unknownErrorLoop, ask, c.form); err == nil {
		t.Error("a remote session prepared the answer")
	}
}
