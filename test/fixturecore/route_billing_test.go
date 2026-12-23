package fixturecore

import (
	"context"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/test/contract"
)

func TestRouteBillingKeepsToTheContract(t *testing.T) {
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	c := New(nil)
	for _, value := range []string{"", "metered", "at-least", "at-limit", "unreadable", "local", "older"} {
		if !c.SetRouteBilling(value) {
			t.Fatalf("%q was refused", value)
		}
		raw, err := c.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate("snapshot", raw); err != nil {
			t.Errorf("%q: %v", value, err)
		}
		if strings.Contains(string(raw), `"routeBilling"`) != (value != "older") {
			t.Errorf("%q: routeBilling presence is wrong", value)
		}
		if value == "unreadable" && strings.Contains(string(raw), "estimatedSpentUsd") {
			t.Error("an unreadable record sends an amount")
		}
	}
	if c.SetRouteBilling("prepaid") {
		t.Error("an unknown value was taken")
	}
}

func TestRouteBillingNamesRoutesOnlyWithIdentifiers(t *testing.T) {
	c := New(nil)
	c.SetRouteBilling("at-limit")
	for _, path := range []string{"snapshot", "events"} {
		body := apiRead(t, c, path)
		if strings.Contains(body, "example-gateway") || !strings.Contains(body, `"holdCode":"spend_ceiling"`) {
			t.Errorf("%s without identifiers names a route or loses its hold code", path)
		}
		if !strings.Contains(apiRead(t, c, path+"?identifiers=1"), `"hold":"spend_ceiling: metered route example-gateway`) {
			t.Errorf("%s with identifiers lacks the full hold", path)
		}
	}
}
