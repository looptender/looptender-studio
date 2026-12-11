package fixturecore

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const movePersonOnly = "Only a person's local Studio session can move a loop to another route. Nothing was asked."

const moveWaitsText = "Waits for the loop's next check."

var moveDropText = map[string]string{
	"expired":  "It has waited more than 30 minutes, so the next check drops it.",
	"stopped":  "Stop was requested, so the next check drops it.",
	"held":     "The loop is paused, off, completed or holding for you, so the next check drops it.",
	"inactive": "No check has read this loop recently, so nothing will take it.",
}

var moveSettledReason = map[string]string{
	"moved":     "moved",
	"not_moved": "not_moved",
	"held":      "held",
	"failed":    "failed",
	"refused":   "check_held",
}

var moveReasonText = map[string]string{
	"moved":        "Moved as a person asked.",
	"not_moved":    "The route could not take over, so nothing moved.",
	"held":         "The move's outcome is unknown, so the loop holds for you.",
	"failed":       "The move failed; the loop's log has the error.",
	"check_held":   "The check decided something other than waiting, so the move was dropped.",
	"network_down": "The network was down, so the move was dropped.",
}

var moveBlockText = map[string]string{
	"network_down": "The network is down, so the move to %s was dropped. Nothing was asked.",
	"held":         "The loop is paused, disabled, completed or holding for a person, so the move to %s was dropped. Nothing was asked.",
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
		return refused("refused", fmt.Sprintf(moveBlockText["held"], route), false)
	}
	if block := c.moveBlocked[key]; block != "" {
		return refused("refused", fmt.Sprintf(moveBlockText[block], route), false)
	}
	target, ok := moveTarget(loop, route)
	if !ok {
		return refused("refused", "The route "+route+" is not an enabled route of this loop, so nothing moved. Nothing was asked.", false)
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
	loop.MoveWaiting = &studio.MoveWaiting{Route: route, From: c.moveCurrent(key), RequestedAt: c.now().UTC(), Text: moveWaitsText}
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: loop.InternalName + " moves to " + route + " on its next check."}})
}

func (c *Core) SettleMove(key, outcome string) error {
	reason, ok := moveSettledReason[outcome]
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
	loop.MoveOutcome = &studio.MoveOutcome{Route: route, Outcome: outcome, Reason: reason, Text: moveReasonText[reason], At: c.now().UTC()}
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

func (c *Core) BlockMove(key, reason string) error {
	if _, ok := moveBlockText[reason]; !ok && reason != "" {
		return errors.New("unknown reason")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loopIndex(key) < 0 {
		return errors.New("no such loop")
	}
	c.moveBlocked[key] = reason
	return nil
}

func (c *Core) DropMove(key, drop string) error {
	text, ok := moveDropText[drop]
	if !ok {
		return errors.New("unknown drop")
	}
	c.mu.Lock()
	i := c.loopIndex(key)
	if i < 0 || c.loops[i].MoveWaiting == nil {
		c.mu.Unlock()
		return errors.New("no move waiting")
	}
	w := *c.loops[i].MoveWaiting
	w.Drop, w.Text = drop, text
	c.loops[i].MoveWaiting = &w
	c.mu.Unlock()
	c.broadcast()
	return nil
}
