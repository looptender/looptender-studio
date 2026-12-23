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
		{"awayStartRequest", `{"action":"start","level":"routine","scope":["project:example-api"],"digestEvery":"2h"}`},
		{"awayEndRequest", `{"action":"end"}`},
		{"awaySummary", awaySummaryWith("", "", "")},
		{"awaySummary", awaySummaryWith("", "", `,"device":"example-laptop"`)},
		{"awaySummary", awaySummaryWith(`,"questions":1,"delegated":1,"afterReturn":1`, `,"away":"aw-7f3c","afterReturn":true`, `,"questions":[`+awayQuestionWith(`,"text":"Which one?"`)+`,`+awayQuestionWith(`,"withheld":"identifiers_off"`)+`]`)},
		{"awaySummary", awaySummaryWith("", "", `,"questions":[`+strings.TrimSuffix(strings.Repeat(awayQuestionWith("")+",", 50), ",")+`]`)},
		{"awaySummary", awaySummaryWith("", "", `,"levelChanges":[{"at":"2026-01-02T12:00:00Z","from":"routine","to":"quiet","by":"agent"}]`)},
		{"awaySummary", awaySummaryWith("", "", `,"levelChanges":[{"at":"2026-01-02T12:00:00Z","from":"extended","to":"extended","by":"person","fromExtras":["deploy-on-merge","publish-seen-drafts"],"toExtras":["deploy-on-merge"]}]`)},
		{"awayState", `{"active":true,"id":"aw-7f3c","level":"quiet","since":"2026-01-02T09:00:00Z","digest":{"every":"2h","sent":2,"lastAt":"2026-01-02T13:00:00Z","held":3}}`},
		{"awayState", `{"active":true,"id":"aw-7f3c","level":"quiet","digest":{"every":"off","sent":0,"held":0}}`},
		{"awayState", `{"active":true,"id":"aw-7f3c","level":"extended","extras":["answer-coordinators","deploy-on-merge","publish-seen-drafts"]}`},
		{"awaySummary", awaySummaryWith("", "", `,"extras":["deploy-on-merge"]`)},
		{"awaySummary", awaySummaryWith("", "", `,"forwardsFailed":2,"forwardFailedAt":"2026-01-02T12:00:00Z","forwardsFolded":3`)},
		{"awaySummary", awaySummaryWith("", "", `,"forwardsFolded":1`)},
		{"awaySummary", awaySummaryWith("", "", `,"permissionNotices":[{"loop":"example-api","state":"notice_failed","tries":2,"prompts":1,"lastAt":"2026-01-02T12:00:00Z","retryAt":"2026-01-02T12:10:00Z"},{"loop":"example-api","state":"not_sent_yet","prompts":2,"lastAt":"2026-01-02T12:00:00Z"},{"state":"records_unread"}],"permissionNoticesOmitted":4`)},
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
		{"an extra the contract does not name", "awayState", `{"active":true,"level":"extended","extras":["everything"]}`, "is not one of"},
		{"an empty device name", "awaySummary", awaySummaryWith("", "", `,"device":""`), "device"},
		{"a device name past its limit", "awaySummary", awaySummaryWith("", "", `,"device":"`+strings.Repeat("a", 121)+`"`), "device"},
		{"an empty list of extras", "awaySummary", awaySummaryWith("", "", `,"extras":[]`), "fewer than 1"},
		{"a level change by someone else", "awaySummary", awaySummaryWith("", "", `,"levelChanges":[{"at":"2026-01-02T12:00:00Z","from":"routine","to":"quiet","by":"example"}]`), "is not one of"},
		{"a level change without its time", "awaySummary", awaySummaryWith("", "", `,"levelChanges":[{"from":"routine","to":"quiet","by":"agent"}]`), `missing required "at"`},
		{"a level change with text", "awaySummary", awaySummaryWith("", "", `,"levelChanges":[{"at":"2026-01-02T12:00:00Z","from":"routine","to":"quiet","by":"agent","note":"x"}]`), `unexpected property "note"`},
		{"no failed Telegram notices sent as a count", "awaySummary", awaySummaryWith("", "", `,"forwardsFailed":0`), "below the minimum 1"},
		{"a negative folded count", "awaySummary", awaySummaryWith("", "", `,"forwardsFolded":-1`), "below the minimum 1"},
		{"a failed count as text", "awaySummary", awaySummaryWith("", "", `,"forwardsFailed":"2"`), "integer"},
		{"a failure time that is not a time", "awaySummary", awaySummaryWith("", "", `,"forwardsFailed":1,"forwardFailedAt":"noon"`), "date-time"},
		{"an empty list of permission notices", "awaySummary", awaySummaryWith("", "", `,"permissionNotices":[]`), "permissionNotices"},
		{"more than 50 permission notices", "awaySummary", awaySummaryWith("", "", `,"permissionNotices":[`+strings.TrimSuffix(strings.Repeat(`{"state":"records_unread"},`, 51), ",")+`]`), "permissionNotices"},
		{"an unknown permission notice state", "awaySummary", awaySummaryWith("", "", `,"permissionNotices":[{"state":"delivered"}]`), "state"},
		{"a permission notice with prompt text", "awaySummary", awaySummaryWith("", "", `,"permissionNotices":[{"state":"records_unread","text":"Example"}]`), `unexpected property "text"`},
		{"no omitted permission notices sent as a count", "awaySummary", awaySummaryWith("", "", `,"permissionNoticesOmitted":0`), "below the minimum 1"},
		{"where folded notices went", "awaySummary", awaySummaryWith("", "", `,"forwardsFolded":1,"foldedToDigest":true`), `unexpected property "foldedToDigest"`},
		{"seventeen level changes", "awaySummary", awaySummaryWith("", "", `,"levelChanges":[`+strings.TrimSuffix(strings.Repeat(`{"at":"2026-01-02T12:00:00Z","from":"routine","to":"quiet","by":"agent"},`, 17), ",")+`]`), "more than 16"},
		{"a level beyond routine", "awayStartRequest", `{"action":"start","level":"extended","scope":["project:example-api"]}`, "is not one of"},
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
		{"fifty-one questions", "awaySummary", awaySummaryWith("", "", `,"questions":[`+strings.TrimSuffix(strings.Repeat(awayQuestionWith("")+",", 51), ",")+`]`), "more than 50"},
		{"a question withheld for an unlisted reason", "awaySummary", awaySummaryWith("", "", `,"questions":[`+awayQuestionWith(`,"withheld":"because"`)+`]`), "is not one of"},
		{"a question with both text and a reason it is withheld", "awaySummary", awaySummaryWith("", "", `,"questions":[`+awayQuestionWith(`,"text":"Which one?","withheld":"person_only"`)+`]`), "more than 5"},
		{"a question with a hold note", "awaySummary", awaySummaryWith("", "", `,"questions":[`+awayQuestionWith(`,"note":"private"`)+`]`), `unexpected property "note"`},
		{"a question over 8 KiB", "awaySummary", awaySummaryWith("", "", `,"questions":[{"question":"q-1b2c3d4e5f60","loop":"example-api","at":"2026-01-02T11:00:00Z","bytes":8193}]`), "above the maximum 8192"},
		{"a question id of another shape", "awaySummary", awaySummaryWith("", "", `,"questions":[{"question":"example","loop":"example-api","at":"2026-01-02T11:00:00Z","bytes":12}]`), "does not match"},
		{"a decision under something that is not an absence", "awaySummary", awaySummaryWith("", `,"away":"example"`, ""), "does not match"},
		{"a negative question count", "awaySummary", awaySummaryWith(`,"questions":-1`, "", ""), "below the minimum 0"},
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

func awayQuestionWith(extra string) string {
	return `{"question":"q-1b2c3d4e5f60","loop":"example-api","at":"2026-01-02T11:00:00Z","bytes":12` + extra + `}`
}

func awaySummaryWith(counts, decision, extra string) string {
	return `{"id":"aw-7f3c","level":"routine","scope":[],"since":"2026-01-02T09:00:00Z","ongoing":true,"builtAt":"2026-01-02T14:00:00Z","allClear":false,"loops":1,"counts":{"needsYou":1,"decided":1,"failed":0,"sends":0,"sendsCap":0,"checks":0,"lanes":0` + counts + `},"needsYou":[],"approvals":0,"controls":[],"failures":[],"lanes":[],"decisions":[{"loop":"example-api","file":"withheld","at":"2026-01-02T10:00:00Z","by":"loop"` + decision + `}],"sends":[],"unread":[]` + extra + `}`
}

func digestsOf(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`{"at":"2026-01-02T%02d:00:00Z","n":%d,"needsYou":0,"decided":0,"failed":0,"held":0,"accepted":true}`, i+1, min(i+1, 12))
	}
	return strings.Join(items, ",")
}
