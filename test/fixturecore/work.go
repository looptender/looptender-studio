package fixturecore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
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
			{lane: native("flaky-test", "codex", "error", "", "auth", 70*time.Minute, 40*time.Minute), brief: "Fix the fictional flaky test.\n"},
			{lane: native("api-review", "claude-code", "no_handoff", "", "", 2*time.Hour, time.Hour), brief: "Review the fictional API change.\n"},
		},
		"k-site": {
			{lane: native("landing-copy", "claude-code", "settled", "waiting", "", 3*time.Hour, 2*time.Hour),
				brief:  "Rewrite the fictional landing copy.\n",
				report: "# landing-copy\n\nDraft pull request 7 is open.\nWaiting on a person: the headline needs a decision.\n"},
		},
	}
}

func (c *Core) workLocked() *studio.WorkPart {
	w := &studio.WorkPart{Availability: "available", Usage: "not_reported", PullRequests: "not_looked_up", Items: []studio.WorkItem{}}
	for _, l := range c.loops {
		if l.Archived {
			continue
		}
		item := studio.WorkItem{Loop: l.Key, Lanes: []studio.WorkLane{}, Omitted: l.Lanes.Omitted}
		for _, f := range c.lanes[l.Key] {
			item.Lanes = append(item.Lanes, f.lane)
		}
		for _, bb := range l.Lanes.Items {
			name := "#" + strconv.Itoa(bb.Number)
			if bb.Title != "" {
				name += " " + bb.Title
			}
			item.Lanes = append(item.Lanes, studio.WorkLane{ID: "bb-" + strconv.Itoa(bb.Number), Kind: "bb", Name: name, Harness: "bb", State: bb.State, Phrase: bb.Phrase})
		}
		w.Items = append(w.Items, item)
	}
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
		Checkpoint:    meta,
	}
	if f.report != "" {
		doc.Report = studio.LaneFile{State: "available", File: "report.md", Bytes: int64(len(f.report))}
	}
	return json.Marshal(doc)
}

func (c *Core) WorkReport(_ context.Context, loop, id string) (json.RawMessage, error) {
	f, ok := c.findLane(loop, id)
	if !ok {
		return nil, errNoLane
	}
	if f.report == "" {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "This lane has no report.md yet."}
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
