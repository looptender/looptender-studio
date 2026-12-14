package contract

import (
	"fmt"
	"strings"
	"testing"
)

func TestAwayRequestsTheContractAccepts(t *testing.T) {
	s := mustLoad(t)
	for _, tc := range []struct{ def, doc string }{
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"]}`},
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":120}`},
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"until":"2026-01-02T18:00:00Z"}`},
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":120,"digestEvery":"2h"}`},
		{"awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"until":"2026-01-02T18:00:00Z","digestEvery":"off"}`},
		{"awayEndRequest", `{"action":"end"}`},
		{"awayState", `{"active":true,"id":"aw-7f3c","level":"quiet","since":"2026-01-02T09:00:00Z","digest":{"every":"2h","sent":2,"lastAt":"2026-01-02T13:00:00Z","held":3}}`},
		{"awayState", `{"active":true,"id":"aw-7f3c","level":"quiet","digest":{"every":"off","sent":0,"held":0}}`},
		{"awayState", `{"active":false,"id":"aw-7f3c","digest":{"every":"8h","sent":12,"held":0}}`},
		{"awayDoc", awayDocWith(`"digests":[{"at":"2026-01-02T11:00:00Z","n":1,"needsYou":1,"decided":0,"failed":0,"held":2,"accepted":true},{"at":"2026-01-02T13:00:00Z","n":2,"needsYou":2,"decided":5,"failed":1,"held":0,"accepted":true}]`)},
		{"awayDoc", awayDocWith(`"digests":[]`)},
		{"awayDoc", awayDocWith(`"digests":[{"at":"2026-01-02T11:00:00Z","n":1,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":true},{"at":"2026-01-02T15:00:00Z","n":3,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":false}]`)},
		{"awayDoc", awayDocWith(`"digests":[` + digestsOf(12) + `]`)},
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
		{"both a length and a time, with a cadence", "awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":60,"until":"2026-01-02T18:00:00Z","digestEvery":"2h"}`, "more than 5"},
		{"a cadence not offered", "awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"digestEvery":"3h"}`, "is not one of"},
		{"a cadence in minutes", "awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api"],"digestEvery":120}`, "is not one of"},
		{"a digest cadence not offered", "awayState", `{"active":true,"digest":{"every":"30m","sent":0,"held":0}}`, "is not one of"},
		{"a thirteenth digest sent", "awayState", `{"active":true,"digest":{"every":"1h","sent":13,"held":0}}`, "above the maximum 12"},
		{"a negative held count", "awayState", `{"active":true,"digest":{"every":"1h","sent":1,"held":-1}}`, "below the minimum 0"},
		{"a digest state without its count", "awayState", `{"active":true,"digest":{"every":"2h","held":0}}`, `missing required "sent"`},
		{"a digest state with text", "awayState", `{"active":true,"digest":{"every":"2h","sent":1,"held":0,"label":"example-api needs you"}}`, `unexpected property "label"`},
		{"thirteen digests", "awayDoc", awayDocWith(`"digests":[` + digestsOf(13) + `]`), "more than 12"},
		{"a digest numbered 13", "awayDoc", awayDocWith(`"digests":[{"at":"2026-01-02T11:00:00Z","n":13,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":true}]`), "above the maximum 12"},
		{"a digest numbered 0", "awayDoc", awayDocWith(`"digests":[{"at":"2026-01-02T11:00:00Z","n":0,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":true}]`), "below the minimum 1"},
		{"a digest without its time", "awayDoc", awayDocWith(`"digests":[{"n":1,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":true}]`), `missing required "at"`},
		{"a digest that does not say whether it was accepted", "awayDoc", awayDocWith(`"digests":[{"at":"2026-01-02T11:00:00Z","n":1,"needsYou":0,"decided":0,"failed":0,"held":0}]`), `missing required "accepted"`},
		{"a digest accepted in words", "awayDoc", awayDocWith(`"digests":[{"at":"2026-01-02T11:00:00Z","n":1,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":"yes"}]`), "want boolean"},
		{"a digest naming a loop", "awayDoc", awayDocWith(`"digests":[{"at":"2026-01-02T11:00:00Z","n":1,"needsYou":1,"decided":0,"failed":0,"held":0,"accepted":true,"loop":"example-loop"}]`), `unexpected property "loop"`},
		{"no scope", "awayStartRequest", `{"action":"start","level":"quiet"}`, `missing required "scope"`},
		{"an empty scope", "awayStartRequest", `{"action":"start","level":"quiet","scope":[]}`, "fewer than 1"},
		{"two scopes", "awayStartRequest", `{"action":"start","level":"quiet","scope":["project:example-api","project:example-site"]}`, "more than 1"},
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

func awayDocWith(extra string) string {
	return `{"schemaVersion":2,"readAt":"2026-01-02T14:00:00Z","state":{"active":true,"id":"aw-7f3c","level":"quiet"},"canStart":true,"levels":[{"level":"quiet","available":true,"maxHours":72}],"projects":["example-api"],` + extra + `}`
}

func digestsOf(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`{"at":"2026-01-02T%02d:00:00Z","n":%d,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":true}`, i+1, min(i+1, 12))
	}
	return strings.Join(items, ",")
}
