package fixturecore

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const movePersonOnly = "Only a person's local Studio session can move a loop to another route. Nothing was asked."

var moveSettled = map[string]string{
	"moved":     "moved to %s as a person asked",
	"not_moved": "the move to %s did not happen (its probe did not confirm it could take over)",
	"held":      "the move to %s holds the loop for a person: a BB thread creation with an unknown outcome is on record",
	"failed":    "the move to %s failed: [path] could not be written",
	"refused":   "this check decided something other than waiting, so the move to %s was dropped (await_user: the provider reported an authentication error)",
}

func moveTarget(loop studio.Loop, route string) (studio.MoveTarget, bool) {
	for _, t := range loop.MoveTo {
		if t.ID == route {
			return t, true
		}
	}
	return studio.MoveTarget{}, false
}

func (c *Core) moveCurrent(key string) string {
	if r := c.moveRoutes[key]; r != "" {
		return r
	}
	return "primary"
}

func (c *Core) prepareMove(key, route string) ([]byte, error) {
	i := c.loopIndex(key)
	if i < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	if c.changes != "all" {
		return refused("refused", "Moving a loop needs --allow-changes. Nothing was asked.", false)
	}
	if !c.person {
		return refused("refused", movePersonOnly, false)
	}
	loop := c.loops[i]
	if slices.Contains(loop.Can, "resume") {
		return refused("refused", "The loop is paused, disabled, completed or holding for a person, so the move to "+route+" was dropped. Nothing was asked.", false)
	}
	target, ok := moveTarget(loop, route)
	if !ok {
		return refused("refused", strings.ToUpper(route[:1])+route[1:]+" is not an enabled route of this loop, so nothing moved. Nothing was asked.", false)
	}
	if target.Mode == "new_thread" && loop.Key == "k-api" {
		return refused("refused", strings.ToUpper(route[:1])+route[1:]+" starts a new BB thread and this loop has started its maximum; nothing moved. Nothing was asked.", false)
	}
	lines := [][]studio.TextPart{{{T: "Moves from " + c.moveCurrent(key) + " to " + route + " on the loop's next check, at most once."}}}
	replaces := ""
	if w := loop.MoveWaiting; w != nil {
		replaces = w.Route
		lines = append(lines, []studio.TextPart{{T: "Replaces the move to " + w.Route + " already waiting."}})
	}
	switch target.Mode {
	case "new_thread":
		lines = append(lines, []studio.TextPart{{T: "Starts a new BB thread: 1 of 3 this loop may start, at least an hour apart."}})
	case "in_place":
		lines = append(lines, []studio.TextPart{{T: "Switches this thread in place."}})
	default:
		lines = append(lines, []studio.TextPart{{T: "Briefs the route's own session."}})
	}
	lines = append(lines,
		[]studio.TextPart{{T: "The conversation it leaves is not stopped, archived or messaged."}},
		[]studio.TextPart{{T: "Dropped if stop, pause or a hold comes first, or if it waits more than 30 minutes."}},
		[]studio.TextPart{{T: "Switch-back rules are unchanged; the loop may return to a more preferred route."}},
	)
	now := c.now().UTC()
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = pending{key: key, action: "move", route: route, replaces: replaces, revision: c.revisions[key], expires: now.Add(2 * time.Minute)}
	return reply(studio.ChangeReply{Preview: &studio.Preview{
		Action:    "move",
		Key:       key,
		Title:     "Move " + loop.InternalName + " to " + route + "?",
		Lines:     lines,
		Confirm:   "Move",
		Form:      token,
		ExpiresAt: now.Add(2 * time.Minute),
	}})
}

func (c *Core) confirmMove(key, route, action string, p pending) ([]byte, error) {
	if p.key != key || p.action != action || p.route != route {
		return refused("review_again", "This review expired, was already used, or belongs to another page. Review again; nothing was asked.", true)
	}
	if c.now().After(p.expires) {
		return refused("review_again", "This review expired, was already used, or belongs to another page. Review again; nothing was asked.", true)
	}
	if !c.person {
		return refused("refused", movePersonOnly, false)
	}
	i := c.loopIndex(key)
	if i < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	loop := &c.loops[i]
	waiting := ""
	if loop.MoveWaiting != nil {
		waiting = loop.MoveWaiting.Route
	}
	if c.revisions[key] != p.revision || waiting != p.replaces {
		return refused("review_again", "The loop's route, this route's settings, the threads it has started or the move already waiting changed since this review. Review again; nothing was asked.", true)
	}
	c.revisions[key]++
	loop.MoveWaiting = &studio.MoveWaiting{Route: route, From: c.moveCurrent(key), RequestedAt: c.now().UTC()}
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: loop.InternalName + " moves to " + route + " on its next check."}})
}

func (c *Core) SettleMove(key, outcome string) error {
	format, ok := moveSettled[outcome]
	if !ok {
		return errors.New("unknown outcome")
	}
	c.mu.Lock()
	i := c.loopIndex(key)
	if i < 0 || c.loops[i].MoveWaiting == nil {
		c.mu.Unlock()
		return errors.New("no move waiting")
	}
	loop := &c.loops[i]
	route := loop.MoveWaiting.Route
	from := c.moveCurrent(key)
	loop.MoveWaiting = nil
	loop.MoveOutcome = &studio.MoveOutcome{Route: route, Outcome: outcome, Text: fmt.Sprintf(format, route), At: c.now().UTC()}
	if outcome == "moved" {
		c.moveRoutes[key] = route
		loop.Model = route
		loop.MoveTo = slices.DeleteFunc(slices.Clone(loop.MoveTo), func(t studio.MoveTarget) bool { return t.ID == route })
		if from != "primary" {
			loop.MoveTo = append(loop.MoveTo, studio.MoveTarget{ID: from, Mode: "own_session"})
		}
	}
	c.revisions[key]++
	c.mu.Unlock()
	c.broadcast()
	return nil
}
