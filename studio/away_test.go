package studio_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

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

func TestAwayNextDigestComesFromTheStateAlone(t *testing.T) {
	now := time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC)
	since := now.Add(-3 * time.Hour)
	for _, tc := range []struct {
		name string
		a    studio.AwayState
		want time.Time
	}{
		{"none sent yet", studio.AwayState{Since: now.Add(-time.Hour), Digest: &studio.AwayDigestState{Every: "2h"}}, now.Add(time.Hour)},
		{"after the last one", studio.AwayState{Since: since, Digest: &studio.AwayDigestState{Every: "2h", Sent: 1, LastAt: since.Add(2 * time.Hour)}}, now.Add(time.Hour)},
		{"no cadence", studio.AwayState{Since: since}, time.Time{}},
		{"off", studio.AwayState{Since: since, Digest: &studio.AwayDigestState{Every: "off"}}, time.Time{}},
		{"an unknown cadence", studio.AwayState{Since: since, Digest: &studio.AwayDigestState{Every: "3h"}}, time.Time{}},
		{"twelve sent", studio.AwayState{Since: since, Digest: &studio.AwayDigestState{Every: "1h", Sent: 12, LastAt: now.Add(-10 * time.Minute)}}, time.Time{}},
		{"after the end", studio.AwayState{Since: since, Until: now.Add(30 * time.Minute), Digest: &studio.AwayDigestState{Every: "4h"}}, time.Time{}},
		{"at the end", studio.AwayState{Since: now.Add(-time.Hour), Until: now.Add(time.Hour), Digest: &studio.AwayDigestState{Every: "2h"}}, time.Time{}},
		{"after the ceiling", studio.AwayState{Since: since, Ceiling: now.Add(30 * time.Minute), Digest: &studio.AwayDigestState{Every: "4h"}}, time.Time{}},
		{"overdue", studio.AwayState{Since: since, Digest: &studio.AwayDigestState{Every: "1h"}}, time.Time{}},
	} {
		if got := studio.AwayNextDigestForTest(&tc.a, now); !got.Equal(tc.want) {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAwayIndicatorNamesTheNextDigest(t *testing.T) {
	core := fixturecore.New(nil)
	if err := core.SetAway("away"); err != nil {
		t.Fatal(err)
	}
	body := outsideTemplates(get(t, studio.New(core), "/").Body.String())
	if n := strings.Count(body, "next digest ~"); n < 2 {
		t.Fatalf("next digest shown %d times, want the indicator and the Overview line", n)
	}
	if err := core.SetAway("back"); err != nil {
		t.Fatal(err)
	}
	if body := outsideTemplates(get(t, studio.New(core), "/").Body.String()); strings.Contains(body, "next digest") {
		t.Fatal("a next digest shown when not away")
	}
}

func TestAwayNamesTheExtrasWhereverItSaysExtended(t *testing.T) {
	core := fixturecore.New(nil)
	if err := core.SetAway("away-extended"); err != nil {
		t.Fatal(err)
	}
	body := outsideTemplates(get(t, studio.New(core), "/").Body.String())
	said := strings.Count(body, "· Extended")
	if named := strings.Count(body, "answer coordinators, deploy on merge, publish seen drafts"); said < 3 || named != said {
		t.Fatalf("Extended is shown %d times and its extras %d times", said, named)
	}
	for level, want := range map[string]int{"extended": said, "routine": 0} {
		view := studio.New(awayWithoutExtras{core, level})
		if n := strings.Count(outsideTemplates(get(t, view, "/").Body.String()), "extras not reported"); n != want {
			t.Fatalf("%s without extras: %d notes, want %d", level, n, want)
		}
	}
}

type awayWithoutExtras struct {
	*fixturecore.Core
	level string
}

func (b awayWithoutExtras) Snapshot(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	state := doc["away"].(map[string]any)
	delete(state, "extras")
	state["level"] = b.level
	return json.Marshal(doc)
}
