package contract

import (
	"strings"
	"testing"
)

const contractNotice = `{"id":"needs_you.k1.1767344400.asked","kind":"needs_you","severity":"urgent","loop":"k1","name":"Example API","text":"Example API is asking you a question.","since":"2026-01-02T09:00:00Z","group":"needs_you.asked","groupText":"{n} loops are asking you a question."}`

func snapshotWithNotices(notices string) []byte {
	return []byte(`{"schemaVersion":2,"readAt":"2026-01-02T09:00:00Z","complete":true,
	"summary":{"loops":0,"working":0,"needsYou":0,"atLimit":0,"lanes":0,"inactive":0,"archived":0},
	"needsYou":[],"loops":[],"accounts":{"state":"available","complete":true,"items":[]},
	"work":{"availability":"available","usage":"not_reported","pullRequests":"not_looked_up","quietAfterSeconds":86400,"items":[]}` + notices + `}`)
}

func TestNoticesFollowTheContract(t *testing.T) {
	s := mustLoad(t)
	list := func(n int) string {
		return `,"notices":[` + strings.TrimSuffix(strings.Repeat(contractNotice+",", n), ",") + `]`
	}
	for name, field := range map[string]string{
		"an older core":     "",
		"no notices":        `,"notices":[]`,
		"64 notices":        list(64),
		"a later kind":      `,"notices":[` + strings.Replace(contractNotice, `"kind":"needs_you"`, `"kind":"another_kind"`, 1) + `]`,
		"no name":           `,"notices":[` + strings.Replace(contractNotice, `"name":"Example API",`, "", 1) + `]`,
		"empty device loop": `,"notices":[` + strings.Replace(strings.Replace(contractNotice, `"loop":"k1"`, `"loop":""`, 1), `"name":"Example API"`, `"name":""`, 1) + `]`,
		"an end text":       `,"notices":[` + strings.Replace(contractNotice, `"group":`, `"endText":"Example API is no longer held.","group":`, 1) + `]`,
	} {
		if err := s.Validate("snapshot", snapshotWithNotices(field)); err != nil {
			t.Errorf("%s refused: %v", name, err)
		}
	}
	for name, field := range map[string]string{
		"65 notices":    list(65),
		"an empty id":   `,"notices":[` + strings.Replace(contractNotice, `"id":"needs_you.k1.1767344400.asked"`, `"id":""`, 1) + `]`,
		"no text":       `,"notices":[` + strings.Replace(contractNotice, `"text":"Example API is asking you a question.",`, "", 1) + `]`,
		"a hold note":   `,"notices":[` + strings.Replace(contractNotice, `"group":`, `"note":"example","group":`, 1) + `]`,
		"not in a list": `,"notices":` + contractNotice,
	} {
		if s.Validate("snapshot", snapshotWithNotices(field)) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
