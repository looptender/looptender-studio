package fixturecore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

var (
	scheduleIDPattern  = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)
	scheduleRevPattern = regexp.MustCompile(`^r[0-9a-f]{16}$`)
)

type pendingSchedule struct {
	id              string
	name            string
	action          string
	revision        string
	enabledRevision string
	expires         time.Time
}

func initialSchedules(now time.Time) []studio.ScheduleItem {
	exitOne := 1
	exitZero := 0
	return []studio.ScheduleItem{
		{
			ID:              "morning-digest",
			Name:            "Morning digest",
			Enabled:         true,
			State:           "enabled",
			Revision:        "r0123456789abcdef",
			CurrentRevision: "r0123456789abcdef",
			EnabledRevision: "r0123456789abcdef",
			EnabledAt:       at(now.Add(-48 * time.Hour)),
			CreatedAt:       now.Add(-7 * 24 * time.Hour),
			Missed:          "skip",
			Timeout:         "30m",
			Trigger: studio.ScheduleTrigger{
				Kind:     "cron",
				Cron:     "0 9 * * 1-5",
				Timezone: "UTC",
				Summary:  "0 9 * * 1-5 (UTC)",
			},
			NextRunAt:    at(now.Add(18 * time.Hour)),
			NextRunBasis: "cron",
			NextRuns:     []time.Time{now.Add(18 * time.Hour), now.Add(42 * time.Hour), now.Add(66 * time.Hour)},
			LastRun: &studio.ScheduleRun{
				ID:         "occ-11a2b3",
				Kind:       "scheduled",
				State:      "succeeded",
				RecordedAt: now.Add(-6 * time.Hour),
				StartedAt:  at(now.Add(-6*time.Hour - 2*time.Minute)),
				EndedAt:    at(now.Add(-6 * time.Hour)),
				ExitCode:   &exitZero,
			},
			Caps: studio.ScheduleItemCaps{RunsLast24h: 2, MaxPerDay: 96, AtDailyCap: false},
			Target: studio.ScheduleTarget{
				Route:        "claude-sonnet-medium",
				Provider:     "claude-code",
				ProviderName: "Claude Code",
				Model:        "claude-sonnet-5-5",
				Effort:       "medium",
				Workdir:      "~/work/example-app",
				PromptFile:   "~/prompts/morning-digest.md",
				Loop:         "example-docs",
			},
			Can: []string{"disable"},
		},
		{
			ID:              "nightly-audit",
			Name:            "Nightly audit",
			Enabled:         false,
			State:           "disabled",
			Revision:        "r1122334455667788",
			CurrentRevision: "r1122334455667788",
			CreatedAt:       now.Add(-10 * 24 * time.Hour),
			Missed:          "skip",
			Timeout:         "45m",
			Trigger: studio.ScheduleTrigger{
				Kind:    "every",
				Every:   "24h",
				Anchor:  at(now.Add(-24 * time.Hour)),
				Summary: "every 24h",
			},
			NextRunBasis: "disabled",
			LastRun: &studio.ScheduleRun{
				ID:         "occ-22c3d4",
				Kind:       "scheduled",
				State:      "failed",
				Reason:     "Exit code 1 during check.",
				RecordedAt: now.Add(-14 * time.Hour),
				StartedAt:  at(now.Add(-14*time.Hour - 4*time.Minute)),
				EndedAt:    at(now.Add(-14 * time.Hour)),
				ExitCode:   &exitOne,
				ErrorClass: "command_failed",
			},
			Caps: studio.ScheduleItemCaps{RunsLast24h: 1, MaxPerDay: 96, AtDailyCap: false},
			Target: studio.ScheduleTarget{
				Route:        "codex-high",
				Provider:     "codex",
				ProviderName: "Codex",
				Model:        "gpt-5.3-codex",
				Effort:       "high",
				Workdir:      "~/work/example-api",
				PromptFile:   "~/prompts/nightly-audit.md",
				Loop:         "example-api",
			},
			Can: []string{"enable"},
		},
		{
			ID:              "weekly-hygiene",
			Name:            "Weekly hygiene",
			Enabled:         true,
			State:           "held",
			Revision:        "r9988776655443322",
			CurrentRevision: "r9988776655443322",
			EnabledRevision: "r9988776655443322",
			EnabledAt:       at(now.Add(-5 * 24 * time.Hour)),
			CreatedAt:       now.Add(-14 * 24 * time.Hour),
			Missed:          "skip",
			Timeout:         "30m",
			Trigger: studio.ScheduleTrigger{
				Kind:     "cron",
				Cron:     "0 10 * * 1",
				Timezone: "UTC",
				Summary:  "0 10 * * 1 (UTC)",
			},
			NextRunBasis: "held",
			LastRun: &studio.ScheduleRun{
				ID:         "occ-8f2a1c",
				Kind:       "scheduled",
				State:      "unknown",
				Reason:     "The headless run disconnected before reporting an outcome.",
				RecordedAt: now.Add(-20 * time.Hour),
			},
			Hold: &studio.ScheduleHold{
				State:        "unknown",
				Reason:       "Previous occurrence ended with an unknown outcome.",
				OccurrenceID: "occ-8f2a1c",
				RecordedAt:   at(now.Add(-20 * time.Hour)),
				Action:       "looptender schedule reconcile weekly-hygiene --occurrence occ-8f2a1c --outcome succeeded|failed|abandoned",
			},
			Caps: studio.ScheduleItemCaps{RunsLast24h: 1, MaxPerDay: 96, AtDailyCap: false},
			Target: studio.ScheduleTarget{
				Route:        "claude-sonnet-high",
				Provider:     "claude-code",
				ProviderName: "Claude Code",
				Model:        "claude-sonnet-5-5",
				Effort:       "high",
				Workdir:      "~/work/example-site",
				PromptFile:   "~/prompts/weekly-hygiene.md",
				Loop:         "example-site",
			},
			Can: []string{"disable"},
		},
		{
			ID:              "triage-sweep",
			Name:            "Triage sweep",
			Enabled:         true,
			State:           "revision_changed",
			Revision:        "raabbccddeeff0011",
			CurrentRevision: "rffeeddccbbaa9988",
			EnabledRevision: "raabbccddeeff0011",
			RevisionChanged: true,
			EnabledAt:       at(now.Add(-72 * time.Hour)),
			CreatedAt:       now.Add(-12 * 24 * time.Hour),
			Missed:          "skip",
			Timeout:         "20m",
			Trigger: studio.ScheduleTrigger{
				Kind:    "every",
				Every:   "6h",
				Anchor:  at(now.Add(-6 * time.Hour)),
				Summary: "every 6h",
			},
			NextRunBasis: "revision_changed",
			Caps:         studio.ScheduleItemCaps{RunsLast24h: 4, MaxPerDay: 96, AtDailyCap: false},
			Target: studio.ScheduleTarget{
				Route:        "gemini-neon-medium",
				Provider:     "antigravity",
				ProviderName: "Antigravity",
				Model:        "gemini-4-neon",
				Effort:       "medium",
				Workdir:      "~/work/example-ops",
				PromptFile:   "~/prompts/triage-sweep.md",
			},
			Can: []string{"disable", "enable"},
		},
	}
}

func cloneScheduleItem(item studio.ScheduleItem, identifiers bool) studio.ScheduleItem {
	out := item
	out.NextRuns = slices.Clone(item.NextRuns)
	out.Can = slices.Clone(item.Can)
	if item.LastRun != nil {
		cp := *item.LastRun
		if !identifiers {
			cp.ID = ""
		}
		out.LastRun = &cp
	}
	if item.Active != nil {
		cp := *item.Active
		if !identifiers {
			cp.ID = ""
		}
		out.Active = &cp
	}
	if item.Hold != nil {
		cp := *item.Hold
		if !identifiers {
			cp.OccurrenceID = ""
			cp.Action = "Reconcile this held occurrence locally with looptender schedule reconcile."
		}
		out.Hold = &cp
	}
	if !identifiers {
		out.Target.Route = ""
		out.Target.Workdir = ""
		out.Target.PromptFile = ""
	}
	return out
}

func (c *Core) Schedules(_ context.Context, identifiers bool) (json.RawMessage, error) {
	if err := c.readFailure("schedules"); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.changes == "remote" {
		identifiers = false
	}
	now := c.now().UTC().Truncate(time.Second)
	items := make([]studio.ScheduleItem, 0, len(c.schedules))
	for _, s := range c.schedules {
		items = append(items, cloneScheduleItem(s, identifiers))
	}
	doc := studio.SchedulesDoc{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        now,
		Identifiers:   identifiers,
		Executor:      c.scheduleAdd.executor,
		LastPass:      c.scheduleLastPass(now),
		Caps: studio.ScheduleCaps{
			MaxConcurrent:     1,
			MinSpacingMinutes: 15,
			MaxPerDay:         96,
			RunningOnDevice:   false,
		},
		Schedules: items,
		Omitted:   0,
	}
	return json.Marshal(doc)
}

func decodeScheduleActionRequest(body json.RawMessage, prepare bool) (studio.ScheduleActionRequest, error) {
	var req studio.ScheduleActionRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		return studio.ScheduleActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	if req.Action != "enable" && req.Action != "disable" {
		return studio.ScheduleActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	if !scheduleIDPattern.MatchString(req.ID) {
		return studio.ScheduleActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	if req.Revision != "" {
		if !prepare || req.Action != "enable" || !scheduleRevPattern.MatchString(req.Revision) {
			return studio.ScheduleActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
	}
	return req, nil
}

func (c *Core) checkScheduleEditGuard() error {
	if c.changes == "remote" {
		return &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session can enable or disable an owned schedule."}
	}
	if !c.person || c.changes != "all" {
		return &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can enable or disable an owned schedule."}
	}
	return nil
}

func (c *Core) PrepareSchedule(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkScheduleEditGuard(); err != nil {
		return nil, err
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	req, err := decodeScheduleActionRequest(body, true)
	if err != nil {
		return nil, err
	}
	idx := slices.IndexFunc(c.schedules, func(s studio.ScheduleItem) bool { return s.ID == req.ID })
	if idx < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such schedule."}
	}
	s := c.schedules[idx]
	now := c.now().UTC().Truncate(time.Second)
	var title, confirm string
	var lines [][]studio.TextPart
	rev := s.CurrentRevision
	if rev == "" {
		rev = s.Revision
	}
	switch req.Action {
	case "enable":
		if req.Revision != "" && req.Revision != rev {
			return refused("review_again", fmt.Sprintf("Schedule %s is at revision %s, not %s. Review the current revision again.", s.ID, rev, req.Revision), true)
		}
		if s.Enabled && s.EnabledRevision == rev {
			return refused("unchanged", "This schedule is already enabled at its current revision. Nothing was changed.", false)
		}
		title = fmt.Sprintf("Enable schedule %q?", s.Name)
		confirm = "Enable schedule"
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("Schedule %s (%s) — %s.", s.ID, s.Name, s.Trigger.Summary)}},
			{{T: fmt.Sprintf("Target: %s, model %s, effort %s.", s.Target.ProviderName, s.Target.Model, s.Target.Effort)}},
			{{T: fmt.Sprintf("Revision %s. Fires from now on under the 15-minute spacing and 96-per-day bounds.", rev)}},
		}
	case "disable":
		if !s.Enabled {
			return refused("unchanged", "This schedule is already disabled. Nothing was changed.", false)
		}
		title = fmt.Sprintf("Disable schedule %q?", s.Name)
		confirm = "Disable schedule"
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("Schedule %s (%s) — %s.", s.ID, s.Name, s.Trigger.Summary)}},
			{{T: "Future scheduled runs stop. Any run already in progress is not cancelled."}},
		}
	}
	c.nextForm++
	token := fmt.Sprintf("sched-form-%d", c.nextForm)
	expires := now.Add(2 * time.Minute)
	c.scheduleForms[token] = pendingSchedule{
		id:              s.ID,
		name:            s.Name,
		action:          req.Action,
		revision:        rev,
		enabledRevision: s.EnabledRevision,
		expires:         expires,
	}
	return reply(studio.ChangeReply{
		Preview: &studio.Preview{
			Action:    req.Action,
			Key:       s.ID,
			Title:     title,
			Lines:     lines,
			Confirm:   confirm,
			Form:      token,
			ExpiresAt: expires,
		},
	})
}

func (c *Core) ConfirmSchedule(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkScheduleEditGuard(); err != nil {
		return nil, err
	}
	req, err := decodeScheduleActionRequest(body, false)
	if err != nil {
		return nil, err
	}
	p, ok := c.scheduleForms[form]
	delete(c.scheduleForms, form)
	now := c.now().UTC().Truncate(time.Second)
	if !ok || p.id != req.ID || p.action != req.Action || !now.Before(p.expires) {
		return refused("review_again", "This review expired, was already used, or does not match this schedule action. Review again; nothing was changed.", true)
	}
	idx := slices.IndexFunc(c.schedules, func(s studio.ScheduleItem) bool { return s.ID == p.id })
	if idx < 0 {
		return refused("refused", "That schedule no longer exists. Nothing was changed.", false)
	}
	s := c.schedules[idx]
	switch p.action {
	case "enable":
		cur := s.CurrentRevision
		if cur == "" {
			cur = s.Revision
		}
		if cur != p.revision {
			return refused("review_again", "The schedule definition changed since this review. Review again; nothing was changed.", true)
		}
		s.Enabled = true
		s.EnabledRevision = cur
		s.Revision = cur
		s.RevisionChanged = false
		s.EnabledAt = at(now)
		if s.Hold != nil {
			s.State = "held"
			s.NextRunBasis = "held"
			s.NextRunAt = nil
		} else {
			s.State = "enabled"
			s.NextRunBasis = s.Trigger.Kind
			next := now.Add(6 * time.Hour)
			s.NextRunAt = &next
			s.NextRuns = []time.Time{next}
		}
		s.Can = []string{"disable"}
		c.schedules[idx] = s
		return reply(studio.ChangeReply{
			Result: &studio.Result{
				Outcome: "done",
				Text:    fmt.Sprintf("Enabled schedule %q at revision %s. Fires from now on; earlier slots are not run.", s.Name, cur),
			},
		})
	case "disable":
		if s.EnabledRevision != p.enabledRevision {
			return refused("review_again", "The schedule state changed since this review. Review again; nothing was changed.", true)
		}
		s.Enabled = false
		s.EnabledRevision = ""
		s.RevisionChanged = false
		s.NextRunAt = nil
		s.NextRuns = nil
		s.NextRunBasis = "disabled"
		if s.Hold != nil {
			s.State = "held"
		} else {
			s.State = "disabled"
		}
		s.Can = []string{"enable"}
		c.schedules[idx] = s
		return reply(studio.ChangeReply{
			Result: &studio.Result{
				Outcome: "done",
				Text:    fmt.Sprintf("Disabled schedule %q. Future scheduled runs are off; a run in progress is not stopped.", s.Name),
			},
		})
	default:
		return refused("refused", "Unknown schedule action. Nothing was changed.", false)
	}
}
