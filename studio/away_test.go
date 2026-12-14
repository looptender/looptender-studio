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
	body := outsideTemplates(get(t, h, "/").Body.String())
	if !strings.Contains(body, `data-away-open="start"`) || strings.Contains(body, "away-indicator") || strings.Contains(body, "data-away-line") {
		t.Fatal("not away: the page must offer Away… and no indicator")
	}
	if !strings.Contains(body, `id="away-start"`) || !strings.Contains(body, `id="away-summary"`) {
		t.Fatal("the away dialogs are missing")
	}
	if err := core.SetAway("away"); err != nil {
		t.Fatal(err)
	}
	body = outsideTemplates(get(t, h, "/").Body.String())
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
	body := outsideTemplates(get(t, studio.New(old), "/").Body.String())
	for _, gone := range []string{"data-away-open", "data-away-back", "away-indicator", "data-away-line"} {
		if strings.Contains(body, gone) {
			t.Fatalf("a core with no away part shows %s", gone)
		}
	}
	if !strings.Contains(body, "data-away-slot") {
		t.Fatal("the page did not render")
	}
}

func outsideTemplates(page string) string {
	var b strings.Builder
	for {
		start := strings.Index(page, "<template")
		if start < 0 {
			b.WriteString(page)
			return b.String()
		}
		b.WriteString(page[:start])
		end := strings.Index(page[start:], "</template>")
		if end < 0 {
			return b.String()
		}
		page = page[start+end+len("</template>"):]
	}
}

func TestAwayPauseAllOnlyWhenALoopCanPause(t *testing.T) {
	core := fixturecore.New(nil)
	if err := core.SetAway("away"); err != nil {
		t.Fatal(err)
	}
	if body := outsideTemplates(get(t, studio.New(core), "/").Body.String()); !strings.Contains(body, "data-away-pause-all") {
		t.Fatal("Pause all… missing while loops can be paused")
	}
	none := snapshotOnly{brokenBackend{snapshot: json.RawMessage(`{"schemaVersion":2,"readAt":"2026-12-07T09:00:00Z","complete":true,"summary":{},"needsYou":[],"loops":[],"accounts":{"state":"available","complete":true,"items":[]},"away":{"active":true,"id":"aw-1234","level":"quiet","scope":["project:example-api"],"since":"2026-12-07T08:00:00Z","notice":"no_channel"}}`)}}
	body := outsideTemplates(get(t, studio.New(none), "/").Body.String())
	if strings.Contains(body, "data-away-pause-all") {
		t.Fatal("Pause all… offered with no loop that can be paused")
	}
	if !strings.Contains(body, "No channel took the start notice") {
		t.Fatal("a start no channel took is not shown")
	}
}
