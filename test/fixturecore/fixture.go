package fixturecore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const Build = "v0.5.0-fixture"

type Refusal struct {
	Status int
	Text   string
}

func (r *Refusal) Error() string { return r.Text }

type pending struct {
	key      string
	action   string
	revision int
	expires  time.Time
}

type Core struct {
	mu          sync.Mutex
	now         func() time.Time
	person      bool
	form        string
	nextForm    int
	loops       []studio.Loop
	needs       []studio.Need
	accounts    []studio.Account
	lanes       map[string][]fixtureLane
	revisions   map[string]int
	pending     map[string]pending
	subscribers map[chan json.RawMessage]struct{}
}

func New(now func() time.Time) *Core {
	if now == nil {
		now = time.Now
	}
	c := &Core{now: now, subscribers: map[chan json.RawMessage]struct{}{}}
	c.Reset()
	return c
}

func at(t time.Time) *time.Time { return &t }

func pct(p float64) *float64 { return &p }

func yes(b bool) *bool { return &b }

func projected(perHour float64, exhausts time.Time, beforeReset bool) *studio.Burn {
	return &studio.Burn{State: "projected", PercentPerHour: pct(perHour), ExhaustsAt: at(exhausts), BeforeReset: yes(beforeReset)}
}

func (c *Core) Reset() {
	c.mu.Lock()
	now := c.now().UTC().Truncate(time.Second)
	c.person = true
	c.form = "form-session-1"
	c.revisions = map[string]int{}
	c.pending = map[string]pending{}
	c.accounts = []studio.Account{
		{
			ID: "acct-1", Label: "claude-a", Provider: "claude-code", ProviderName: "Claude Code", State: "reported", Freshness: "fresh",
			ObservedAt: at(now.Add(-time.Minute)),
			Loops:      []string{"example-api", "example-docs"},
			Warning:    "2 loops share this account and its weekly window runs out before it resets.",
			Windows: []studio.Window{
				{Name: "5h", Kind: "five_hour", UsedPercent: pct(64), ResetsAt: at(now.Add(2 * time.Hour)), Burn: projected(9, now.Add(4*time.Hour), false)},
				{Name: "week", Kind: "weekly", UsedPercent: pct(38), ResetsAt: at(now.Add(72 * time.Hour)), Burn: projected(1.2, now.Add(52*time.Hour), true)},
			},
		},
		{
			ID: "acct-2", Label: "claude-b", Provider: "claude-code", ProviderName: "Claude Code", State: "reported", Freshness: "fresh",
			ObservedAt: at(now.Add(-time.Minute)),
			Loops:      []string{"example-site", "example-held"},
			Windows: []studio.Window{
				{Name: "5h", Kind: "five_hour", UsedPercent: pct(3), ResetsAt: at(now.Add(4 * time.Hour)), Burn: &studio.Burn{State: "stable"}},
				{Name: "week", Kind: "weekly", UsedPercent: pct(10), ResetsAt: at(now.Add(120 * time.Hour)), Burn: &studio.Burn{State: "stable"}},
			},
		},
		{
			ID: "acct-3", Label: "codex-a", Provider: "codex", ProviderName: "Codex", State: "reported", Freshness: "fresh",
			ObservedAt: at(now.Add(-2 * time.Minute)),
			Loops:      []string{"example-batch"},
			Windows: []studio.Window{
				{Name: "5h", Kind: "five_hour", UsedPercent: pct(12), ResetsAt: at(now.Add(3 * time.Hour)), Burn: projected(2.5, now.Add(35*time.Hour), false)},
				{Name: "week", Kind: "weekly", UsedPercent: pct(51), ResetsAt: at(now.Add(96 * time.Hour)), Burn: &studio.Burn{State: "not_enough_readings"}},
			},
		},
		{
			ID: "acct-5", Label: "antigravity-a", Provider: "antigravity", ProviderName: "Antigravity", State: "unavailable",
			Text:    "Antigravity runs only as a standalone first route; no usage reader yet.",
			Windows: []studio.Window{}, Loops: []string{},
		},
		{
			ID: "acct-4", Label: "Grok Build", Provider: "cursor", ProviderName: "Grok Build", State: "unavailable",
			Text:    "No usage reader for this provider yet.",
			Windows: []studio.Window{}, Loops: []string{},
		},
	}
	noLanes := studio.LanesPart{Availability: "none", Items: []studio.Lane{}, Usage: "not_reported"}
	c.loops = []studio.Loop{
		{
			Key: "k-api", Name: "example-api", State: "supervising", Phrase: "Supervising", Reason: "Checked and working.",
			Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-opus-5-5", CheckedAt: at(now.Add(-time.Minute)), Supervisor: "answering",
			Can: []string{"pause", "stop"}, Sends: &studio.Sends{Used: 59, Max: 200}, Account: "claude-a",
			UsageBurn: "At this rate the weekly window is used up in about 2 d, before it resets.",
			Lanes: studio.LanesPart{Availability: "available", Usage: "not_reported", Items: []studio.Lane{
				{Number: 1, State: "working", Phrase: "Working", Title: "docs page"},
				{Number: 2, State: "waiting", Phrase: "Waiting", Title: "usage reading", Reason: "Its conversation is waiting for an answer."},
				{Number: 3, State: "failed", Phrase: "Failed", Title: "review", Reason: "Its conversation reported an error at the loop's last check."},
			}},
		},
		{
			Key: "k-docs", Name: "example-docs", State: "supervising", Phrase: "Supervising", Reason: "Checked and working.",
			Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-sonnet-5-5", CheckedAt: at(now.Add(-4 * time.Minute)), Supervisor: "answering",
			Can: []string{"pause", "stop"}, Sends: &studio.Sends{Used: 186, Max: 200}, Account: "claude-a",
			Lanes: noLanes,
		},
		{
			Key: "k-site", Name: "example-site", State: "waiting_for_you", Phrase: "Waiting for you", Reason: "Its own thread asked for a person.",
			NeedsYou: true, Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-opus-5-5", CheckedAt: at(now.Add(-2 * time.Minute)), Supervisor: "not_asked",
			Can: []string{"resume", "stop"}, Sends: &studio.Sends{Used: 141, Max: 200}, Account: "claude-b",
			Lanes: noLanes,
		},
		{
			Key: "k-held", Name: "example-held", State: "waiting_for_you", Phrase: "Waiting for you", Reason: "Held by a person.",
			NeedsYou: true, Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-sonnet-5-5", CheckedAt: at(now.Add(-3 * time.Minute)), Supervisor: "not_asked",
			Can: []string{"resume", "stop"}, Account: "claude-b",
			Lanes: noLanes,
		},
		{
			Key: "k-batch", Name: "example-batch", State: "waiting_on_limit", Phrase: "Waiting on a limit", Reason: "The provider reported a rate limit; the next try is scheduled.",
			Provider: "codex", ProviderName: "Codex", CheckedAt: at(now.Add(-6 * time.Minute)), Supervisor: "answering",
			Can: []string{"pause", "stop"}, Sends: &studio.Sends{Used: 12, Max: 100}, Account: "codex-a",
			Lanes: studio.LanesPart{Availability: "partial", Usage: "not_reported", Omitted: 2, Items: []studio.Lane{
				{Number: 1, State: "working", Phrase: "Working", Title: "nightly report"},
			}},
		},
		{
			Key: "k-paused", Name: "example-paused", State: "paused", Phrase: "Paused", Reason: "Paused by a person.",
			Provider: "antigravity", ProviderName: "Antigravity", CheckedAt: at(now.Add(-26 * time.Hour)), Supervisor: "answering",
			Can: []string{"resume", "stop"},
			Lanes: studio.LanesPart{Availability: "stale", Usage: "not_reported", Items: []studio.Lane{
				{Number: 1, State: "failed", Phrase: "Had failed", Title: "migrate the settings page", Reason: "Reported an error at the last check before this loop was held. It may have finished since."},
				{Number: 2, State: "failed", Phrase: "Had failed", Title: "flaky test triage", Reason: "Reported an error at the last check before this loop was held. It may have finished since."},
				{Number: 3, State: "working", Phrase: "Was working", Reason: "Recorded at the last check before this loop was held. It may have finished since."},
			}},
		},
		{
			Key: "k-old", Name: "example-old", State: "off", Phrase: "Off", Reason: "Turned off by a person.",
			Provider: "claude-code", ProviderName: "Claude Code", CheckedAt: at(now.Add(-9 * 24 * time.Hour)), Supervisor: "none_recorded",
			Can: []string{}, Inactive: true, Lanes: noLanes,
		},
		{
			Key: "k-2025", Name: "example-archive", State: "archived", Phrase: "Archived", Reason: "Archived after its goal finished.",
			Supervisor: "none_recorded", Can: []string{}, Archived: true, Lanes: noLanes,
		},
	}
	c.needs = []studio.Need{
		{Key: "k-site", Loop: "example-site", Kind: "waiting", Waiting: "asked", By: "agent", Reason: "Its own thread asked for a person.", Since: at(now.Add(-41 * time.Hour)), Actions: []string{"resume", "stop"}},
		{Key: "k-held", Loop: "example-held", Kind: "waiting", Waiting: "held", By: "person", Reason: "Held by a person.", Since: at(now.Add(-10 * time.Minute)), Actions: []string{"resume", "stop"}},
	}
	c.lanes = fixtureLanes(now)
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) snapshotLocked() studio.Snapshot {
	s := studio.Snapshot{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        c.now().UTC().Truncate(time.Second),
		Complete:      true,
		Build:         Build,
		NeedsYou:      slices.Clone(c.needs),
		Loops:         slices.Clone(c.loops),
		Accounts:      studio.AccountsPart{State: "available", Complete: true, Items: slices.Clone(c.accounts)},
		Work:          c.workLocked(),
	}
	for _, l := range c.loops {
		switch {
		case l.Archived:
			s.Summary.Archived++
		case l.Inactive:
			s.Summary.Inactive++
		default:
			s.Summary.Loops++
			s.Summary.Lanes += len(l.Lanes.Items)
			if l.State == "supervising" {
				s.Summary.Working++
			}
			if l.State == "waiting_on_limit" {
				s.Summary.AtLimit++
			}
		}
	}
	s.Summary.NeedsYou = len(c.needs)
	return s
}

func (c *Core) Info(_ context.Context, _ string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return json.Marshal(studio.Info{SchemaVersion: studio.SchemaVersion, Build: Build, Changes: "controls", Person: c.person, Presence: false, Form: c.form})
}

func (c *Core) Snapshot(_ context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return json.Marshal(c.snapshotLocked())
}

func (c *Core) Subscribe(ctx context.Context) (<-chan json.RawMessage, error) {
	ch := make(chan json.RawMessage, 1)
	c.mu.Lock()
	c.subscribers[ch] = struct{}{}
	c.mu.Unlock()
	go func() {
		<-ctx.Done()
		c.mu.Lock()
		delete(c.subscribers, ch)
		c.mu.Unlock()
		close(ch)
	}()
	return ch, nil
}

func (c *Core) broadcast() {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, err := json.Marshal(c.snapshotLocked())
	if err != nil {
		return
	}
	for ch := range c.subscribers {
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- raw:
		default:
		}
	}
}

func (c *Core) loopIndex(key string) int {
	return slices.IndexFunc(c.loops, func(l studio.Loop) bool { return l.Key == key })
}

func parseAction(body json.RawMessage) (string, error) {
	var req studio.ActionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return "", &Refusal{Status: http.StatusBadRequest, Text: "The body is not an action."}
	}
	switch req.Action {
	case "pause", "stop", "resume":
		return req.Action, nil
	}
	return "", &Refusal{Status: http.StatusBadRequest, Text: "Unknown action."}
}

func reply(r studio.ChangeReply) (json.RawMessage, error) {
	r.SchemaVersion = studio.SchemaVersion
	return json.Marshal(r)
}

func refused(outcome, text string, retry bool) (json.RawMessage, error) {
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: outcome, Text: text, Retry: retry}})
}

var verbs = map[string]string{"pause": "Pause", "stop": "Stop", "resume": "Resume"}

func (c *Core) Prepare(_ context.Context, _ string, key string, body json.RawMessage, form string) (json.RawMessage, error) {
	action, err := parseAction(body)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	i := c.loopIndex(key)
	if i < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	loop := c.loops[i]
	if !slices.Contains(loop.Can, action) {
		return refused("refused", "That change is not available for "+loop.Name+" now.", false)
	}
	if action == "resume" && !c.person {
		return refused("refused", "Resume needs a person's session on a panel a person started.", false)
	}
	now := c.now().UTC()
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = pending{key: key, action: action, revision: c.revisions[key], expires: now.Add(2 * time.Minute)}
	lines := [][]studio.TextPart{{{T: "Loop: " + loop.Name}}}
	if action == "resume" {
		lines = append(lines,
			[]studio.TextPart{{T: "Clears: " + loop.Reason}},
			[]studio.TextPart{{T: "Next check by "}, {At: at(now.Add(time.Minute)), F: "clock"}},
		)
	}
	if loop.Sends != nil {
		lines = append(lines, []studio.TextPart{{T: fmt.Sprintf("Sends used: %d of %d", loop.Sends.Used, loop.Sends.Max)}})
	}
	return reply(studio.ChangeReply{Preview: &studio.Preview{
		Action:    action,
		Key:       key,
		Title:     verbs[action] + " " + loop.Name,
		Lines:     lines,
		Confirm:   verbs[action],
		Form:      token,
		ExpiresAt: now.Add(2 * time.Minute),
	}})
}

func (c *Core) Confirm(_ context.Context, _ string, key string, body json.RawMessage, form string) (json.RawMessage, error) {
	action, err := parseAction(body)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	p, ok := c.pending[form]
	delete(c.pending, form)
	if !ok {
		c.mu.Unlock()
		return refused("review_again", "This review was already used or has expired.", true)
	}
	if p.key != key || p.action != action {
		c.mu.Unlock()
		return refused("refused", "This review was for a different change.", false)
	}
	if c.now().After(p.expires) {
		c.mu.Unlock()
		return refused("review_again", "This review has expired.", true)
	}
	if c.revisions[key] != p.revision {
		c.mu.Unlock()
		return refused("review_again", "The loop changed since this review.", true)
	}
	if action == "resume" && !c.person {
		c.mu.Unlock()
		return refused("refused", "Resume needs a person's session on a panel a person started.", false)
	}
	i := c.loopIndex(key)
	loop := &c.loops[i]
	c.revisions[key]++
	text := ""
	switch action {
	case "resume":
		loop.State, loop.Phrase, loop.Reason, loop.NeedsYou = "supervising", "Supervising", "Resumed by a person.", false
		loop.Can = []string{"pause", "stop"}
		text = "Resumed " + loop.Name + "."
	case "pause":
		loop.State, loop.Phrase, loop.Reason = "paused", "Paused", "Paused by a person."
		loop.Can = []string{"resume", "stop"}
		text = "Paused " + loop.Name + "."
	case "stop":
		loop.State, loop.Phrase, loop.Reason, loop.NeedsYou = "stopped", "Stopped", "Stopped by a person.", false
		loop.Can = []string{"resume"}
		text = "Stopped " + loop.Name + "."
	}
	if !loop.NeedsYou {
		c.needs = slices.DeleteFunc(c.needs, func(n studio.Need) bool { return n.Key == key })
	}
	c.mu.Unlock()
	c.broadcast()
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: text}})
}

func (c *Core) SetPerson(person bool) {
	c.mu.Lock()
	c.person = person
	c.mu.Unlock()
}

func (c *Core) Touch(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loopIndex(key) < 0 {
		return errors.New("no such loop")
	}
	c.revisions[key]++
	return nil
}

func (c *Core) Advance() {
	c.mu.Lock()
	for i := range c.accounts {
		for j := range c.accounts[i].Windows {
			w := &c.accounts[i].Windows[j]
			if w.UsedPercent != nil && w.Burn != nil && w.Burn.State == "projected" {
				next := min(100, *w.UsedPercent+*w.Burn.PercentPerHour/2)
				w.UsedPercent = &next
			}
		}
		if c.accounts[i].ObservedAt != nil {
			c.accounts[i].ObservedAt = at(c.now().UTC().Truncate(time.Second))
		}
	}
	c.mu.Unlock()
	c.broadcast()
}
