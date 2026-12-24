package contract

import (
	"strings"
	"testing"
)

func TestALoopMayCarryItsHistory(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	loop := func(field string) []byte {
		return []byte(`{"key":"k-api","name":"example-api","state":"supervising","phrase":"Supervising","reason":"","needsYou":false,"supervisor":"answering","can":[],"lanes":{"availability":"none","usage":"not_reported","items":[],"omitted":0},"inactive":false,"archived":false` + field + `}`)
	}
	counts := `{"assignments":8,"unfinished":3,"dormant":2,"unresolved":1,"directLanes":6,"absentAssignments":4}`
	for _, ok := range []string{
		``,
		`,"lineage":{"count":2,"from":"k-old"}`,
		`,"lineage":{"count":1}`,
		`,"continuedIn":{"key":"k-new","at":"2026-12-24T08:00:00Z"}`,
		`,"continuedIn":{}`,
		`,"migrationReview":{"availability":"available","text":"3 unfinished","observedAt":"2026-12-24T08:00:00Z","counts":` + counts + `}`,
		`,"migrationReview":{"availability":"not_recorded","text":"None saved."}`,
		`,"permissionHistory":"permission_observed"`,
		`,"permissionHistory":"unavailable"`,
		`,"sessionpipeWake":{"since":"2026-12-24T08:00:00Z","forSeconds":720,"text":"running"}`,
		`,"sessionpipeWake":{"since":"0001-01-01T00:00:00Z","forSeconds":0,"text":"held","held":true,"outcome":"refused","code":"folder","until":"2026-12-24T09:00:00Z"}`,
	} {
		if err := s.Validate("loop", loop(ok)); err != nil {
			t.Errorf("refused %q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		`,"lineage":{"from":"k-old"}`,
		`,"lineage":{"count":0}`,
		`,"lineage":{"count":1,"thread":"thr_example"}`,
		`,"continuedIn":{"key":"k-new","loop":"example-new"}`,
		`,"continuedIn":{"key":"k-new","thread":"thr_example"}`,
		`,"migrationReview":{"counts":` + counts + `}`,
		`,"migrationReview":{"availability":"available","counts":{"unfinished":3}}`,
		`,"permissionHistory":"granted"`,
		`,"permissionHistory":""`,
		`,"sessionpipeWake":{"held":true}`,
	} {
		if err := s.Validate("loop", loop(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestLaneDiskIsAWholeTotal(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	full := `{"usedBytes":12884901888,"reclaimableBytes":2576980378,"used":"12 GiB","reclaimable":"2.4 GiB","loops":1,"measuredAt":"2026-12-24T08:00:00Z"}`
	if err := s.Validate("laneDisk", []byte(full)); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{
		strings.Replace(full, `"loops":1`, `"loops":0`, 1),
		strings.Replace(full, `"used":"12 GiB",`, ``, 1),
		strings.Replace(full, `12884901888`, `-1`, 1),
	} {
		if err := s.Validate("laneDisk", []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestApprovalsAcceptOnlyTheCleanupKindTheCoreServes(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ def, doc string }{
		{"approvalItem", `{"kind":"handoff","subkind":"KIND","loop":"example-api","digest":"d","summary":"s","grants":false,"requiresPresence":false,"actions":["approve","reject"]}`},
		{"need", `{"key":"k-api","loop":"example-api","kind":"handoff_approval","reason":"s","actions":["approve","reject"],"approvalKind":"KIND"}`},
	} {
		for kind, want := range map[string]bool{"lane-cleanup": true, "lane_cleanup": false, "continue": true, "archive": true} {
			if err := s.Validate(tc.def, []byte(strings.Replace(tc.doc, "KIND", kind, 1))); (err == nil) != want {
				t.Errorf("%s with %q: %v, want accepted %v", tc.def, kind, err, want)
			}
		}
	}
}
