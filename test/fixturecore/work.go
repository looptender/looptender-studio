package fixturecore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type fixtureLane struct {
	lane   studio.WorkLane
	brief  string
	report string
}

func fixtureLanes(now time.Time) map[string][]fixtureLane {
	native := func(id, harness, state, outcome, class string, started, settled time.Duration) studio.WorkLane {
		l := studio.WorkLane{ID: id, Kind: "native", Name: id, Harness: harness, State: state, Outcome: outcome, ErrorClass: class, StartedAt: at(now.Add(-started))}
		l.Phrase = map[string]string{"running": "Running", "settled": "Settled", "no_handoff": "No handoff", "error": "Error", "unknown": "Unknown"}[state]
		if settled > 0 {
			l.SettledAt = at(now.Add(-settled))
		}
		return l
	}
	return map[string][]fixtureLane{
		"k-api": {
			{lane: native("docs-page", "claude-code", "running", "", "", 6*time.Minute, 0), brief: "Write the fictional docs page for example-app.\n"},
			{lane: native("usage-reading", "claude-code", "settled", "complete", "", 50*time.Minute, 18*time.Minute),
				brief:  "Add the fictional usage reading.\n",
				report: "# usage-reading\n\nOpened example-app pull request 42 with the usage reading.\nChecks: 9 of 9 passed on the head commit.\nOpen: nothing.\n"},
			{lane: withSession(native("flaky-test", "codex", "error", "", "auth", 70*time.Minute, 40*time.Minute), "00000000-0000-4000-8000-0000000000c1", "route",
				"cd '/example/state/native-lanes/flaky-test/worktree' && codex resume 00000000-0000-4000-8000-0000000000c1",
				"The session is saved in the config folder the lane's route sets with CODEX_HOME. Run this with CODEX_HOME set to that folder."),
				brief: "Fix the fictional flaky test.\n"},
			{lane: native("api-review", "claude-code", "no_handoff", "", "", 31*time.Hour, 30*time.Hour), brief: "Review the fictional API change.\n"},
		},
		"k-site": {
			{lane: native("landing-copy", "claude-code", "settled", "waiting", "", 3*time.Hour, 2*time.Hour),
				brief:  "Rewrite the fictional landing copy.\n",
				report: "# landing-copy\n\nDraft pull request 7 is open.\nWaiting on a person: the headline needs a decision.\n"},
		},
	}
}

func withSession(l studio.WorkLane, id, home, command, note string) studio.WorkLane {
	l.SessionID, l.SessionHome = id, home
	l.Resume = &studio.LaneResume{Command: command, Note: note}
	return l
}

var fixtureOrganizeKeys = map[string]string{
	"changelog draft":     "bb-3686e82781a945feb02695b2",
	"release notes check": "bb-4d45c7a32751447b82b7d540",
	"review":              "bb-ce216ad504294afca4daa028",
	"nightly report":      "bb-743bd036182b42dc8831bcb1",
}

var fixtureActivity = map[string]time.Duration{
	"k-api":    2 * time.Minute,
	"k-docs":   20 * time.Minute,
	"k-site":   41 * time.Hour,
	"k-held":   10 * time.Minute,
	"k-batch":  3 * time.Hour,
	"k-paused": 30 * time.Hour,
	"k-old":    9 * 24 * time.Hour,
}

var fixtureListed = map[string]time.Duration{
	"k-api":    time.Minute,
	"k-batch":  3 * time.Minute,
	"k-paused": 30 * time.Hour,
}

var fixtureHandedOff = map[string]bool{"k-old": true}

var fixtureLaneNeedsPerson = map[string]bool{"error": true, "unknown": true, "no_handoff": true, "failed": true}

const fixtureQuietAfter = 24 * time.Hour

func fixtureGroup(l studio.Loop) (string, string) {
	switch {
	case fixtureHandedOff[l.Key]:
		return "handed_off", "Handed off"
	case l.Inactive || l.State == "paused" || l.State == "stopped" || l.State == "off" || l.State == "finished":
		return "paused", "Paused or idle"
	}
	return "live", "Live"
}

func (c *Core) workLocked() *studio.WorkPart {
	now := c.now().UTC().Truncate(time.Second)
	quiet := func(t *time.Time) bool { return t != nil && now.Sub(*t) > fixtureQuietAfter }
	w := &studio.WorkPart{Availability: "available", Usage: "not_reported", PullRequests: "not_looked_up",
		QuietAfterSeconds: int64(fixtureQuietAfter / time.Second), Items: []studio.WorkItem{}}
	for _, l := range c.loops {
		if l.Archived {
			continue
		}
		group, label := fixtureGroup(l)
		item := studio.WorkItem{Loop: l.Key, Group: group, GroupLabel: label, Lanes: []studio.WorkLane{}, Omitted: l.Lanes.Omitted}
		if d, ok := fixtureActivity[l.Key]; ok {
			item.LastActiveAt = at(now.Add(-d))
			item.Quiet = quiet(item.LastActiveAt)
		} else {
			item.Quiet = group != "live"
		}
		if l.NeedsYou {
			item.Quiet = false
		}
		for _, f := range c.lanes[l.Key] {
			lane := f.lane
			lane.SessionID, lane.SessionHome, lane.Resume = "", "", nil
			lane.LastAt, lane.LastBasis = lane.StartedAt, "started"
			if lane.SettledAt != nil {
				lane.LastAt, lane.LastBasis = lane.SettledAt, "settled"
			}
			lane.Quiet = quiet(lane.LastAt) && !fixtureLaneNeedsPerson[lane.State]
			item.Lanes = append(item.Lanes, lane)
		}
		for _, bb := range l.Lanes.Items {
			name := bb.Title
			if name == "" {
				name = "Lane " + strconv.Itoa(bb.Number)
			}
			lane := studio.WorkLane{ID: "bb-" + strconv.Itoa(bb.Number), Kind: "bb", Name: name, Harness: "bb", State: bb.State, Phrase: bb.Phrase,
				Stale: l.Lanes.Availability == "stale", Reason: bb.Reason, OrganizeKey: fixtureOrganizeKeys[bb.Title]}
			if d, ok := fixtureListed[l.Key]; ok {
				lane.LastAt, lane.LastBasis = at(now.Add(-d)), "listed"
				lane.Quiet = quiet(lane.LastAt) && (lane.Stale || !fixtureLaneNeedsPerson[lane.State])
			}
			item.Lanes = append(item.Lanes, lane)
		}
		w.Items = append(w.Items, item)
	}
	order := map[string]int{"live": 0, "paused": 1, "handed_off": 2}
	sort.SliceStable(w.Items, func(i, j int) bool {
		a, b := w.Items[i], w.Items[j]
		if order[a.Group] != order[b.Group] {
			return order[a.Group] < order[b.Group]
		}
		if a.LastActiveAt == nil || b.LastActiveAt == nil {
			return a.LastActiveAt != nil && b.LastActiveAt == nil
		}
		return a.LastActiveAt.After(*b.LastActiveAt)
	})
	return w
}

func (c *Core) findLane(loop, id string) (fixtureLane, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, f := range c.lanes[loop] {
		if f.lane.ID == id {
			return f, true
		}
	}
	return fixtureLane{}, false
}

var errNoLane = &Refusal{Status: http.StatusNotFound, Text: "No such lane."}

func (c *Core) WorkLane(_ context.Context, loop, id string) (json.RawMessage, error) {
	c.mu.Lock()
	var f fixtureLane
	ok := false
	for _, item := range c.lanes[loop] {
		if item.lane.ID == id {
			f = item
			ok = true
			break
		}
	}
	if !ok {
		c.mu.Unlock()
		return nil, errNoLane
	}
	meta := c.laneCheckpointMetaLocked(loop, f)
	_, recorded := c.workEvents[workLaneKey(loop, id)]
	now := c.now().UTC().Truncate(time.Second)
	c.mu.Unlock()
	sum := sha256.Sum256([]byte(f.brief))
	doc := studio.LaneDoc{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        now,
		Loop:          loop,
		Lane:          f.lane,
		Brief:         studio.LaneFile{State: "available", File: "prompt.md", Bytes: int64(len(f.brief)), Digest: "sha256:" + hex.EncodeToString(sum[:])},
		Report:        studio.LaneFile{State: "missing", File: "report.md"},
		Transcript:    studio.LaneFile{State: "missing", File: "events.jsonl"},
		Checkpoint:    meta,
	}
	if recorded {
		doc.Transcript.State = "available"
	}
	if f.report != "" {
		doc.Report = studio.LaneFile{State: "available", File: "report.md", Bytes: int64(len(f.report))}
	}
	c.mu.Lock()
	c.setLaneFileStatesLocked(&doc)
	c.mu.Unlock()
	return json.Marshal(doc)
}

func (c *Core) WorkReport(_ context.Context, loop, id string) (json.RawMessage, error) {
	if err := c.readFailure("report"); err != nil {
		return nil, err
	}
	f, ok := c.findLane(loop, id)
	if !ok {
		return nil, errNoLane
	}
	c.mu.Lock()
	err := c.reportFailureLocked()
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if f.report == "" {
		return nil, errNoReport
	}
	return json.Marshal(studio.LaneReport{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        c.now().UTC().Truncate(time.Second),
		Loop:          loop,
		Lane:          id,
		File:          "report.md",
		Bytes:         int64(len(f.report)),
		Text:          f.report,
	})
}
