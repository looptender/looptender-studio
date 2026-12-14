package studio_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestAwayControlFollowsTheSnapshot(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	body := get(t, h, "/").Body.String()
	if !strings.Contains(body, `data-away-open="start"`) || strings.Contains(body, "away-indicator") || strings.Contains(body, "data-away-line") {
		t.Fatal("not away: the page must offer Away… and no indicator")
	}
	if !strings.Contains(body, `id="away-start"`) || !strings.Contains(body, `id="away-summary"`) {
		t.Fatal("the away dialogs are missing")
	}
	if err := core.SetAway("away"); err != nil {
		t.Fatal(err)
	}
	body = get(t, h, "/").Body.String()
	for _, want := range []string{`class="btn away-indicator" data-away-open="summary"`, "Away · Quiet", "data-away-line", "Example api", "data-away-back"} {
		if !strings.Contains(body, want) {
			t.Fatalf("away: missing %q", want)
		}
	}
	if strings.Contains(body, `data-away-open="start"`) {
		t.Fatal("away: Away… still offered")
	}
	if board := get(t, h, "/board?view=work").Body.String(); strings.Contains(board, "data-away-line") {
		t.Fatal("the away line belongs on Overview only")
	}
}

func TestAwayControlOnAnOlderCore(t *testing.T) {
	old := snapshotOnly{brokenBackend{snapshot: json.RawMessage(`{"schemaVersion":2,"readAt":"2026-12-07T09:00:00Z","complete":true,"summary":{},"needsYou":[],"loops":[],"accounts":{"state":"available","complete":true,"items":[]}}`)}}
	body := get(t, studio.New(old), "/").Body.String()
	if !strings.Contains(body, `data-away-open="start"`) || strings.Contains(body, "away-indicator") {
		t.Fatal("a core with no away part must still render")
	}
}
