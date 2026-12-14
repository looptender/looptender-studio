package studio

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/test/contract"
)

func TestMeteredSpendKeepsAnUnreadableAmountApartFromZero(t *testing.T) {
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	loop := func(metered string) string {
		return `{"key":"0123456789abcdef","name":"example-loop","state":"supervising","phrase":"Supervising","reason":"","needsYou":false,"supervisor":"daemon","can":[],"lanes":{"availability":"none","usage":"not_reported","items":[],"omitted":0},"inactive":false,"archived":false,"routeBilling":[{"position":0,"billing":"metered"}],"metered":` + metered + `}`
	}
	for name, c := range map[string]struct {
		metered string
		read    bool
	}{
		"unreadable": {`{"utcDay":"2026-12-14","dailyCeilingUsd":10,"spendUnreadable":true,"routes":[{"position":0,"dailyCeilingUsd":5,"holdCode":"spend_unknown"}]}`, false},
		"at least":   {`{"utcDay":"2026-12-14","dailyCeilingUsd":10,"estimatedSpentUsd":0,"turnsUnknown":1,"turnsRunning":1,"turnsPriceGuessed":2,"routes":[{"position":0,"dailyCeilingUsd":5,"estimatedSpentUsd":0,"turnsUnknown":1,"turnsRunning":1,"holdCode":"spend_unknown"}],"turnsToAnswer":[{"id":"turn-000000000001","at":"2026-12-14T09:00:00Z","spendUnknown":true},{"at":"2026-12-14T10:00:00Z","running":true}]}`, true},
	} {
		if err := schema.Validate("loop", []byte(loop(c.metered))); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		var l Loop
		if err := json.Unmarshal([]byte(loop(c.metered)), &l); err != nil {
			t.Fatal(err)
		}
		if (l.Metered.EstimatedSpentUSD != nil) != c.read || (l.Metered.Routes[0].EstimatedSpentUSD != nil) != c.read {
			t.Errorf("%s: %+v", name, l.Metered)
		}
		if (l.Metered.TurnsPriceGuessed == 2) != c.read {
			t.Errorf("%s: turns priced by guess: %+v", name, l.Metered)
		}
		again, err := json.Marshal(l.Metered)
		if err != nil || strings.Contains(string(again), "estimatedSpentUsd") != c.read {
			t.Errorf("%s: %v %s", name, err, again)
		}
	}
	if schema.Validate("loop", []byte(loop(`{"utcDay":"2026-12-14","dailyCeilingUsd":10,"estimatedSpentUsd":null,"routes":[]}`))) == nil {
		t.Error("a null amount passed")
	}
}
