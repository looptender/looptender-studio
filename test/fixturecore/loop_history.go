package fixturecore

import (
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func (c *Core) SetLoopHistory(value string) {
	c.mu.Lock()
	now := c.now().UTC().Truncate(time.Second)
	for i := range c.loops {
		l := &c.loops[i]
		l.Lineage, l.ContinuedIn, l.MigrationReview, l.PermissionHistory, l.SessionpipeWake = nil, nil, nil, "", nil
	}
	api, old := &c.loops[c.loopIndex("k-api")], &c.loops[c.loopIndex("k-old")]
	switch value {
	case "all":
		api.Lineage = &studio.LoopLineage{Count: 2, From: "k-old"}
		old.ContinuedIn = &studio.LoopContinuedIn{Key: "k-api", At: at(now.Add(-72 * time.Hour))}
		api.MigrationReview = &studio.MigrationReview{
			Availability: "available",
			Text:         "3 unfinished assignments declared",
			ObservedAt:   at(now.Add(-5 * time.Hour)),
			Counts:       &studio.MigrationCounts{Assignments: 8, Unfinished: 3, Dormant: 2, Unresolved: 1, DirectLanes: 6, AbsentAssignments: 4},
		}
		api.PermissionHistory = "permission_observed"
		api.SessionpipeWake = &studio.SessionpipeWake{
			Since:      at(now.Add(-12 * time.Minute)),
			ForSeconds: 720,
			Text:       "a wake has been running since " + now.Add(-12*time.Minute).Format(time.RFC3339) + " (12m0s): the agent has not finished answering it, so the next wake waits. sessionpipe has no cancel; a wake still running after a day no longer holds the next one back.",
		}
	case "unlisted":
		next := now.Add(20*time.Minute + 30*time.Second)
		api.Lineage = &studio.LoopLineage{Count: 1, From: "k-gone"}
		old.ContinuedIn = &studio.LoopContinuedIn{At: at(now.Add(-72 * time.Hour))}
		api.PermissionHistory = "unavailable"
		api.SessionpipeWake = &studio.SessionpipeWake{
			Held:    true,
			Outcome: "refused",
			Code:    "folder",
			Until:   at(next),
			Text:    "last wake refused: folder, next attempt after " + next.Format(time.RFC3339) + " or the session's next turn; nothing is sent until then",
		}
	}
	c.mu.Unlock()
	c.broadcast()
}
