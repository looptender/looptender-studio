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
		"at least":   {`{"utcDay":"2026-12-14","dailyCeilingUsd":10,"estimatedSpentUsd":0,"turnsUnknown":1,"turnsRunning":1,"turnsPriceGuessed":2,"turnsPriceNotReported":3,"turnsVersionNotChecked":4,"turnsTotalNotConfirmed":5,"routes":[{"position":0,"dailyCeilingUsd":5,"estimatedSpentUsd":0,"turnsUnknown":1,"turnsRunning":1,"holdCode":"spend_unknown"}],"turnsToAnswer":[{"id":"turn-000000000001","at":"2026-12-14T09:00:00Z","spendUnknown":true},{"at":"2026-12-14T10:00:00Z","running":true},{"id":"turn-000000000002","at":"2028-01-18T12:00:00Z","datedAheadOfClock":true,"estimatedCostUsd":0.42,"priceBasis":"guessed","costCounted":"full_version_not_checked"}]}`, true},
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
		if got, want := [4]int{l.Metered.TurnsPriceGuessed, l.Metered.TurnsPriceNotReported, l.Metered.TurnsVersionNotChecked, l.Metered.TurnsTotalNotConfirmed}, [4]int{2, 3, 4, 5}; (got == want) != c.read {
			t.Errorf("%s: marked turns: %+v", name, l.Metered)
		}
		if c.read {
			if turn := l.Metered.TurnsToAnswer[2]; turn.PriceBasis != "guessed" || turn.CostCounted != "full_version_not_checked" {
				t.Errorf("%s: the turn's marks: %+v", name, turn)
			}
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
