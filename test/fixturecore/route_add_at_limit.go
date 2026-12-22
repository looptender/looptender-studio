package fixturecore

import (
	"fmt"

	"github.com/looptender/looptender-studio/studio"
)

const fixtureManyLoops = 30

var (
	noneReady   = studio.AtLimit{Kind: "waits", Why: "none_ready", Text: "waits for reset · none ready", Detail: "No other route passed its last check; it moves when one does. If the provider reports no reset time, it holds for you after one re-prompt."}
	handoffOff  = studio.AtLimit{Kind: "waits", Why: "handoff_off", Text: "waits for reset · handoff off", Detail: "Handoff at a limit is off for this loop (errors.failover_on has no rate_limit). If the provider reports no reset time, it holds for you after one re-prompt."}
	loopStopped = studio.AtLimit{Kind: "stopped", Why: "disabled", Text: "disabled", Detail: "Supervision is disabled for this loop, so nothing is sent and nothing moves."}
)

var reviewAtLimitProblems = map[string]string{
	"configuration_unavailable": "This loop's configuration cannot be read, so it is not known whether it gains this route or what it would do at a limit.",
	"records_unavailable":       "This loop gains this route, but its settings or records cannot be read now, so what it would do at a limit is not known.",
}

func reviewAtLimitProblem(key, loop, problem string) studio.ReviewAtLimit {
	return studio.ReviewAtLimit{Key: key, Loop: loop, Problem: problem, Text: reviewAtLimitProblems[problem]}
}

func (c *Core) SetRouteAddAtLimit(value string) bool {
	switch value {
	case "", "older", "unread", "many":
	default:
		return false
	}
	c.mu.Lock()
	c.routeAddAtLimit = value
	c.mu.Unlock()
	return true
}

func (c *Core) routeAddExtraLoopsLocked() int {
	if c.routeAddAtLimit == "many" {
		return fixtureManyLoops
	}
	return 0
}

func (c *Core) routeAddAtLimitLocked(ownLoop string) []studio.ReviewAtLimit {
	if c.routeAddAtLimit == "older" {
		return nil
	}
	var rows []studio.ReviewAtLimit
	for _, l := range c.loops {
		cfg := c.loopRoutes[l.Key]
		unread := c.routeAddAtLimit == "unread"
		switch {
		case ownLoop != "":
			if l.Key != ownLoop {
				continue
			}
		case unread && l.Key == "k-held":
			rows = append(rows, reviewAtLimitProblem(l.Key, l.InternalName, "configuration_unavailable"))
			continue
		case cfg == nil || cfg.mode != "standard":
			continue
		}
		if unread && (ownLoop != "" || l.Key == "k-site") {
			rows = append(rows, reviewAtLimitProblem(l.Key, l.InternalName, "records_unavailable"))
			continue
		}
		line := c.atLimitLocked(l)
		switch {
		case ownLoop != "" && cfg.mode == "none":
			line = &handoffOff
		case line == nil:
			line = &loopStopped
		case line.Why == "list_empty":
			line = &noneReady
		}
		rows = append(rows, studio.ReviewAtLimit{Key: l.Key, Loop: l.InternalName, AtLimit: line})
	}
	if ownLoop == "" {
		for i := range c.routeAddExtraLoopsLocked() {
			line := &noneReady
			if i%3 == 0 {
				next := fixtureAtLimit["k-api"]
				line = &next
			}
			rows = append(rows, studio.ReviewAtLimit{Key: fmt.Sprintf("k-extra-%d", i+1), Loop: fmt.Sprintf("example-nightly-report-%d", i+1), AtLimit: line})
		}
	}
	return rows
}
