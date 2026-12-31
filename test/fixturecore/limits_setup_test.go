package fixturecore

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestLimitsSetupPreparesConfirmsAndChecks(t *testing.T) {
	c := New(func() time.Time { return time.Date(2026, 3, 27, 10, 0, 0, 0, time.UTC) })
	token := form(t, c)
	ask := json.RawMessage(`{"loops":["k-billing","k-api"],"steps":[{"provider":"claude-code","model":"claude-opus-5-6","effort":"medium"},{"provider":"codex","model":"gpt-6.3-astra","effort":"medium"}]}`)
	confirmation := func(raw json.RawMessage, err error) json.RawMessage {
		t.Helper()
		var got struct{ Confirmation string }
		if err != nil || json.Unmarshal(raw, &got) != nil || got.Confirmation == "" {
			t.Fatalf("no confirmation: %s %v", raw, err)
		}
		return json.RawMessage(`{"confirmation":"` + got.Confirmation + `"}`)
	}
	id := confirmation(c.prepareLimits(ask, token))
	if raw, _ := c.limitsPlanDoc(true); strings.Contains(string(raw), "gpt-6.3-astra") {
		t.Fatal("prepare changed a list")
	}
	raw, err := c.confirmLimits(id, token)
	if err != nil || strings.Count(string(raw), `"outcome":"saved"`) != 2 {
		t.Fatalf("%s %v", raw, err)
	}
	if _, err := c.confirmLimits(id, token); err == nil {
		t.Fatal("a review was confirmed twice")
	}
	if raw, _ := c.limitsPlanDoc(true); !strings.Contains(string(raw), "gpt-6.3-astra") {
		t.Fatal("confirm changed nothing")
	}
	raw, err = c.confirmLimitsCheck(confirmation(c.prepareLimitsCheck(json.RawMessage(`{"loops":["k-billing","k-api"]}`), token)), token)
	if err != nil || strings.Count(string(raw), `"outcome":"passed"`) != 2 {
		t.Fatalf("%s %v", raw, err)
	}
	if _, err := c.prepareLimits(ask, "wrong"); err == nil {
		t.Fatal("a wrong form value was accepted")
	}
	c.SetLimitsSetup("changed")
	if raw, err := c.prepareLimits(ask, token); err != nil || !strings.Contains(string(raw), `"can":false`) || strings.Contains(string(raw), "confirmation") {
		t.Fatalf("a list that is already set can be saved again: %s %v", raw, err)
	}
	if _, err := c.prepareLimits(json.RawMessage(`{"loops":["k-api"],"steps":[{"provider":"codex","model":"gpt-6.3-astra","modelName":"GPT-6.3-Astra"}]}`), token); err == nil {
		t.Fatal("a field the core does not know was accepted")
	}
	other := json.RawMessage(strings.Replace(string(ask), "medium", "high", 1))
	_, err = c.confirmLimits(confirmation(c.prepareLimits(other, token)), token)
	if err == nil || !strings.Contains(err.Error(), `"code":"changed"`) {
		t.Fatalf("a changed list answered %v", err)
	}
}
