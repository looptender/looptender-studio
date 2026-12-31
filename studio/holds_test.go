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

func TestAccountsShowHolds(t *testing.T) {
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	const clear, clearAll, narrow = `data-account-action="clear_account_hold"`, `data-account-action="clear_provider_restriction"`, `data-account-action="narrow_provider_restriction"`
	for value, tc := range map[string]struct{ want, absent []string }{
		"":         {nil, []string{"data-account-holds", "data-account-held", clear, clearAll, narrow}},
		"account":  {[]string{"this Claude Code account held", "refused for a plan or billing reason · billing_error, HTTP 402 · 3h ago", "2 loops waiting", "data-account-held", clear}, []string{clearAll, narrow}},
		"provider": {[]string{"every account held", "refused on claude-a · permission_error, HTTP 403", clearAll, narrow}, []string{clear, "data-account-held", "hold only one account"}},
		"several":  {[]string{"refused on claude-a and at least one other route", "hold only one account", "More than one account was refused", clearAll}, []string{narrow}},
		"unlisted": {[]string{"00000000000000000000000000000001", "0 loops waiting", clear}, []string{"data-account-held"}},
		"unread":   {[]string{"data-account-holds-unread", "Every loop holds"}, []string{clear, clearAll, narrow}},
	} {
		core := fixturecore.New(nil)
		core.SetAccountHolds(value)
		raw, err := core.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate("snapshot", raw); err != nil {
			t.Errorf("%q: %v", value, err)
		}
		body := get(t, studio.New(core), "/accounts").Body.String()
		for _, want := range tc.want {
			if !strings.Contains(body, want) {
				t.Errorf("%q: /accounts lacks %q", value, want)
			}
		}
		for _, absent := range tc.absent {
			if strings.Contains(body, absent) {
				t.Errorf("%q: /accounts has %q", value, absent)
			}
		}
	}
}

func TestNarrowThenClearAHold(t *testing.T) {
	ctx := context.Background()
	core := fixturecore.New(nil)
	core.SetAccountHolds("provider")
	h := studio.New(core)
	act := func(action, target string) {
		t.Helper()
		raw, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"`+action+`",`+target+`}`), "form-session-1")
		var r studio.ChangeReply
		if err != nil || json.Unmarshal(raw, &r) != nil || r.Preview == nil {
			t.Fatalf("%s prepare: %s %v", action, raw, err)
		}
		raw, err = core.ConfirmAccount(ctx, "s", json.RawMessage(`{"action":"`+action+`"}`), r.Preview.Form)
		if err != nil || !strings.Contains(string(raw), `"outcome":"done"`) {
			t.Fatalf("%s confirm: %s %v", action, raw, err)
		}
	}
	act("narrow_provider_restriction", `"provider":"claude-code","account":"acct-1"`)
	if body := get(t, h, "/accounts").Body.String(); !strings.Contains(body, "a person held only this account") || strings.Contains(body, "every account held") {
		t.Fatal("the provider's hold did not become the account's")
	}
	act("clear_account_hold", `"account":"acct-1"`)
	if strings.Contains(get(t, h, "/accounts").Body.String(), "data-account-holds") {
		t.Fatal("the hold stayed after it was cleared")
	}
}
