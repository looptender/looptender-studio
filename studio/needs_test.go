package studio_test

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

var (
	overviewNeeds = regexp.MustCompile(`data-needs-link>Needs you <b>(\d+)</b>`)
	overviewHref  = regexp.MustCompile(`<a class="needs-link" href="([^"]*)" data-needs-link>`)
	workBadge     = regexp.MustCompile(`data-badge="work"( hidden)?><span data-badge-count>(\d+)</span>`)
	needsChip     = regexp.MustCompile(`>Needs you <b>(\d+)</b></a>`)
	needsSub      = regexp.MustCompile(`(\d+) needs you</p>`)
	needsLoopRow  = regexp.MustCompile(`<tr class="loop coord[^"]*" data-key="[^"]*" data-needs>`)
	needsLaneRow  = regexp.MustCompile(`<tr class="lane[^"]*" data-lane="`)
	unlistedLink  = regexp.MustCompile(`data-unlisted><a class="needs-link" href="./#h-review">To review <b>(\d+)</b>`)
)

func firstInt(t *testing.T, re *regexp.Regexp, body string, group int) (int, bool) {
	t.Helper()
	m := re.FindStringSubmatch(body)
	if m == nil {
		return 0, false
	}
	n, err := strconv.Atoi(m[group])
	if err != nil {
		t.Fatal(err)
	}
	return n, true
}

func snapshotWith(t *testing.T, core *fixturecore.Core, edit func(map[string]any)) json.RawMessage {
	t.Helper()
	raw, err := core.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var snap map[string]any
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	edit(snap)
	out, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestNeedsYouIsOneCountEverywhere(t *testing.T) {
	withApprovals := func() *fixturecore.Core {
		c := fixturecore.New(nil)
		c.SetApprovalsState("pending")
		return c
	}
	unlisted := withApprovals()
	empty := fixturecore.New(nil)
	empty.Empty()
	cases := []struct {
		name    string
		backend studio.Backend
		want    int
		listed  bool
	}{
		{"fixture", fixturecore.New(nil), 5, true},
		{"approvals for listed loops", withApprovals(), 7, true},
		{"an approval for no listed loop", brokenBackend{snapshot: snapshotWith(t, unlisted, func(s map[string]any) {
			for _, n := range s["needsYou"].([]any) {
				need := n.(map[string]any)
				if need["kind"] == "handoff_approval" && need["key"] == "k-api" {
					need["key"] = "k-gone"
				}
			}
		})}, 7, true},
		{"an approval for an archived loop", brokenBackend{snapshot: snapshotWith(t, withApprovals(), func(s map[string]any) {
			for _, n := range s["needsYou"].([]any) {
				need := n.(map[string]any)
				if need["kind"] == "handoff_approval" && need["key"] == "k-api" {
					need["key"] = "k-2025"
				}
			}
		})}, 7, true},
		{"two approvals for one unlisted key", brokenBackend{snapshot: snapshotWith(t, withApprovals(), func(s map[string]any) {
			needs := s["needsYou"].([]any)
			for _, n := range needs {
				need := n.(map[string]any)
				if need["kind"] == "handoff_approval" && need["key"] == "k-api" {
					need["key"] = "k-gone"
					second := map[string]any{}
					for k, v := range need {
						second[k] = v
					}
					second["approvalId"] = "ap-second"
					s["needsYou"] = append(needs, second)
					break
				}
			}
		})}, 8, true},
		{"no loops", empty, 0, true},
		{"unreadable core", brokenBackend{err: errors.New("core unreadable")}, 0, false},
		{"older core with an archived loop marked", brokenBackend{snapshot: snapshotWith(t, fixturecore.New(nil), func(s map[string]any) {
			delete(s, "work")
			for _, l := range s["loops"].([]any) {
				loop := l.(map[string]any)
				if loop["archived"] == true {
					loop["needsYou"] = true
				}
			}
		})}, 2, false},
		{"older core with no work part", brokenBackend{snapshot: snapshotWith(t, fixturecore.New(nil), func(s map[string]any) { delete(s, "work") })}, 2, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := studio.New(tc.backend)
			overview := get(t, h, "/").Body.String()
			if n, ok := firstInt(t, overviewNeeds, overview, 1); n != tc.want || ok != (tc.want > 0) {
				t.Errorf("Overview link says %d (shown %v), want %d", n, ok, tc.want)
			}
			if tc.want > 0 {
				wantHref := "#h-loops"
				if tc.listed {
					wantHref = "work?filter=needs"
				}
				if m := overviewHref.FindStringSubmatch(overview); m == nil || m[1] != wantHref {
					t.Errorf("Overview link goes to %v, want %s", m, wantHref)
				}
			}
			for page, body := range map[string]string{"Overview": overview, "Work": get(t, h, "/work").Body.String()} {
				m := workBadge.FindStringSubmatch(body)
				if m == nil {
					t.Fatalf("%s has no Work badge", page)
				}
				wantBadge := tc.want
				if !tc.listed {
					wantBadge = 0
				}
				if n, _ := strconv.Atoi(m[2]); n != wantBadge || (m[1] != "") != (wantBadge == 0) {
					t.Errorf("%s: Work badge %s (hidden %q), want %d", page, m[2], m[1], wantBadge)
				}
				if regexp.MustCompile(`data-badge="needs"`).MatchString(body) {
					t.Errorf("%s has a second needs badge", page)
				}
			}
			if !tc.listed {
				return
			}
			work := get(t, h, "/work?filter=needs").Body.String()
			if n, _ := firstInt(t, needsChip, work, 1); n != tc.want {
				t.Errorf("Needs you filter says %d, want %d", n, tc.want)
			}
			if n, ok := firstInt(t, needsSub, work, 1); n != tc.want || ok != (tc.want > 0) {
				t.Errorf("Work heading says %d needs you (shown %v), want %d", n, ok, tc.want)
			}
			unlisted, _ := firstInt(t, unlistedLink, work, 1)
			rows := len(needsLoopRow.FindAllString(work, -1)) + len(needsLaneRow.FindAllString(work, -1)) + unlisted
			if rows != tc.want {
				t.Errorf("Needs you lists %d items, want %d", rows, tc.want)
			}
		})
	}
}

func TestWorkTellsSameNamedLanesApart(t *testing.T) {
	raw := snapshotWith(t, fixturecore.New(nil), func(s map[string]any) {
		for _, it := range s["work"].(map[string]any)["items"].([]any) {
			item := it.(map[string]any)
			if item["loop"] != "k-api" {
				continue
			}
			lanes := item["lanes"].([]any)
			for _, extra := range []map[string]any{
				{"id": "bb-7", "kind": "bb", "name": "docs page", "harness": "bb", "state": "failed", "phrase": "Failed"},
				{"id": "bb-8", "kind": "bb", "name": "docs page", "harness": "bb", "state": "working", "phrase": "Working"},
				{"id": "bb-9", "kind": "bb", "name": "Lane 3", "harness": "bb", "state": "working", "phrase": "Working"},
				{"id": "bb-3", "kind": "bb", "name": "Lane 3", "harness": "bb", "state": "working", "phrase": "Working"},
			} {
				lanes = append(lanes, extra)
			}
			item["lanes"] = lanes
		}
	})
	body := get(t, studio.New(brokenBackend{snapshot: raw}), "/work").Body.String()
	row := regexp.MustCompile(`<tr class="lane[^"]*" data-lane="([^"]*)">\s*<th scope="row" class="name"><span class="branch" aria-hidden="true"></span><a class="loop-link" href="[^"]*" data-nav[^>]*>([^<]*)</a>(?:<span class="sub coord-sub" data-lane-sub>([^<]*)</span>)?`)
	seen := map[string]string{}
	subs := map[string]string{}
	for _, m := range row.FindAllStringSubmatch(body, -1) {
		subs[m[1]] = m[3]
		key := m[2] + "|" + m[3]
		if other, dup := seen[key]; dup {
			t.Errorf("lanes %s and %s read the same: %q", other, m[1], key)
		}
		seen[key] = m[1]
	}
	want := map[string]string{
		"docs-page":  "Claude Code headless",
		"bb-7":       "BB thread · number 7",
		"bb-8":       "BB thread · number 8",
		"bb-3":       "BB thread · number 3",
		"bb-9":       "BB thread · number 9",
		"flaky-test": "",
	}
	for id, sub := range want {
		if got, ok := subs[id]; !ok || got != sub {
			t.Errorf("lane %s detail = %q (listed %v), want %q", id, got, ok, sub)
		}
	}
}

func TestNeedsYouRowSaysAnApprovalIsWaiting(t *testing.T) {
	c := fixturecore.New(nil)
	c.SetApprovalsState("pending")
	body := get(t, studio.New(c), "/work?filter=needs").Body.String()
	for _, row := range strings.Split(body, `<tr class="loop coord`)[1:] {
		end := strings.Index(row, "</tr>")
		row = row[:end]
		if strings.Contains(row, "data-needs") && !strings.Contains(row, `data-row-note`) && !strings.Contains(row, `data-row-approval`) && !strings.Contains(row, `Waiting for you`) {
			t.Errorf("a row counted under Needs you does not say why: %.120s", row)
		}
	}
	if !regexp.MustCompile(`data-key="k-api" data-needs>[\s\S]*?data-row-approval>Approval waiting</span>`).MatchString(body) {
		t.Error("Example API's row does not say an approval is waiting")
	}
}

func TestReviewItemForALoopNotListedKeepsThePageWhole(t *testing.T) {
	core := fixturecore.New(nil)
	before := get(t, studio.New(core), "/").Body.String()
	want, _ := firstInt(t, overviewNeeds, before, 1)
	body := get(t, studio.New(brokenBackend{snapshot: snapshotWith(t, core, func(s map[string]any) {
		s["toReview"] = append(s["toReview"].([]any),
			map[string]any{"key": "k-gone", "loop": "example-gone", "kind": "wake_limit", "reason": "It is close to its wake limit (9/10).", "thresholdPercent": 90},
			map[string]any{"key": "k-api", "loop": "example-api", "kind": "long_quiet_spell", "reason": "It has been quiet <b>for two days</b>."})
	})}), "/").Body.String()
	for _, text := range []string{
		`To review <span class="count-badge">3</span>`,
		`data-key="k-gone"`, `<span class="need-loop">example-gone</span>`, "It is close to its wake limit (9/10).",
		`<span class="chip">long quiet spell</span>`, "It has been quiet &lt;b&gt;for two days&lt;/b&gt;.",
		`id="h-loops"`, "</html>",
	} {
		if !strings.Contains(body, text) {
			t.Errorf("page lacks %q", text)
		}
	}
	if strings.Contains(body, "?loop=k-gone") || strings.Contains(body, `href="?loop="`) {
		t.Error("a loop that is not listed has a link to a detail that does not exist")
	}
	if got, _ := firstInt(t, overviewNeeds, body, 1); got != want {
		t.Errorf("Needs you %d, want %d: review items are not counted", got, want)
	}
}
