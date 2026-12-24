package studio_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/contract"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

type accountFieldCore struct {
	*fixturecore.Core
	id    string
	value any
}

func (c accountFieldCore) Snapshot(ctx context.Context) (json.RawMessage, error) {
	raw, err := c.Core.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var snap map[string]any
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	for _, item := range snap["accounts"].(map[string]any)["items"].([]any) {
		account := item.(map[string]any)
		delete(account, "defaultLoginReadingsDisagree")
		if account["id"] == c.id && c.value != nil {
			account["defaultLoginReadingsDisagree"] = c.value
		}
	}
	return json.Marshal(snap)
}

const readingsHint = "Readings disagree, check the default login mark"

func TestTheMarkedAccountsRowHintsWhenTheDefaultLoginReadingsDisagree(t *testing.T) {
	for _, tc := range []struct {
		name   string
		marked string
		value  any
		want   bool
	}{
		{"true", "acct-1", true, true},
		{"false", "acct-1", false, false},
		{"absent", "acct-1", nil, false},
		{"true on an account without the mark", "acct-2", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := fixturecore.New(nil)
			core.SetDefaultLoginMarked(tc.marked)
			body := get(t, studio.New(accountFieldCore{core, "acct-1", tc.value}), "/accounts").Body.String()
			if got := strings.Contains(body, "data-default-login-disagree"); got != tc.want {
				t.Fatalf("hint shown = %v, want %v", got, tc.want)
			}
			if !strings.Contains(body, "default login · not checked") {
				t.Fatal("the mark is gone")
			}
			if !tc.want {
				return
			}
			_, row, _ := strings.Cut(body, `data-account-id="acct-1"`)
			row, _, _ = strings.Cut(row, "</tr>")
			mark, hint := strings.Index(row, "data-default-login "), strings.Index(row, "data-default-login-disagree")
			change := strings.Index(row, `data-account-action="set_default_login"`)
			if mark < 0 || hint < mark || change < hint {
				t.Fatalf("mark at %d, hint at %d, Change at %d: want them in that order in one row", mark, hint, change)
			}
			for _, want := range []string{readingsHint, "too far apart to be one subscription", "Change… and Clear… in this row correct it", `aria-label="About the default login readings"`} {
				if strings.Count(row, want) == 0 {
					t.Errorf("the row lacks %q", want)
				}
			}
			tag := row[strings.LastIndex(row[:hint], "<"):]
			tag, _, _ = strings.Cut(tag, ">")
			for _, no := range []string{"warn", "attn", "alert", "error"} {
				if strings.Contains(tag, no) {
					t.Errorf("the hint is styled as %q: %s", no, tag)
				}
			}
		})
	}
}

func TestTheFixtureSendsTheDisagreementOnlyOnTheMarkedAccount(t *testing.T) {
	core := fixturecore.New(nil)
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	disagreeing := func() string {
		raw, err := core.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate("snapshot", raw); err != nil {
			t.Fatal(err)
		}
		var snap studio.Snapshot
		if err := json.Unmarshal(raw, &snap); err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, a := range snap.Accounts.Items {
			if a.DefaultLoginReadingsDisagree {
				ids = append(ids, a.ID)
			}
		}
		return strings.Join(ids, ",")
	}
	core.SetDefaultLoginReadingsDisagree(true)
	if got := disagreeing(); got != "" {
		t.Fatalf("without a mark: %q", got)
	}
	core.SetDefaultLoginMarked("acct-1")
	core.SetDefaultLoginReadingsDisagree(true)
	if got := disagreeing(); got != "acct-1" {
		t.Fatalf("marked: %q", got)
	}
	core.SetDefaultLoginMarked("acct-2")
	if got := disagreeing(); got != "" {
		t.Fatalf("after moving the mark: %q", got)
	}
}
