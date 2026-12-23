package contract

import "testing"

func TestTheRoutesDocumentMayCarryTheEffortsANewRouteTakes(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	routes := func(field string) []byte {
		return []byte(`{"schemaVersion":2,"readAt":"2030-01-01T12:00:00Z","identifiers":true,"timingSwitch":{"state":"on","off":false,"can":[],"history":[]},"standard":{"state":"ok","defaultRouteOrder":false,"routes":[],"followers":[],"can":["add"]},"loops":[],"omitted":0` + field + `}`)
	}
	for _, ok := range []string{
		``,
		`,"addEfforts":[]`,
		`,"addEfforts":[{"provider":"codex","efforts":["low","medium"]},{"provider":"claude-code","efforts":[]}]`,
		`,"addEfforts":[{"provider":"codex","efforts":["low"],"models":[{"id":"example-model","name":"Example Model","default":true,"efforts":["low"]},{"id":"example-small","default":false,"efforts":[]}]}]`,
	} {
		if err := s.Validate("routes", routes(ok)); err != nil {
			t.Errorf("refused %q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`,"addEfforts":{}`,
		`,"addEfforts":[{"provider":"codex"}]`,
		`,"addEfforts":[{"provider":"codex","efforts":null}]`,
		`,"addEfforts":[{"provider":"antigravity","efforts":["low"]}]`,
		`,"addEfforts":[{"provider":"codex","efforts":["low"],"account":"acct-1"}]`,
		`,"addEfforts":[{"provider":"codex","efforts":["low"],"models":[{"id":"example-model"}]}]`,
	} {
		if err := s.Validate("routes", routes(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
