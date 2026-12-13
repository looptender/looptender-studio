package fixturecore

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

var moveToModels = map[string][]studio.MoveModel{
	"claude-code": {
		{ID: "claude-opus-5-5", Name: "Opus 5.5", Default: true, Efforts: []string{"low", "medium", "high"}},
		{ID: "claude-sonnet-5-5", Name: "Sonnet 5.5", Efforts: []string{"low", "medium", "high"}},
	},
	"codex": {
		{ID: "example-codex-model", Name: "Example Codex", Default: true, Efforts: []string{"low", "medium", "high"}},
		{ID: "example-codex-small", Name: "Example Codex Small", Efforts: []string{}},
	},
}

func isMoveTo(body json.RawMessage) (studio.ActionRequest, bool, error) {
	var peek struct {
		Action string `json:"action"`
	}
	if json.Unmarshal(body, &peek) != nil || (peek.Action != "move_to" && peek.Action != "move_to_options" && peek.Action != "renew_person_moves") {
		return studio.ActionRequest{}, false, nil
	}
	var req studio.ActionRequest
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || req.Route != "" {
		return req, true, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a move."}
	}
	if req.Action == "move_to_options" || req.Action == "renew_person_moves" {
		if req.Provider != "" || req.Model != "" || req.Reasoning != "" || req.PermissionMode != "" {
			return req, true, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a move."}
		}
		return req, true, nil
	}
	if req.PermissionMode == "" {
		req.PermissionMode = "accept-edits"
	}
	if _, ok := moveToModels[req.Provider]; !ok || req.Model == "" || len(req.Model) > 128 {
		return req, true, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a move."}
	}
	return req, true, nil
}

func (c *Core) moveToLoop(key string) (*studio.Loop, []byte, error) {
	i := c.loopIndex(key)
	if i < 0 {
		return nil, nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	if c.changes != "all" {
		out, err := refused("refused", "Moving a loop needs --allow-changes. Nothing was asked.", false)
		return nil, out, err
	}
	if !c.person {
		out, err := refused("refused", movePersonOnly, false)
		return nil, out, err
	}
	if !c.loops[i].MoveToProvider {
		out, err := refused("refused", "Moving to another provider in BB needs a loop whose first route is a BB thread. Nothing was asked.", false)
		return nil, out, err
	}
	return &c.loops[i], nil, nil
}

func (c *Core) moveToOptions(key string) ([]byte, error) {
	loop, out, err := c.moveToLoop(key)
	if loop == nil {
		return out, err
	}
	choices := &studio.MoveChoices{Current: studio.MoveChoice{Provider: loop.Provider, Model: loop.Model, Reasoning: "medium"}}
	for _, id := range []string{"claude-code", "codex"} {
		_, unreadable := c.moveToUnreadable[id]
		p := studio.MoveProvider{ID: id, Available: !unreadable, Models: []studio.MoveModel{}}
		if !unreadable {
			p.Models = append(p.Models, moveToModels[id]...)
		}
		choices.Providers = append(choices.Providers, p)
	}
	return reply(studio.ChangeReply{MoveChoices: choices})
}

func moveToModel(req studio.ActionRequest) (studio.MoveModel, string) {
	i := slices.IndexFunc(moveToModels[req.Provider], func(m studio.MoveModel) bool { return m.ID == req.Model })
	if i < 0 {
		return studio.MoveModel{}, "BB does not list " + req.Model + " for " + req.Provider + ". Nothing was asked."
	}
	m := moveToModels[req.Provider][i]
	if req.Reasoning == "" && len(m.Efforts) > 0 {
		return m, "Pick an effort for " + req.Model + ". Nothing was asked."
	}
	if req.Reasoning != "" && !slices.Contains(m.Efforts, req.Reasoning) {
		return m, req.Model + " does not offer effort " + req.Reasoning + ". Nothing was asked."
	}
	return m, ""
}

func (c *Core) prepareMoveTo(key string, req studio.ActionRequest) ([]byte, error) {
	if req.Action == "move_to_options" {
		return c.moveToOptions(key)
	}
	loop, out, err := c.moveToLoop(key)
	if loop == nil {
		return out, err
	}
	if loop.Provider == req.Provider {
		return refused("refused", "The loop is already on "+req.Provider+". Pick another provider, or use Move to… for a route on this one. Nothing was asked.", false)
	}
	if _, unreadable := c.moveToUnreadable[req.Provider]; unreadable {
		return refused("refused", "BB's list of "+req.Provider+" models cannot be read now. Nothing was asked.", false)
	}
	if _, why := moveToModel(req); why != "" {
		return refused("refused", why, false)
	}
	if p := loop.PersonMoves; p != nil && p.Used >= p.Max {
		return refused("refused", "The route move-"+req.Provider+"-example starts a new BB thread and this loop has started its maximum by a person's move; a person renews that in Looptender Studio; nothing moved. Nothing was asked.", false)
	}
	route := "move-" + req.Provider + "-example"
	effort := req.Reasoning
	if effort == "" {
		effort = "the model's default"
	}
	lines := [][]studio.TextPart{
		{{T: "Adds the route " + route + ": a new BB thread on " + req.Provider + ", model " + req.Model + ", effort " + effort + ", permission mode " + req.PermissionMode + ", quota group example-" + req.Provider + "."}},
		{{T: "Automatic handoff settings are unchanged. If this loop already hands off on its own, it may later hand off to this route too, within its limit on threads it starts by itself."}},
		{{T: "Moves from " + c.moveCurrent(key) + " to " + route + " on the loop's next check, at most once."}},
		{{T: "Starts the new thread in the same BB project and environment as the thread it continues. Its first message is the loop's handoff brief, written by Looptender; nobody types anything."}},
		{{T: personThreadsLine(loop) + " It still waits at least an hour after the last new thread, and an unknown outcome holds the loop for you and is never retried."}},
		{{T: "The thread it leaves is not stopped, archived or messaged. Its lanes move to the new thread, and the new thread owns the loop."}},
	}
	replaces := ""
	if w := loop.MoveWaiting; w != nil {
		replaces = w.Route
		lines = append(lines, []studio.TextPart{{T: "Replaces the move to " + w.Route + " already waiting."}})
	}
	lines = append(lines,
		[]studio.TextPart{{T: "Dropped if stop, pause or a hold comes first, or if it waits more than 30 minutes."}},
		[]studio.TextPart{{T: "Switch-back rules are unchanged; the loop may return to a more preferred route."}},
	)
	now := c.now().UTC()
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	pinned := req
	c.pending[token] = pending{key: key, action: "move_to", route: route, replaces: replaces, revision: c.revisions[key], expires: now.Add(2 * time.Minute), moveTo: &pinned}
	return reply(studio.ChangeReply{Preview: &studio.Preview{
		Action:    "move_to",
		Key:       key,
		Title:     "Move " + loop.InternalName + " to " + req.Provider + "?",
		Lines:     lines,
		Confirm:   "Move",
		Form:      token,
		ExpiresAt: now.Add(2 * time.Minute),
	}})
}

func (c *Core) confirmMoveTo(key string, req studio.ActionRequest, p pending) ([]byte, error) {
	if p.key != key || p.action != "move_to" || p.moveTo == nil || *p.moveTo != req || c.now().After(p.expires) {
		return refused("review_again", "This review expired, was already used, or belongs to another page. Review again; nothing was asked.", true)
	}
	loop, out, err := c.moveToLoop(key)
	if loop == nil {
		return out, err
	}
	waiting := ""
	if loop.MoveWaiting != nil {
		waiting = loop.MoveWaiting.Route
	}
	if c.revisions[key] != p.revision || waiting != p.replaces {
		return refused("review_again", "The loop's route or the move already waiting changed since this review. Review again; nothing was asked.", true)
	}
	c.revisions[key]++
	if !slices.ContainsFunc(loop.MoveTo, func(t studio.MoveTarget) bool { return t.ID == p.route }) {
		loop.MoveTo = append(loop.MoveTo, studio.MoveTarget{ID: p.route, Mode: "new_thread"})
	}
	loop.MoveWaiting = &studio.MoveWaiting{Route: p.route, From: c.moveCurrent(key), RequestedAt: c.now().UTC(), Text: moveWaitsText}
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: loop.InternalName + " moves to a new BB thread on " + req.Provider + " on its next check."}})
}

func (c *Core) SetMoveToUnreadable(provider string, unreadable bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if unreadable {
		c.moveToUnreadable[provider] = struct{}{}
	} else {
		delete(c.moveToUnreadable, provider)
	}
}

func personThreadsLine(loop *studio.Loop) string {
	used, max := 0, 3
	if p := loop.PersonMoves; p != nil {
		used, max = p.Used, p.Max
	}
	return "A person's move does not count toward the 3 threads this loop may start by itself. It counts toward its own limit of " + strconv.Itoa(max) + " threads started by a person's move (" + strconv.Itoa(used) + " used), which only a person renews in Studio."
}

func (c *Core) prepareRenew(key string) ([]byte, error) {
	i := c.loopIndex(key)
	if i < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	if !c.person || c.changes != "all" {
		return refused("refused", "Only a person's local Studio session can renew the threads a person's move may start. Nothing was asked.", false)
	}
	loop := &c.loops[i]
	p := loop.PersonMoves
	if p == nil {
		return refused("refused", "This loop has no count of threads started by a person's move. Nothing was asked.", false)
	}
	first := "Sets the count of threads started by a person's move back to 0 of " + strconv.Itoa(p.Max) + "; " + strconv.Itoa(p.Used) + " are used now."
	if p.Unreadable {
		first = "The count of threads started by a person's move cannot be read, so moves that start a new BB thread are refused. Renewing replaces it with 0 of " + strconv.Itoa(p.Max) + "."
	}
	now := c.now().UTC()
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = pending{key: key, action: "renew_person_moves", revision: c.revisions[key], expires: now.Add(2 * time.Minute)}
	return reply(studio.ChangeReply{Preview: &studio.Preview{
		Action: "renew_person_moves",
		Key:    key,
		Title:  "Renew person moves for " + loop.InternalName + "?",
		Lines: [][]studio.TextPart{
			{{T: first}},
			{{T: "Each later move is still reviewed by you, waits at least an hour after the last new thread, and holds the loop for you on an unknown outcome."}},
			{{T: "Threads the loop starts by itself are counted apart and are not changed."}},
		},
		Confirm:   "Renew",
		Form:      token,
		ExpiresAt: now.Add(2 * time.Minute),
	}})
}

func (c *Core) confirmRenew(key string, p pending) ([]byte, error) {
	if p.key != key || p.action != "renew_person_moves" || c.now().After(p.expires) {
		return refused("review_again", "This review expired, was already used, or belongs to another page. Review again; nothing was asked.", true)
	}
	if !c.person || c.changes != "all" {
		return refused("refused", "Only a person's local Studio session can renew the threads a person's move may start. Nothing was asked.", false)
	}
	i := c.loopIndex(key)
	if i < 0 || c.loops[i].PersonMoves == nil {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	if c.revisions[key] != p.revision {
		return refused("review_again", "The count changed since this review. Review again; nothing was asked.", true)
	}
	c.revisions[key]++
	loop := &c.loops[i]
	loop.PersonMoves = &studio.PersonMoves{Used: 0, Max: loop.PersonMoves.Max, Renewals: loop.PersonMoves.Renewals + 1}
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: loop.InternalName + " may start " + strconv.Itoa(loop.PersonMoves.Max) + " more threads by a person's move."}})
}

func (c *Core) SetPersonMoves(key string, used int, unreadable bool) error {
	c.mu.Lock()
	i := c.loopIndex(key)
	if i < 0 || c.loops[i].PersonMoves == nil {
		c.mu.Unlock()
		return errors.New("no such loop")
	}
	c.loops[i].PersonMoves = &studio.PersonMoves{Used: used, Max: c.loops[i].PersonMoves.Max, Unreadable: unreadable}
	c.revisions[key]++
	c.mu.Unlock()
	c.broadcast()
	return nil
}
