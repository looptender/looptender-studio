package fixturecore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type AwayCounts struct {
	NeedsYou int   `json:"needsYou"`
	Decided  int   `json:"decided"`
	Failed   int   `json:"failed"`
	Sends    int64 `json:"sends"`
	SendsCap int64 `json:"sendsCap"`
	Checks   int   `json:"checks"`
	Lanes    int   `json:"lanes"`

	Questions   int `json:"questions,omitempty"`
	Delegated   int `json:"delegated,omitempty"`
	AfterReturn int `json:"afterReturn,omitempty"`
}

type AwayLevelChange struct {
	At         time.Time `json:"at"`
	From       string    `json:"from"`
	To         string    `json:"to"`
	By         string    `json:"by"`
	FromExtras []string  `json:"fromExtras,omitempty"`
	ToExtras   []string  `json:"toExtras,omitempty"`
}

type AwayQuestion struct {
	Question string    `json:"question"`
	Loop     string    `json:"loop"`
	At       time.Time `json:"at"`
	Bytes    int       `json:"bytes"`
	Text     string    `json:"text,omitempty"`
	Withheld string    `json:"withheld,omitempty"`
}

type AwayNeed struct {
	Loop  string    `json:"loop"`
	Key   string    `json:"key"`
	Kind  string    `json:"kind"`
	Since time.Time `json:"since,omitzero"`
}

type AwayControl struct {
	Loop   string    `json:"loop"`
	At     time.Time `json:"at"`
	Action string    `json:"action"`
}

type AwayFailure struct {
	Loop   string    `json:"loop"`
	At     time.Time `json:"at"`
	Kind   string    `json:"kind"`
	Detail string    `json:"detail,omitempty"`
}

type AwayLane struct {
	Loop      string    `json:"loop"`
	ID        string    `json:"id"`
	State     string    `json:"state"`
	Outcome   string    `json:"outcome,omitempty"`
	SpawnedAt time.Time `json:"spawnedAt"`
	SettledAt time.Time `json:"settledAt,omitzero"`
}

type AwayDecision struct {
	Loop string    `json:"loop"`
	File string    `json:"file"`
	At   time.Time `json:"at"`
	By   string    `json:"by"`

	Away        string `json:"away,omitempty"`
	AfterReturn bool   `json:"afterReturn,omitempty"`
}

type AwaySends struct {
	Loop string `json:"loop"`
	Sent int64  `json:"sent"`
	Used int64  `json:"used"`
	Cap  int64  `json:"cap,omitempty"`
}

type AwaySummary struct {
	ID        string         `json:"id"`
	Level     string         `json:"level"`
	Extras    []string       `json:"extras,omitempty"`
	Device    string         `json:"device,omitempty"`
	Scope     []string       `json:"scope"`
	Since     time.Time      `json:"since"`
	Until     time.Time      `json:"until,omitzero"`
	EndedAt   time.Time      `json:"endedAt,omitzero"`
	EndedBy   string         `json:"endedBy,omitempty"`
	Ongoing   bool           `json:"ongoing"`
	BuiltAt   time.Time      `json:"builtAt"`
	AllClear  bool           `json:"allClear"`
	Loops     int            `json:"loops"`
	Counts    AwayCounts     `json:"counts"`
	NeedsYou  []AwayNeed     `json:"needsYou"`
	Approvals int            `json:"approvals"`
	Controls  []AwayControl  `json:"controls"`
	Failures  []AwayFailure  `json:"failures"`
	Lanes     []AwayLane     `json:"lanes"`
	Decisions []AwayDecision `json:"decisions"`
	Sends     []AwaySends    `json:"sends"`
	Unread    []string       `json:"unread"`
	Truncated bool           `json:"truncated,omitempty"`

	Questions []AwayQuestion `json:"questions,omitempty"`

	LevelChanges []AwayLevelChange `json:"levelChanges,omitempty"`

	ForwardsFailed  int       `json:"forwardsFailed,omitempty"`
	ForwardFailedAt time.Time `json:"forwardFailedAt,omitzero"`
	ForwardsFolded  int       `json:"forwardsFolded,omitempty"`

	PermissionNotices        []AwayPermissionNotice `json:"permissionNotices,omitempty"`
	PermissionNoticesOmitted int                    `json:"permissionNoticesOmitted,omitempty"`
}

type AwayPermissionNotice struct {
	Loop    string    `json:"loop,omitempty"`
	State   string    `json:"state"`
	Tries   int       `json:"tries,omitempty"`
	Prompts int       `json:"prompts,omitempty"`
	LastAt  time.Time `json:"lastAt,omitzero"`
	RetryAt time.Time `json:"retryAt,omitzero"`
}

type AwayLevel struct {
	Level     string `json:"level"`
	Available bool   `json:"available"`
	MaxHours  int    `json:"maxHours,omitempty"`
}

type AwayDoc struct {
	SchemaVersion int              `json:"schemaVersion"`
	ReadAt        time.Time        `json:"readAt"`
	State         studio.AwayState `json:"state"`
	CanStart      bool             `json:"canStart"`
	Levels        []AwayLevel      `json:"levels"`
	Projects      []string         `json:"projects"`
	DefaultScope  string           `json:"defaultScope,omitempty"`
	Summary       *AwaySummary     `json:"summary,omitempty"`
	Digests       []AwayDigest     `json:"digests,omitempty"`
}

type AwayDigest struct {
	At       time.Time `json:"at"`
	N        int       `json:"n"`
	NeedsYou int       `json:"needsYou"`
	Decided  int       `json:"decided"`
	Failed   int       `json:"failed"`
	Held     int       `json:"held"`
	Accepted bool      `json:"accepted"`
}

type AwayActionRequest struct {
	Action      string    `json:"action"`
	Level       string    `json:"level,omitempty"`
	ForMinutes  int       `json:"forMinutes,omitempty"`
	Until       time.Time `json:"until,omitzero"`
	Scope       []string  `json:"scope,omitempty"`
	DigestEvery string    `json:"digestEvery,omitempty"`
}

type pendingAway struct {
	req     AwayActionRequest
	expires time.Time
}

const awayFixtureID = "aw-7f3c"

const awayWithheld = "withheld"

var errAwayState = errors.New("state must be none, away, away-clear, away-unnoticed, away-no-summary, back, back-no-summary, away-routine, away-extended, away-notices, back-routine, back-lowered, back-extended, back-telegram, back-notices, clear, clear-unread, quiet-only or unreadable")

var awayLevelNames = map[string]string{"quiet": "Quiet", "routine": "Routine"}

var awayLevelLines = map[string]string{
	"quiet":   "Quiet: agents in scope are told you are away with their next wake. You hand over no decisions, and no permission, route, control or hold changes.",
	"routine": "Routine: agents in scope are told with their next wake. You hand over the decisions the project's own rules already let the coordinator take. No permission, route, control or hold changes.",
}

var awayDigestWords = map[string]string{"off": "No digests while away.", "1h": "A digest every hour", "2h": "A digest every 2 hours", "4h": "A digest every 4 hours", "8h": "A digest every 8 hours"}

func (c *Core) awayProjectsLocked() []string {
	var out []string
	for _, l := range c.loops {
		if l.Project != "" && !l.Archived && !slices.Contains(out, l.Project) {
			out = append(out, l.Project)
		}
	}
	sort.Strings(out)
	return out
}

func (c *Core) awaySnapshotLocked() *studio.AwayState {
	if c.away == nil {
		return &studio.AwayState{Active: false}
	}
	a := *c.away
	a.Scope = slices.Clone(a.Scope)
	if a.Digest != nil {
		d := *a.Digest
		a.Digest = &d
	}
	return &a
}

func maskedAwaySummary(s *AwaySummary) *AwaySummary {
	if s == nil {
		return nil
	}
	m := *s
	m.Scope = []string{}
	m.Device = ""
	m.Decisions = slices.Clone(s.Decisions)
	for i := range m.Decisions {
		m.Decisions[i].File = awayWithheld
	}
	return &m
}

func awayQuestionsFor(s *AwaySummary, person, identifiers bool) *AwaySummary {
	if s == nil || len(s.Questions) == 0 {
		return s
	}
	out := *s
	out.Questions = slices.Clone(s.Questions)
	for i := range out.Questions {
		q := &out.Questions[i]
		switch {
		case !person:
			q.Text, q.Withheld = "", "person_only"
		case !identifiers:
			q.Text, q.Withheld = "", "identifiers_off"
		}
	}
	return &out
}

func (c *Core) awayLevelAvailable(level string) bool {
	return level == "quiet" || (level == "routine" && !c.awayQuietOnly)
}

func (c *Core) Away(_ context.Context, identifiers bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	doc := AwayDoc{SchemaVersion: studio.SchemaVersion, ReadAt: c.now().UTC().Truncate(time.Second), State: *c.awaySnapshotLocked(), CanStart: c.person && c.changes == "all",
		Levels:   []AwayLevel{{Level: "quiet", Available: true, MaxHours: 72}, {Level: "routine", Available: c.awayLevelAvailable("routine"), MaxHours: 72}, {Level: "extended", MaxHours: 24}, {Level: "unleashed", MaxHours: 8}},
		Projects: []string{}, Summary: awayQuestionsFor(c.awaySummary, c.person, identifiers), Digests: slices.Clone(c.awayDigests)}
	if identifiers || doc.CanStart {
		if p := c.awayProjectsLocked(); p != nil {
			doc.Projects, doc.DefaultScope = p, "project:example-api"
		}
	}
	if c.awayNoSummary {
		doc.Summary = nil
	}
	if doc.Summary != nil {
		summary := *doc.Summary
		summary.Device = c.deviceLocked()
		doc.Summary = &summary
	}
	if !identifiers {
		doc.State.Scope = nil
		doc.Summary = maskedAwaySummary(doc.Summary)
	}
	return json.Marshal(doc)
}

func decodeAwayRequest(body json.RawMessage) (AwayActionRequest, error) {
	var req AwayActionRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	bad := &Refusal{Status: http.StatusBadRequest, Text: "The away request is not valid."}
	if err := dec.Decode(&req); err != nil || (req.Action != "start" && req.Action != "end") {
		return req, bad
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return req, bad
	}
	if _, sent := fields["digestEvery"]; sent && req.DigestEvery == "" {
		return req, bad
	}
	if req.Action == "end" && (req.Level != "" || req.ForMinutes != 0 || !req.Until.IsZero() || req.Scope != nil || req.DigestEvery != "") {
		return req, bad
	}
	return req, nil
}

func (c *Core) PrepareAway(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	req, err := decodeAwayRequest(body)
	if err != nil {
		return nil, err
	}
	now := c.now().UTC().Truncate(time.Second)
	var title, confirm string
	var lines [][]studio.TextPart
	switch req.Action {
	case "start":
		if !c.person {
			return refused("refused", "Going away is a person's step: start it from your own Studio session on this device. Nothing was changed.", false)
		}
		if !c.awayLevelAvailable(req.Level) {
			return refused("refused", "That level is not available. Nothing was changed.", false)
		}
		if len(req.Scope) != 1 || !slices.Contains(c.awayProjectsLocked(), trimScope(req.Scope[0])) {
			return refused("refused", "No registered loop matches that scope. Nothing was changed.", false)
		}
		if req.DigestEvery != "" && awayDigestWords[req.DigestEvery] == "" {
			return refused("refused", "Digests can be off or every 1, 2, 4 or 8 hours. Nothing was changed.", false)
		}
		end := "until you're back (at most 24 hours)"
		switch {
		case req.ForMinutes != 0 && !req.Until.IsZero():
			return refused("refused", "Choose a length or an end time, not both. Nothing was changed.", false)
		case req.ForMinutes != 0:
			if req.ForMinutes < 5 || req.ForMinutes > 72*60 {
				return refused("refused", "You may be away for 5 minutes to 72 hours. Nothing was changed.", false)
			}
			end = "until " + now.Add(time.Duration(req.ForMinutes)*time.Minute).Local().Format("15:04")
		case !req.Until.IsZero():
			if !req.Until.After(now) || req.Until.Sub(now) > 72*time.Hour {
				return refused("refused", "The end must be in the next 72 hours. Nothing was changed.", false)
			}
			end = "until " + req.Until.Local().Format("Mon 15:04")
		}
		verb := "Go away"
		if c.away != nil && c.away.Active {
			verb = "Stay away"
		}
		title = fmt.Sprintf("%s · %s · %s", verb, awayLevelNames[req.Level], trimScope(req.Scope[0]))
		confirm = "Start away"
		lines = [][]studio.TextPart{
			{{T: "Away from " + trimScope(req.Scope[0]) + " " + end + "."}},
			{{T: awayLevelLines[req.Level]}},
			{{T: awayDigestLine(req)}},
			{{T: "A notice goes to BB push: “Away mode started (" + awayLevelNames[req.Level] + "), " + end + "”. It names no project or loop."}},
		}
	case "end":
		if c.away == nil || !c.away.Active {
			return refused("unchanged", "You are not away. Nothing was changed.", false)
		}
		title, confirm = "I'm back", "End away mode"
		lines = [][]studio.TextPart{{{T: "Ends away mode now and shows the summary."}}}
	}
	c.nextForm++
	token := fmt.Sprintf("away-form-%d", c.nextForm)
	expires := now.Add(2 * time.Minute)
	c.awayForms[token] = pendingAway{req: req, expires: expires}
	return reply(studio.ChangeReply{Preview: &studio.Preview{Action: req.Action, Key: "away", Title: title, Lines: lines, Confirm: confirm, Form: token, ExpiresAt: expires}})
}

func awayDigestEveryOf(req AwayActionRequest) string {
	if req.DigestEvery == "" {
		return "2h"
	}
	return req.DigestEvery
}

func awayDigestLine(req AwayActionRequest) string {
	every := awayDigestEveryOf(req)
	if every == "off" {
		return awayDigestWords[every]
	}
	return awayDigestWords[every] + ", at most 12, counts only."
}

func sameAwayRequest(a, b AwayActionRequest) bool {
	return a.Action == b.Action && a.Level == b.Level && a.ForMinutes == b.ForMinutes && a.Until.Equal(b.Until) && slices.Equal(a.Scope, b.Scope) && a.DigestEvery == b.DigestEvery
}

func trimScope(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == ':' {
			return s[i+1:]
		}
	}
	return s
}

func (c *Core) ConfirmAway(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	req, err := decodeAwayRequest(body)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	p, ok := c.awayForms[form]
	delete(c.awayForms, form)
	now := c.now().UTC().Truncate(time.Second)
	if !ok || !sameAwayRequest(p.req, req) || !now.Before(p.expires) {
		c.mu.Unlock()
		return refused("review_again", "This review expired, was already used, or does not match. Review again; nothing was changed.", true)
	}
	var text string
	switch req.Action {
	case "start":
		if !c.person {
			c.mu.Unlock()
			return refused("refused", "Going away is a person's step. Nothing was changed.", false)
		}
		a := &studio.AwayState{Active: true, ID: awayFixtureID, Level: p.req.Level, Scope: slices.Clone(p.req.Scope), Since: now, Ceiling: now.Add(24 * time.Hour), Notice: "accepted",
			Digest: &studio.AwayDigestState{Every: awayDigestEveryOf(p.req)}}
		if c.away != nil && c.away.Active {
			a.ID, a.Since = c.away.ID, c.away.Since
			if c.away.Digest != nil {
				a.Digest.Sent, a.Digest.LastAt, a.Digest.Held = c.away.Digest.Sent, c.away.Digest.LastAt, c.away.Digest.Held
			}
		} else {
			c.awayDigests = nil
		}
		switch {
		case p.req.ForMinutes > 0:
			a.Until = now.Add(time.Duration(p.req.ForMinutes) * time.Minute)
			a.Ceiling = a.Until
		case !p.req.Until.IsZero():
			a.Until, a.Ceiling = p.req.Until.UTC(), p.req.Until.UTC()
		}
		c.away = a
		c.awaySummary = fixtureAwaySummary("away", a, now)
		text = "Away mode is on at " + awayLevelNames[a.Level] + ". BB push accepted the notice, which does not prove it reached you."
	case "end":
		if c.away == nil || !c.away.Active {
			c.mu.Unlock()
			return refused("unchanged", "You were not away. Nothing was changed.", false)
		}
		ended := *c.away
		ended.Active, ended.EndedAt, ended.EndedBy = false, now, "person"
		if !c.person {
			ended.EndedBy = "agent_lowered"
		}
		c.away = &ended
		kind := "back"
		if c.awayEndClear {
			kind = "clear"
		}
		if ended.Level == "routine" {
			kind = "back-routine"
		}
		c.awaySummary = fixtureAwaySummary(kind, &ended, now)
		text = "Away mode ended. The summary is ready."
	}
	c.mu.Unlock()
	c.broadcast()
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: text}})
}

var awayFixtureExtras = []string{"answer-coordinators", "deploy-on-merge", "publish-seen-drafts"}

func awayFixtureKind(state string) string {
	switch state {
	case "back-lowered", "back-extended", "back-telegram", "back-notices":
		return "back"
	}
	return strings.TrimSuffix(state, "-unread")
}

func (c *Core) SetAway(state string) error {
	c.mu.Lock()
	now := c.now().UTC().Truncate(time.Second)
	state, noSummary := strings.CutSuffix(state, "-no-summary")
	if noSummary && state != "away" && state != "back" {
		c.mu.Unlock()
		return errAwayState
	}
	switch state {
	case "", "none", "quiet-only":
		c.away, c.awaySummary, c.awayDigests = nil, nil, nil
	case "away", "away-clear", "away-unnoticed", "away-routine", "away-extended", "away-notices":
		c.awayEndClear = state == "away-clear"
		notice := "accepted"
		if state == "away-unnoticed" {
			notice = "none_accepted"
		}
		since := now.Add(-5 * time.Hour)
		c.away = &studio.AwayState{Active: true, ID: awayFixtureID, Level: "quiet", Scope: []string{"project:example-api"}, Since: since, Until: now.Add(2 * time.Hour), Ceiling: now.Add(2 * time.Hour), Notice: notice,
			Digest: &studio.AwayDigestState{Every: "2h", Sent: 2, LastAt: since.Add(4 * time.Hour), Held: 2}}
		kind := "away"
		if state == "away-routine" {
			c.away.Level, kind = "routine", state
		}
		if state == "away-extended" {
			c.away.Level, c.away.Extras = "extended", slices.Clone(awayFixtureExtras)
		}
		c.awaySummary = fixtureAwaySummary(kind, c.away, now)
		if state == "away-notices" {
			c.awaySummary.withPermissionNotices(fixturePermissionNotices(now), true)
		}
		c.awayDigests = []AwayDigest{{At: since.Add(2 * time.Hour), N: 1, NeedsYou: 1, Decided: 1, Held: 1}, {At: since.Add(4 * time.Hour), N: 2, NeedsYou: 1, Decided: 1, Held: 2, Accepted: true}}
	case "back", "back-routine", "back-lowered", "back-extended", "back-telegram", "back-notices", "clear", "clear-unread":
		since := now.Add(-8 * time.Hour)
		c.away = &studio.AwayState{Active: false, ID: awayFixtureID, Level: "quiet", Scope: []string{"project:example-api"}, Since: since, Ceiling: now.Add(16 * time.Hour), EndedAt: now, EndedBy: "person",
			Digest: &studio.AwayDigestState{Every: "2h", Sent: 2, LastAt: since.Add(4 * time.Hour)}}
		if state == "back-routine" {
			c.away.Level, c.away.EndedAt = "routine", now.Add(-time.Hour)
		}
		if state == "back-extended" {
			c.away.Level, c.away.Extras = "extended", slices.Clone(awayFixtureExtras)
		}
		c.awaySummary = fixtureAwaySummary(awayFixtureKind(state), c.away, now)
		if state == "back-lowered" {
			c.awaySummary.LevelChanges = []AwayLevelChange{{At: since.Add(3 * time.Hour), From: "routine", To: "quiet", By: "agent"}}
		}
		if state == "back-telegram" {
			c.awaySummary.ForwardsFailed, c.awaySummary.ForwardFailedAt = 2, since.Add(5*time.Hour)
			c.awaySummary.ForwardsFolded = 3
		}
		if state == "back-notices" {
			c.awaySummary.withPermissionNotices(fixturePermissionNotices(now), false)
		}
		if state == "clear-unread" {
			c.awaySummary.Unread = []string{"example-api: run log", "the loop registry"}
		}
		c.awayDigests = []AwayDigest{{At: since.Add(4 * time.Hour), N: 2, Decided: 1, Failed: 1, Accepted: true}}
	case "unreadable":
		c.away, c.awaySummary, c.awayDigests = &studio.AwayState{Active: false, Unreadable: true}, nil, nil
	default:
		c.mu.Unlock()
		return errAwayState
	}
	c.awayNoSummary, c.awayQuietOnly = noSummary, state == "quiet-only"
	c.mu.Unlock()
	c.broadcast()
	return nil
}

func fixturePermissionNotices(now time.Time) []AwayPermissionNotice {
	ago := func(minutes int) time.Time { return now.Add(-time.Duration(minutes) * time.Minute) }
	return []AwayPermissionNotice{
		{Loop: "example-api", State: "notice_failed", Tries: 6, Prompts: 1, LastAt: ago(95)},
		{Loop: "example-api", State: "notice_failed", Tries: 2, Prompts: 1, LastAt: ago(4), RetryAt: now.Add(6 * time.Minute)},
		{Loop: "example-site-coordinator-2", State: "notice_unknown", Tries: 1, Prompts: 1, LastAt: ago(3), RetryAt: now.Add(12 * time.Minute)},
		{Loop: "example-site-coordinator-2", State: "notice_unknown", Tries: 2, Prompts: 1, LastAt: ago(70)},
		{Loop: "example-docs", State: "notice_changed", Tries: 1, Prompts: 1, LastAt: ago(50)},
		{Loop: "example-docs", State: "not_sent_yet", Prompts: 2, LastAt: ago(2)},
		{Loop: "example-batch", State: "over_the_cap", Prompts: 3, LastAt: ago(2)},
		{Loop: "example-held", State: "prompts_unread", LastAt: ago(8)},
	}
}

func (s *AwaySummary) withPermissionNotices(notices []AwayPermissionNotice, active bool) {
	for i := range notices {
		n := &notices[i]
		if !active {
			n.RetryAt = time.Time{}
		}
		if strings.HasPrefix(n.State, "notice_") && n.RetryAt.IsZero() {
			s.ForwardsFailed++
			if n.LastAt.After(s.ForwardFailedAt) {
				s.ForwardFailedAt = n.LastAt
			}
		}
	}
	s.PermissionNotices = notices
}

const fixtureAwayQuestion = "Should example-api retry a failed upload 3 or 5 times?\n\nI will use 3 meanwhile and carry on with the docs page."

func fixtureQuestion(loop, id string, at time.Time, text string) AwayQuestion {
	return AwayQuestion{Question: id, Loop: loop, At: at, Bytes: len(text), Text: text}
}

func fixtureAwaySummary(kind string, a *studio.AwayState, now time.Time) *AwaySummary {
	s := &AwaySummary{ID: a.ID, Level: a.Level, Extras: slices.Clone(a.Extras), Scope: slices.Clone(a.Scope), Since: a.Since, Until: a.Until, EndedAt: a.EndedAt, EndedBy: a.EndedBy, Ongoing: a.Active, BuiltAt: now, Loops: 3,
		NeedsYou: []AwayNeed{}, Controls: []AwayControl{}, Failures: []AwayFailure{}, Lanes: []AwayLane{}, Decisions: []AwayDecision{}, Sends: []AwaySends{}, Unread: []string{}}
	end := now
	if !a.EndedAt.IsZero() {
		end = a.EndedAt
	}
	span := end.Sub(a.Since)
	t := func(h float64) time.Time {
		return a.Since.Add(time.Duration(h / 8 * float64(span))).Truncate(time.Minute)
	}
	switch kind {
	case "away":
		s.Counts = AwayCounts{NeedsYou: 1, Checks: 18, Sends: 3, SendsCap: 120, Lanes: 1, Decided: 1}
		s.NeedsYou = []AwayNeed{{Loop: "example-api", Key: "k-api", Kind: "refused", Since: t(2)}}
		s.Lanes = []AwayLane{{Loop: "example-api", ID: "docs-page", State: "running", SpawnedAt: t(1)}}
		s.Decisions = []AwayDecision{{Loop: "example-api", File: "decisions/retry-budget.md", At: t(1.5), By: "loop"}}
		s.Sends = []AwaySends{{Loop: "example-api", Sent: 3, Used: 41, Cap: 120}}
	case "clear":
		s.Counts = AwayCounts{Checks: 46, Sends: 7, SendsCap: 120, Lanes: 2, Decided: 2}
		s.Lanes = []AwayLane{{Loop: "example-api", ID: "retry-tests", State: "settled", Outcome: "complete", SpawnedAt: t(4), SettledAt: t(6)}, {Loop: "example-api", ID: "docs-page", State: "settled", Outcome: "complete", SpawnedAt: t(1), SettledAt: t(3)}}
		s.Decisions = []AwayDecision{{Loop: "example-api", File: "decisions/docs-order.md", At: t(5), By: "lane"}, {Loop: "example-api", File: "decisions/retry-budget.md", At: t(1.5), By: "loop"}}
		s.Sends = []AwaySends{{Loop: "example-api", Sent: 7, Used: 45, Cap: 120}}
		s.AllClear = true
	case "back":
		s.Counts = AwayCounts{NeedsYou: 2, Checks: 46, Sends: 9, SendsCap: 120, Lanes: 2, Decided: 2, Failed: 1}
		s.NeedsYou = []AwayNeed{{Loop: "example-api", Key: "k-api", Kind: "question", Since: t(6.5)}}
		s.Approvals = 1
		s.Controls = []AwayControl{{Loop: "example-api", At: t(6.5), Action: "await_user"}, {Loop: "example-api", At: t(2.2), Action: "resume"}, {Loop: "example-api", At: t(2), Action: "pause"}}
		s.Failures = []AwayFailure{{Loop: "example-api", At: t(4.5), Kind: "lane", Detail: "no_handoff"}}
		s.Lanes = []AwayLane{{Loop: "example-api", ID: "retry-tests", State: "no_handoff", SpawnedAt: t(3.5), SettledAt: t(4.5)}, {Loop: "example-api", ID: "docs-page", State: "settled", Outcome: "complete", SpawnedAt: t(1), SettledAt: t(3)}}
		s.Decisions = []AwayDecision{{Loop: "example-api", File: "decisions/docs-order.md", At: t(5), By: "lane"}, {Loop: "example-api", File: "decisions/retry-budget.md", At: t(1.5), By: "loop"}}
		s.Sends = []AwaySends{{Loop: "example-api", Sent: 9, Used: 47, Cap: 120}}
	case "away-routine":
		s = fixtureAwaySummary("away", a, now)
		s.Questions = []AwayQuestion{fixtureQuestion("example-api", "q-1b2c3d4e5f60", t(3), fixtureAwayQuestion)}
		s.Decisions[0].Away = a.ID
		s.Counts.NeedsYou, s.Counts.Questions, s.Counts.Delegated = s.Counts.NeedsYou+1, 1, 1
	case "back-routine":
		s = fixtureAwaySummary("back", a, now)
		s.Questions = []AwayQuestion{
			fixtureQuestion("example-api", "q-1b2c3d4e5f60", t(3), fixtureAwayQuestion),
			{Question: "q-0a1b2c3d4e5f", Loop: "example-site-coordinator-2", At: t(5.5), Bytes: 64, Withheld: "unreadable"},
		}
		s.Decisions[1].Away = a.ID
		s.Decisions = append([]AwayDecision{{Loop: "example-api", File: "decisions/banner-copy.md", At: end.Add(10 * time.Minute).Truncate(time.Minute), By: "loop", Away: a.ID, AfterReturn: true}}, s.Decisions...)
		s.Counts.NeedsYou, s.Counts.Questions, s.Counts.Delegated, s.Counts.AfterReturn = s.Counts.NeedsYou+2, 2, 1, 1
	}
	return s
}
