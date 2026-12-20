package studio_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

type snapshotOnly struct {
	brokenBackend
}

func TestWorkListsCoordinatorsAndTheirLanes(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/work").Body.String()
	for _, want := range []string{
		`aria-current="page"`, ">Work<", "6 coordinators · 12 lanes (3 earlier) · 5 needs you", ">Retired <b>1</b>",
		`Example API<span class="visually-hidden"> ·</span> <span class="name-part">Coordinator</span>`, "docs-page", "usage-reading", ">review<", "Error · auth", "No handoff",
		`class="chip info">complete`, `class="chip attn">waiting`, `class="chip">missing`, "wakes 59/200",
		"A dash means no reading.", "Dimmed: nothing for 24h, or never active and not live.", `data-work-new-open`, "New lane…", `id="work-new-dialog"`, `data-work-coord-open`, "New coordinator…", `id="work-coord-dialog"`, "It does not start a coordinator.", `id="work-coord-form"`, `id="work-coord-project-pick"`, `id="work-coord-clone-hint"`, "Not on this device? Clone it with <code>gh repo clone OWNER/NAME</code>, then choose it with Another folder…", `id="work-coord-review"`, `id="work-coord-first-text"`, "Start on this device", `id="work-coord-elsewhere"`, "answer its questions and type", "More options",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("work list lacks %q", want)
		}
	}
	for _, absent := range []string{"example-archive", "Resume…", "data-action", "loop-detail", "supervises the thread from then on", "four questions"} {
		if strings.Contains(body, absent) {
			t.Errorf("work list shows %q", absent)
		}
	}
}

func TestWorkFiltersKeepTheirCoordinators(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/work?filter=settled").Body.String()
	if !strings.Contains(body, "usage-reading") || !strings.Contains(body, "landing-copy") || strings.Contains(body, "flaky-test") || strings.Contains(body, "example-docs") {
		t.Errorf("settled filter: %s", body)
	}
	body = get(t, studio.New(fixturecore.New(nil)), "/work?filter=needs").Body.String()
	if !strings.Contains(body, "flaky-test") || !strings.Contains(body, "Example held") || strings.Contains(body, "usage-reading") || strings.Contains(body, "migrate the settings page") {
		t.Errorf("needs filter")
	}
}

func TestWorkLaneDetailShowsTheReportOnlyOnRequest(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/work?loop=k-api&lane=usage-reading").Body.String()
	for _, want := range []string{
		"Example API · Coordinator › lane", "prompt.md", "copied at start · sha256 ",
		"Turn 1 ended · handoff", "Open report.md", "Not looked up yet.",
		`data-work-header`, `data-wt-tab="transcript"`, `data-wt-tab="diff"`,
		`data-work-diff`, `data-wd-diff`, `data-wd-pr`, `data-wd-files`,
		`data-work-transcript`, `data-loop="k-api"`, `data-lane="usage-reading"`,
		`data-wt-form`, `data-wt-interrupt`,
		"Supervision only · open in Claude Code (native IDE / CLI) for code editing or terminal.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("lane detail lacks %q", want)
		}
	}
	if strings.Contains(body, "Opened example-app pull request 42") || strings.Contains(body, "Write the fictional") {
		t.Error("report or brief text shown without a request")
	}
	body = get(t, h, "/work?loop=k-api&lane=usage-reading&report=1").Body.String()
	if !strings.Contains(body, "Opened example-app pull request 42") || !strings.Contains(body, "read-only") || strings.Contains(body, "fictional docs page") {
		t.Error("report.md not shown on request")
	}
	if body := get(t, h, "/work?loop=k-api&lane=docs-page").Body.String(); !strings.Contains(body, "No report.md yet.") || strings.Contains(body, "Open report.md") {
		t.Error("a lane without report.md offers one")
	}
	if body := get(t, h, "/work?loop=k-api&lane=bb-3").Body.String(); !strings.Contains(body, "stay in BB") || strings.Contains(body, "prompt.md") || strings.Contains(body, "data-work-transcript") {
		t.Error("BB lane detail")
	}
	body = get(t, h, "/work?loop=k-site").Body.String()
	for _, want := range []string{`data-action="resume" data-key="k-site"`, `data-action="stop" data-key="k-site"`, `data-action="ignore" data-key="k-site"`} {
		if !strings.Contains(body, want) {
			t.Errorf("coordinator detail lacks %s", want)
		}
	}
	if strings.Contains(body, `data-action="pause" data-key="k-site"`) || strings.Contains(body, "in Overview") || strings.Contains(body, "Nothing here changes a loop") {
		t.Error("coordinator detail offers an action the loop cannot take or keeps the read-only note")
	}
	if body := get(t, h, "/work?loop=k-api&lane=bb-3").Body.String(); !strings.Contains(body, "Read-only lane.") || !strings.Contains(body, `href="work?loop=k-api"`) || strings.Contains(body, "data-action") {
		t.Error("a read-only lane must say so and link to its coordinator's controls")
	}
	if body := get(t, h, "/work?loop=k-api&lane=../x&report=1").Body.String(); strings.Contains(body, "› lane") {
		t.Error("a malformed lane id opened a detail")
	}
}

func TestWorkBadgeCountsWhatNeedsYou(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/").Body.String()
	if !strings.Contains(body, `data-work="5"`) || !strings.Contains(body, `data-badge="work"`) {
		t.Error("work badge")
	}
}

func TestWorkOnAnOlderCoreSaysSo(t *testing.T) {
	old := snapshotOnly{brokenBackend{snapshot: json.RawMessage(`{"schemaVersion":1,"readAt":"2026-12-07T09:00:00Z","complete":true,"summary":{},"needsYou":[],"loops":[],"accounts":{"state":"available","complete":true,"items":[]}}`)}}
	body := get(t, studio.New(old), "/work").Body.String()
	if !strings.Contains(body, "This Looptender does not list work yet.") || strings.Contains(body, `role="alert"`) || strings.Contains(body, `data-work-new-open`) {
		t.Error("schema 1 snapshot on Work")
	}
	if _, ok := any(old).(studio.WorkBackend); ok {
		t.Fatal("test backend must not serve work")
	}
}

func TestWorkLaneCheckpointStatusAndReserveBanner(t *testing.T) {
	h := studio.New(fixturecore.New(nil))

	readyBody := get(t, h, "/work?loop=k-api&lane=usage-reading").Body.String()
	for _, want := range []string{
		`data-wc-reserve-banner`,
		`Account usage has reached its 15% personal reserve.`,
		`data-wc-reserve-dismiss`,
		`data-wc-strip`,
		`data-at-boundary="true"`,
		`Turn boundary ready`,
		`At a clean turn boundary.`,
		`id="work-checkpoint-dialog"`,
		`Checkpoint &amp; handoff…`,
	} {
		if !strings.Contains(readyBody, want) {
			t.Errorf("turn-boundary lane detail lacks %q", want)
		}
	}
	if strings.Contains(readyBody, `data-wc-reserve-banner data-loop="k-api" data-lane="usage-reading" role="status" aria-label="Personal usage reserve notice" hidden`) {
		t.Error("reserve banner must be visible when suggestCheckpoint is true")
	}

	inFlightBody := get(t, h, "/work?loop=k-api&lane=docs-page").Body.String()
	for _, want := range []string{
		`data-at-boundary="false"`,
		`Request waiting`,
		`A permission or question request is waiting. Resolve it before checkpointing.`,
		`data-wc-open disabled`,
	} {
		if !strings.Contains(inFlightBody, want) {
			t.Errorf("mid-turn lane detail lacks %q", want)
		}
	}
	if strings.Contains(strings.ToLower(inFlightBody), "interrupt it first") {
		t.Error("turn-boundary explanation must never suggest interrupting a live turn")
	}
}

func TestWorkGroupsByRecencyAndDimsQuietRows(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/work").Body.String()
	live, paused := strings.Index(body, ">Live <b>5</b>"), strings.Index(body, ">Paused or idle <b>1</b>")
	if live < 0 || paused < live {
		t.Fatalf("groups out of order: live=%d paused=%d", live, paused)
	}
	if strings.Contains(body, ">Handed off <b>") || strings.Contains(body, `data-key="k-old"`) {
		t.Error("the default list shows a retired coordinator with nothing running")
	}
	order := []string{"example-api", "example-held", "example-docs", "example-batch", "example-site", "example-paused"}
	last := -1
	for _, name := range order {
		i := strings.Index(body, ">"+name+"<")
		if i < last {
			t.Errorf("%s is out of recency order", name)
		}
		last = i
	}
	if !strings.Contains(body, `class="loop coord quiet" data-key="k-paused"`) || strings.Contains(body, `class="loop coord quiet" data-key="k-api"`) {
		t.Error("quiet coordinators are not dimmed, or a recent one is")
	}
	if !strings.Contains(body, `class="loop coord" data-key="k-site"`) {
		t.Error("a loop that has waited for a person for 41h is dimmed")
	}
	if !strings.Contains(body, `class="lane" data-lane="api-review"`) {
		t.Error("a lane that needs a person is dimmed")
	}
	if !strings.Contains(body, ">All <b>15</b>") {
		t.Error("the All count does not match the rows the All list shows")
	}
	for _, hidden := range []string{"migrate the settings page", "flaky test triage", "Had failed"} {
		if strings.Contains(body, hidden) {
			t.Errorf("default list shows earlier lane %q", hidden)
		}
	}
	if !strings.Contains(body, ">seen 1m</td>") || strings.Contains(body, ">1m</td>") {
		t.Error("a BB lane's time does not say it is when the lane was seen")
	}
	if !strings.Contains(body, "12 lanes (3 earlier)") {
		t.Error("earlier lanes are not counted")
	}
	if !strings.Contains(body, ">Earlier lanes <b>3</b>") {
		t.Error("earlier lanes filter missing")
	}
	if !strings.Contains(body, `title="Its conversation reported an error at the loop&#39;s last check."`) || !strings.Contains(body, "<span>Failed</span>") {
		t.Error("failed lane lacks its short label and detail")
	}
}

func TestWorkEarlierLanesFilterShowsOnlyLanesListedBeforeAHold(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/work?filter=earlier").Body.String()
	for _, want := range []string{"migrate the settings page", "flaky test triage", ">Nightly report<", "Antigravity", `class="lane quiet" data-lane="bb-1"`, "30h"} {
		if !strings.Contains(body, want) {
			t.Errorf("earlier filter lacks %q", want)
		}
	}
	for _, absent := range []string{"usage-reading", "example-api", "example-docs"} {
		if strings.Contains(body, absent) {
			t.Errorf("earlier filter shows %q", absent)
		}
	}
	detail := get(t, studio.New(fixturecore.New(nil)), "/work?filter=earlier&loop=k-paused&lane=bb-1").Body.String()
	if !strings.Contains(detail, "before this loop was held") || !strings.Contains(detail, "<dt>Listed</dt><dd>30h ago</dd>") {
		t.Error("earlier lane detail lacks its reason or listed time")
	}
}

type allLanesQuiet struct {
	*fixturecore.Core
}

func (b allLanesQuiet) Snapshot(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var snap studio.Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	for i := range snap.Work.Items {
		for j := range snap.Work.Items[i].Lanes {
			snap.Work.Items[i].Lanes[j].Quiet = true
		}
	}
	return json.Marshal(snap)
}

func TestWorkNeverDimsALaneThatNeedsYou(t *testing.T) {
	body := get(t, studio.New(allLanesQuiet{fixturecore.New(nil)}), "/work").Body.String()
	for _, lane := range []string{"flaky-test", "api-review", "bb-3"} {
		if !strings.Contains(body, `class="lane" data-lane="`+lane+`"`) {
			t.Errorf("lane %s needs you but is dimmed", lane)
		}
	}
	if !strings.Contains(body, `class="lane quiet" data-lane="usage-reading"`) {
		t.Error("a quiet lane that needs nobody is not dimmed")
	}
	earlier := get(t, studio.New(allLanesQuiet{fixturecore.New(nil)}), "/work?filter=earlier").Body.String()
	if !strings.Contains(earlier, `class="lane quiet" data-lane="bb-1"`) {
		t.Error("an earlier failed lane is not dimmed")
	}
}

func TestWorkRetiredFilterShowsRetiredCoordinators(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/work?filter=retired").Body.String()
	if !strings.Contains(body, ">Handed off <b>1</b>") || !strings.Contains(body, `data-key="k-old"`) {
		t.Error("the retired filter lacks the handed-off coordinator")
	}
	if strings.Contains(body, `data-key="k-api"`) {
		t.Error("the retired filter shows a live coordinator")
	}
	detail := get(t, studio.New(fixturecore.New(nil)), "/work?loop=k-old").Body.String()
	if !strings.Contains(detail, `data-key="k-old"`) {
		t.Error("a retired coordinator's detail is not reachable from the default list")
	}
}

func TestWorkLaneDetailShowsTheSessionAndSaysWhenNoTranscriptIsRecorded(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/work?loop=k-api&lane=flaky-test").Body.String()
	for _, want := range []string{
		"No transcript recorded for this lane",
		`aria-label="Lane session"`, "00000000-0000-4000-8000-0000000000c1",
		`data-copy-command="cd &#39;/example/state/native-lanes/flaky-test/worktree&#39; &amp;&amp; codex resume 00000000-0000-4000-8000-0000000000c1"`,
		"Run this with CODEX_HOME set to that folder.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("lane without a transcript lacks %q", want)
		}
	}
	if n := strings.Count(body, "the lane&#39;s route sets"); n != 1 {
		t.Errorf("the session's folder is said %d times", n)
	}
	for _, absent := range []string{"data-work-transcript", "data-wt-form", "data-wt-interrupt", "Reply…", "Loading transcript…"} {
		if strings.Contains(body, absent) {
			t.Errorf("lane without a transcript shows %q", absent)
		}
	}
	body = get(t, h, "/work?loop=k-api&lane=docs-page").Body.String()
	for _, want := range []string{"data-work-transcript", "data-wt-form"} {
		if !strings.Contains(body, want) {
			t.Errorf("lane with a transcript lacks %q", want)
		}
	}
	if strings.Contains(body, "No transcript recorded") || strings.Contains(body, "Lane session") {
		t.Error("a lane with a transcript and no session says otherwise")
	}
	if list := get(t, h, "/work").Body.String(); strings.Contains(list, "00000000-0000-4000-8000-0000000000c1") {
		t.Error("the work list shows a session ID")
	}
}

func TestWorkNamesEachLaneOnceByItsTitle(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/work").Body.String()
	if regexp.MustCompile(`data-nav[^>]*>#\d`).MatchString(body) {
		t.Error("a lane is named by its number")
	}
	for _, block := range strings.Split(body, `<tr class="loop coord`)[1:] {
		seen := map[string]bool{}
		for _, m := range regexp.MustCompile(`<tr class="lane[^"]*" data-lane="[^"]*">\s*<th scope="row" class="name"><span class="branch" aria-hidden="true"></span><a class="loop-link" href="[^"]*" data-nav[^>]*>([^<]*)</a>`).FindAllStringSubmatch(block, -1) {
			name := strings.ToLower(strings.NewReplacer("-", " ", "_", " ").Replace(regexp.MustCompile(`^#\d+ `).ReplaceAllString(m[1], "")))
			if seen[name] {
				t.Errorf("lane %q is listed twice under one coordinator", m[1])
			}
			seen[name] = true
		}
	}
}

func TestLaneSubsIgnoreCaseAndFallBackToStartTime(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	early, late := now.Add(-3*time.Hour), now.Add(-20*time.Minute)
	subs := studio.LaneSubsForTest([]studio.WorkLane{
		{ID: "bb-1", Kind: "bb", Name: "Docs page", Harness: "bb"},
		{ID: "docs_page", Kind: "native", Name: "docs_page", Harness: "codex", StartedAt: &early},
		{ID: "docs-page", Kind: "native", Name: "docs-page", Harness: "codex", StartedAt: &late},
		{ID: "other", Kind: "native", Name: "other", Harness: "codex", StartedAt: &late},
	}, now)
	want := map[string]string{
		"bb-1":      "BB thread",
		"docs_page": "Codex headless · started 3h ago",
		"docs-page": "Codex headless · started 20m ago",
	}
	for id, sub := range want {
		if subs[id] != sub {
			t.Errorf("lane %s detail = %q, want %q", id, subs[id], sub)
		}
	}
	if _, ok := subs["other"]; ok {
		t.Error("a lane with a name of its own got a detail")
	}
}

func TestWorkOrganizationProtectsPendingLanes(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/work").Body.String()
	if !strings.Contains(body, "data-work-tools hidden") {
		t.Fatal("organization controls should start hidden without JavaScript")
	}
	for id, kind := range map[string]string{
		"flaky-test": "failed", "bb-3": "failed", "usage-reading": "settled",
		"landing-copy": "", "api-review": "", "docs-page": "", "bb-2": "",
	} {
		row := regexp.MustCompile(`data-lane="` + id + `">\s*<th[^>]*>.*?</th>`).FindString(body)
		if row == "" || strings.Contains(row, "data-cleanup=") != (kind != "") || kind != "" && !strings.Contains(row, `data-cleanup="`+kind+`"`) {
			t.Errorf("unexpected cleanup for %s: %s", id, row)
		}
	}
	needs := get(t, h, "/work?filter=needs").Body.String()
	if strings.Contains(needs, "data-work-tools") || !strings.Contains(needs, `data-lane="bb-3"`) || !strings.Contains(needs, "flaky-test") {
		t.Error("Needs you must always list failures without cleanup controls")
	}
}

func TestWorkBBPreferencesFollowOnlyUniqueStableKeys(t *testing.T) {
	core := fixturecore.New(nil)
	const key = "bb-ce216ad504294afca4daa028"
	render := func(id, name, organize, state string, duplicate bool) (string, string) {
		t.Helper()
		raw := snapshotWith(t, core, func(s map[string]any) {
			for _, item := range s["work"].(map[string]any)["items"].([]any) {
				for _, entry := range item.(map[string]any)["lanes"].([]any) {
					lane := entry.(map[string]any)
					if lane["id"] == "bb-3" && lane["name"] == "review" {
						lane["id"], lane["name"], lane["state"] = id, name, state
						if organize == "" {
							delete(lane, "organizeKey")
						} else {
							lane["organizeKey"] = organize
						}
					} else if duplicate && lane["id"] == "bb-2" {
						lane["organizeKey"] = organize
					}
				}
			}
		})
		body := get(t, studio.New(brokenBackend{snapshot: raw}), "/work").Body.String()
		row := regexp.MustCompile(`href="work\?lane=` + id + `&amp;loop=k-api" data-nav data-work-order="([0-9a-f]{32}|)" data-cleanup="failed" data-work-state="([0-9a-f]{32})"`).FindStringSubmatch(body)
		if len(row) != 3 || strings.Contains(body, key) {
			t.Fatal("expected opaque preferences and a positional link")
		}
		return row[1], row[2]
	}
	first, failure := render("bb-3", "review", key, "failed", false)
	next, changed := render("bb-9", "renamed", key, "error", false)
	if first == "" || next != first || failure == changed {
		t.Error("renumbering should keep order while a changed state invalidates hiding")
	}
	if replacement, _ := render("bb-3", "review", "bb-aaaaaaaaaaaaaaaaaaaaaaaa", "failed", false); replacement == first {
		t.Error("a replacement inherited preferences")
	}
	for _, invalid := range []string{"", "bb-3", "bb-AAAAAAAAAAAAAAAAAAAAAAAA", "bb-1234", key} {
		if token, _ := render("bb-3", "Lane 3", invalid, "failed", invalid == key); token != "" {
			t.Error("missing, invalid or ambiguous identity must stay temporary")
		}
	}
}
