package studio_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strconv"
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
		{"no loops", empty, 0, true},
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
				if n, _ := strconv.Atoi(m[2]); n != tc.want || (m[1] != "") != (tc.want == 0) {
					t.Errorf("%s: Work badge %s (hidden %q), want %d", page, m[2], m[1], tc.want)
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
