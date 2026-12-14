package contract

import (
	"strings"
	"testing"
)

func TestAwayRequestsTheContractAccepts(t *testing.T) {
	s := mustLoad(t)
	for _, tc := range []struct{ def, doc string }{
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"]}`},
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":120}`},
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"until":"2026-01-02T18:00:00Z"}`},
		{"awayEndRequest", `{"action":"end"}`},
	} {
		if err := s.Validate(tc.def, []byte(tc.doc)); err != nil {
			t.Errorf("%s %s: %v", tc.def, tc.doc, err)
		}
	}
}

func TestAwayRequestsTheContractRefuses(t *testing.T) {
	s := mustLoad(t)
	for _, tc := range []struct{ name, def, doc, want string }{
		{"a level beyond quiet", "awayStartRequest", `{"action":"start","level":"routine","scope":["project:example-api"]}`, "is not one of"},
		{"a loop scope", "awayStartRequest", `{"action":"start","level":"quiet","scope":["loop:example-loop"]}`, "does not match"},
		{"both a length and a time", "awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":60,"until":"2026-01-02T18:00:00Z"}`, "more than 4"},
		{"no scope", "awayStartRequest", `{"action":"start","level":"quiet"}`, `missing required "scope"`},
		{"an empty scope", "awayStartRequest", `{"action":"start","level":"quiet","scope":[]}`, "fewer than 1"},
		{"too many scopes", "awayStartRequest", `{"action":"start","level":"quiet","scope":["project:a","project:b","project:c","project:d","project:e","project:f","project:g","project:h","project:i"]}`, "more than 8"},
		{"an end action on start", "awayStartRequest", `{"action":"end","level":"quiet","scope":["project:example-api"]}`, "want start"},
		{"an end with a level", "awayEndRequest", `{"action":"end","level":"quiet"}`, `unexpected property "level"`},
		{"an end with a scope", "awayEndRequest", `{"action":"end","scope":["project:example-api"]}`, `unexpected property "scope"`},
		{"a start sent as an end", "awayEndRequest", `{"action":"start"}`, "want end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := s.Validate(tc.def, []byte(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}
