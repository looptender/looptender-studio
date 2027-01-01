package fixturecore

import (
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const carryOnLoop = "k-docs"

func (c *Core) SetCarryOn(value string) bool {
	switch value {
	case "", "ready", "brief", "next-lane", "no-reset", "needs-setup", "routes-spent":
	default:
		return false
	}
	c.mu.Lock()
	c.carryOn = value
	c.carryOnResets = c.now().UTC().Truncate(time.Second).Add(2*time.Hour + 25*time.Minute)
	c.mu.Unlock()
	c.broadcast()
	return true
}

func (c *Core) carryOnLocked(l *studio.Loop) {
	if c.carryOn == "" || l.Key != carryOnLoop {
		return
	}
	l.State, l.Phrase, l.Reason = "waiting_on_limit", "Waiting on a limit", "The observed session is at a usage limit."
	l.Sends, l.MoveTo, l.MoveToProvider, l.PersonMoves, l.MoveOutcome = nil, nil, false, nil, nil
	limit := "The observed session is at a usage limit with no known reset time."
	step := &studio.CarryOn{State: "ready"}
	if c.carryOn != "no-reset" {
		resets := c.carryOnResets
		step.ResetsAt = &resets
		limit = "The observed session is at a usage limit that resets at " + resets.Format(time.RFC3339) + "."
	}
	switch c.carryOn {
	case "needs-setup":
		step.State = "needs_setup"
		step.Text = limit + " To carry on meanwhile in a lane, the loop needs a lane route, its repository under progress.repositories, and lanes enabled: see docs/native-lanes.md, Lanes for an observed coordinator."
	case "routes-spent":
		step.State = "routes_spent"
		step.Text = limit + " No lane route of this loop can start now: each is at its own usage limit, or its limit record cannot be read."
	default:
		id := "carry-on-1"
		if c.carryOn == "next-lane" {
			id = "carry-on-2"
		}
		step.HasBrief = c.carryOn == "brief"
		step.Text = limit + " To carry on meanwhile, write a brief and start a lane on a route with its own limit. It starts from the last commit; uncommitted changes stay behind."
		step.Command = "looptender lanes spawn --id " + id + " --route lane-docs --repo /work/example-app --base HEAD --branch lt/" + id + " --prompt-file /private/example/example-docs-carry-on.md -c /private/example/looptender.yaml"
	}
	if c.changes == "remote" {
		step.Command = ""
	}
	l.CarryOn = step
}
