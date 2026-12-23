package fixturecore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const (
	scheduleAddAction      = "add_schedule"
	scheduleAddNameLength  = 80
	scheduleAddPromptBytes = 256 << 10
	scheduleAddSpacing     = 15 * time.Minute
	scheduleAddTTL         = 10 * time.Minute
	scheduleAddMost        = 200
	scheduleAddCommand     = "looptender schedule daemon"
	scheduleAddDenied      = "Only a person's local Studio session can add a schedule."
	scheduleAddNothing     = " No schedule was added."
)

var scheduleAddIDPattern = regexp.MustCompile(`^sch_[0-9a-f]{12}$`)

var scheduleAddValues = []string{
	"", "older", "no-route", "routes-unreadable", "store", "full",
	"route-gone", "changed", "expired", "uncertain", "prompt-failed", "failed",
}

type scheduleAddState struct {
	value    string
	executor string
	next     int
	forms    map[string]pendingScheduleAdd
}

type pendingScheduleAdd struct {
	item    studio.ScheduleItem
	expires time.Time
}

func initialScheduleAdd() scheduleAddState {
	return scheduleAddState{executor: "recent", forms: map[string]pendingScheduleAdd{}}
}

var fixtureScheduleRoutes = []studio.ScheduleAddRoute{
	{ID: "claude-sonnet", Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-sonnet-5-5", Effort: "medium", Account: "claude-b"},
	{ID: "codex-high", Provider: "codex", ProviderName: "Codex", Model: "gpt-5.3-codex", Effort: "high"},
}

var fixtureScheduleUnavailable = []studio.ScheduleAddUnavailableRoute{
	{ID: "claude-opus-off", Reason: "This route is switched off in the standard route list."},
	{ID: "claude-metered", Reason: "This route is metered. Owned schedules have no spending limit, so Studio does not add one on it."},
}

var fixtureScheduleFolders = []studio.ScheduleAddFolder{
	{Path: "/workspace/example-api", Name: "example-api"},
	{Path: "/workspace/example-site", Name: "example-site"},
}

var fixtureSchedulePrompts = map[string]string{
	"/workspace/prompts/digest.md": "Summarise yesterday's changes in five lines.\n",
}

func (c *Core) SetScheduleAdd(value string) bool {
	if !slices.Contains(scheduleAddValues, value) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scheduleAdd.value = value
	return true
}

func (c *Core) SetScheduleExecutor(state string) bool {
	if !slices.Contains([]string{"recent", "not_running", "never_ran"}, state) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.scheduleAdd.executor = state
	return true
}

func (c *Core) EmptySchedules() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.schedules = nil
}

func (c *Core) scheduleLastPass(now time.Time) *time.Time {
	switch c.scheduleAdd.executor {
	case "recent":
		return at(now.Add(-45 * time.Second))
	case "not_running":
		return at(now.Add(-3 * time.Hour))
	}
	return nil
}

func (c *Core) scheduleExecutor(now time.Time) studio.ScheduleAddExecutor {
	e := studio.ScheduleAddExecutor{State: c.scheduleAdd.executor, LastPass: c.scheduleLastPass(now), Command: scheduleAddCommand}
	start := ", so no schedule runs, even when enabled. Start one in a terminal there and keep it running: " + scheduleAddCommand + "."
	switch e.State {
	case "recent":
		e.Text = "A schedule executor made a pass in the last few minutes. That does not show that one keeps running."
	case "never_ran":
		e.Text = "No schedule executor has ever run on the computer running Looptender" + start
	default:
		e.Text = "No schedule executor is running on the computer running Looptender" + start
	}
	return e
}

func (c *Core) scheduleAddGuard() error {
	if !c.person || c.changes != "all" {
		return &Refusal{Status: http.StatusForbidden, Text: scheduleAddDenied}
	}
	if c.scheduleAdd.value == "older" {
		return &Refusal{Status: http.StatusNotFound, Text: "404 page not found"}
	}
	return nil
}

func (c *Core) ScheduleAddOptions(_ context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.scheduleAddGuard(); err != nil {
		return nil, err
	}
	executor := c.scheduleExecutor(c.now().UTC().Truncate(time.Second))
	out := studio.ScheduleAddOptions{
		SchemaVersion:     studio.SchemaVersion,
		Routes:            slices.Clone(fixtureScheduleRoutes),
		UnavailableRoutes: slices.Clone(fixtureScheduleUnavailable),
		Folders:           slices.Clone(fixtureScheduleFolders),
		Limits: studio.ScheduleAddLimits{
			NameLength: scheduleAddNameLength, PromptBytes: scheduleAddPromptBytes,
			MinTimeout: "1m0s", MaxTimeout: "4h0m0s", DefaultTimeout: "30m0s",
			Missed: []string{"coalesce", "skip"}, DefaultMissed: "coalesce",
			MinSpacingMinutes: 15, MaxPerDay: 96, MaxConcurrent: 1, MaxSchedules: scheduleAddMost,
		},
		Executor: &executor,
	}
	problem := func(code, text string) { out.Problem = &studio.ScheduleAddProblem{Code: code, Text: text} }
	switch c.scheduleAdd.value {
	case "no-route":
		out.Routes = []studio.ScheduleAddRoute{}
		problem("no_usable_route", "The standard route list has no Claude Code or Codex route a schedule can use. Add one on Routes first.")
	case "routes-unreadable":
		out.Routes = []studio.ScheduleAddRoute{}
		out.UnavailableRoutes = []studio.ScheduleAddUnavailableRoute{}
		problem("routes_unreadable", "The standard route list cannot be read, so no schedule can be added.")
	case "store":
		out.Executor = nil
		problem("store_unavailable", "The schedules on this device cannot be read, so none can be added.")
	case "full":
		problem("too_many_schedules", "This device already has 200 schedules, the most Studio shows.")
	case "route-gone":
		out.Routes = out.Routes[1:]
	}
	return json.Marshal(out)
}

func scheduleAddReply(r studio.ScheduleAddReply) (json.RawMessage, error) {
	r.SchemaVersion = studio.SchemaVersion
	return json.Marshal(r)
}

func scheduleAddResult(r studio.ScheduleAddResult) (json.RawMessage, error) {
	return scheduleAddReply(studio.ScheduleAddReply{Result: &r})
}

func scheduleAddRefused(code, field, text string) (json.RawMessage, error) {
	return scheduleAddResult(studio.ScheduleAddResult{Outcome: "refused", Code: code, Field: field, Text: text + scheduleAddNothing})
}

func decodeStrict(body json.RawMessage, into any) error {
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(into) != nil || d.Decode(new(any)) != io.EOF {
		return &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	return nil
}

func (c *Core) PrepareScheduleAdd(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.scheduleAddGuard(); err != nil {
		return nil, err
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	var req studio.ScheduleAddPrepareRequest
	if err := decodeStrict(body, &req); err != nil {
		return nil, err
	}
	invalid := func(code, field, why string) (json.RawMessage, error) {
		return scheduleAddRefused(code, field, "The schedule cannot be added: "+why+".")
	}
	if (req.PromptText == "") == (req.PromptFile == "") {
		return scheduleAddRefused("prompt_invalid", "prompt", "Type the prompt or name a prompt file, one of the two.")
	}
	if req.Trigger.Kind == "cron" && req.Trigger.Timezone == "" {
		return scheduleAddRefused("timezone_invalid", "timezone", "Choose a time zone, an Area/City name such as Europe/Berlin, or UTC.")
	}
	routes := fixtureScheduleRoutes
	if c.scheduleAdd.value == "route-gone" {
		routes = routes[1:]
	}
	r := slices.IndexFunc(routes, func(rt studio.ScheduleAddRoute) bool { return rt.ID == req.Route })
	if r < 0 {
		return scheduleAddRefused("route_unavailable", "route", "Choose a route from the standard route list.")
	}
	route := routes[r]
	if name := strings.TrimSpace(req.Name); name == "" || name != req.Name || len([]rune(name)) > scheduleAddNameLength {
		return invalid("name_invalid", "name", "the name must be one line of 1 to 80 characters")
	}
	if req.Missed == "" {
		req.Missed = "coalesce"
	}
	if req.Missed != "coalesce" && req.Missed != "skip" {
		return invalid("missed_invalid", "missed", "missed must be coalesce or skip")
	}
	timeout := 30 * time.Minute
	if req.Timeout != "" {
		d, err := time.ParseDuration(req.Timeout)
		if err != nil || d < time.Minute || d > 4*time.Hour {
			return invalid("timeout_invalid", "timeout", "timeout must be a duration from 1m0s to 4h0m0s")
		}
		timeout = d
	}
	now := c.now().UTC().Truncate(time.Second)
	trigger, fires, zone, field, err := scheduleAddFires(req.Trigger, now)
	if err != nil {
		return invalid(field+"_invalid", field, err.Error())
	}
	if !slices.ContainsFunc(fixtureScheduleFolders, func(f studio.ScheduleAddFolder) bool { return f.Path == req.Workdir }) && req.Workdir != "/workspace/example-app" {
		return invalid("workdir_invalid", "workdir", "the working directory must be an existing folder given as a full path")
	}
	text, source := req.PromptText, "typed"
	c.scheduleAdd.next++
	id := fmt.Sprintf("sch_%012x", c.scheduleAdd.next)
	file := "/home/example/.local/state/looptender/schedules/prompts/" + id + ".md"
	if req.PromptFile != "" {
		var ok bool
		if text, ok = fixtureSchedulePrompts[req.PromptFile]; !ok {
			return invalid("prompt_invalid", "prompt", "the prompt file cannot be read as a regular file")
		}
		source, file = "file", req.PromptFile
	}
	if len(text) > scheduleAddPromptBytes {
		return invalid("prompt_invalid", "prompt", "the prompt is larger than 256 KiB")
	}
	if strings.TrimSpace(text) == "" {
		return invalid("prompt_invalid", "prompt", "the prompt is empty")
	}
	sum := sha256.Sum256([]byte(text))
	digest := hex.EncodeToString(sum[:])
	stamp := sha256.Sum256([]byte(strings.Join([]string{id, req.Name, route.ID, req.Workdir, digest, trigger.Summary}, "\n")))
	revision := "r" + hex.EncodeToString(stamp[:8])
	executor := c.scheduleExecutor(now)
	expires := now.Add(scheduleAddTTL)
	token := hex.EncodeToString(stamp[:])
	c.scheduleAdd.forms[token] = pendingScheduleAdd{expires: expires, item: studio.ScheduleItem{
		ID: id, Name: req.Name, State: "disabled", Revision: revision, CurrentRevision: revision, CreatedAt: now,
		Missed: req.Missed, Timeout: timeout.String(), Trigger: trigger, NextRunBasis: "disabled",
		Caps: studio.ScheduleItemCaps{MaxPerDay: 96}, Can: []string{"enable"},
		Target: studio.ScheduleTarget{Route: route.ID, Provider: route.Provider, ProviderName: route.ProviderName, Model: route.Model, Effort: route.Effort, Workdir: req.Workdir, PromptFile: file},
	}}
	prompt := studio.ScheduleAddPrompt{Source: source, File: file, Bytes: len(text), SHA256: digest}
	if source == "typed" {
		prompt.Text = text
	}
	sameName := slices.ContainsFunc(c.schedules, func(s studio.ScheduleItem) bool { return s.Name == req.Name })
	lines, caveats := scheduleAddLines(req, route, trigger, fires, zone, timeout, prompt, revision, executor, sameName)
	return scheduleAddReply(studio.ScheduleAddReply{Preview: &studio.ScheduleAddPreview{
		Action: scheduleAddAction, ID: id, Title: fmt.Sprintf("Add schedule %q?", req.Name), Lines: lines, Caveats: caveats,
		Confirm: "Add disabled schedule", Form: token, ExpiresAt: expires, Name: req.Name, Route: route, Workdir: req.Workdir, Prompt: prompt,
		Trigger: trigger, NextRuns: fires, Missed: req.Missed, Timeout: timeout.String(),
		Caps:     studio.ScheduleAddCaps{MaxConcurrent: 1, MinSpacingMinutes: 15, MaxPerDay: 96},
		Revision: revision, Executor: executor,
	}})
}

func scheduleAddLines(req studio.ScheduleAddPrepareRequest, route studio.ScheduleAddRoute, trigger studio.ScheduleTrigger, fires []time.Time, zone *time.Location, timeout time.Duration, prompt studio.ScheduleAddPrompt, revision string, executor studio.ScheduleAddExecutor, sameName bool) ([][]studio.TextPart, []int) {
	model := route.Model
	if route.Provider == "claude-code" {
		model += ", effort " + route.Effort
	}
	login := "the provider's default login"
	if route.Account != "" {
		login = "the route's own account"
	}
	var next []string
	for _, f := range fires {
		next = append(next, f.In(zone).Format("Mon 2006-01-02 15:04"))
	}
	missed := "Missed runs: the latest missed slot runs once, late; earlier ones are only recorded."
	if req.Missed == "skip" {
		missed = "Missed runs: a slot more than 10 minutes late does not run; it is only recorded."
	}
	promptLine := fmt.Sprintf("Prompt: the text you typed (%d bytes), kept in a private file of Looptender's own: %s.", prompt.Bytes, prompt.File)
	if prompt.Source == "file" {
		promptLine = fmt.Sprintf("Prompt: %d bytes read from %s (SHA-256 %s). Looptender does not copy it; a later change to it stops the schedule until you review it again.", prompt.Bytes, prompt.File, prompt.SHA256[:12])
	}
	texts := []string{
		"Saves this schedule disabled. Nothing runs until you enable it in a separate review.",
		fmt.Sprintf("Each run starts one new headless %s session on route %s (%s), with %s.", route.ProviderName, route.ID, model, login),
		"Folder: " + req.Workdir + ". Looptender adds no permission; the session has what that login's own settings and the folder give it.",
		"When: " + trigger.Summary + ".",
		"If it were enabled now, the next runs would be: " + strings.Join(next, ", ") + " (" + zone.String() + ").",
		missed,
		fmt.Sprintf("Limits: a run ends after %s; one run at a time on this device, at least 15 minutes apart, at most 96 a day.", timeout),
		promptLine,
		"Revision: " + revision + ".",
	}
	plain := len(texts)
	if route.Provider == "codex" {
		texts = append(texts, "The route's effort, "+route.Effort+", is not passed to a scheduled Codex session in this version; the account's own setting applies.")
	}
	if sameName {
		texts = append(texts, "Another schedule already has this name.")
	}
	if executor.State != "recent" {
		texts = append(texts, executor.Text)
	}
	var lines [][]studio.TextPart
	var caveats []int
	for i, text := range texts {
		lines = append(lines, []studio.TextPart{{T: text}})
		if i >= plain {
			caveats = append(caveats, i)
		}
	}
	return lines, caveats
}

func scheduleAddFires(t studio.ScheduleAddTrigger, now time.Time) (studio.ScheduleTrigger, []time.Time, *time.Location, string, error) {
	out := studio.ScheduleTrigger{Kind: t.Kind, Cron: t.Cron, Timezone: t.Timezone, Every: t.Every}
	fail := func(field, text string, args ...any) (studio.ScheduleTrigger, []time.Time, *time.Location, string, error) {
		return out, nil, nil, field, fmt.Errorf(text, args...)
	}
	switch t.Kind {
	case "every":
		if t.Cron != "" || t.Timezone != "" {
			return fail("trigger", "an interval trigger takes no cron expression or time zone")
		}
		every, err := time.ParseDuration(t.Every)
		if err != nil {
			return fail("trigger", "interval %q is not a duration such as 30m or 6h", t.Every)
		}
		if every < scheduleAddSpacing || every%time.Minute != 0 {
			return fail("trigger", "interval must be whole minutes and at least 15m0s")
		}
		anchor := now.Truncate(time.Minute)
		if t.Anchor != nil {
			anchor = t.Anchor.UTC()
		}
		out.Anchor, out.Summary = &anchor, "every "+t.Every
		next := anchor
		if !now.Before(anchor) {
			next = anchor.Add((now.Sub(anchor)/every + 1) * every)
		}
		return out, []time.Time{next, next.Add(every), next.Add(2 * every)}, time.UTC, "", nil
	case "cron":
		if t.Every != "" || t.Anchor != nil {
			return fail("trigger", "a cron trigger takes no interval or anchor")
		}
		matches, err := scheduleCron(t.Cron)
		if err != nil {
			return fail("trigger", "%s", err)
		}
		zone, err := time.LoadLocation(t.Timezone)
		if err != nil || (t.Timezone != "UTC" && !strings.Contains(t.Timezone, "/")) {
			return fail("timezone", "time zone %q is not known on this device", t.Timezone)
		}
		out.Summary = t.Cron + " (" + t.Timezone + ")"
		var fires []time.Time
		for next := now.Truncate(time.Minute).Add(time.Minute); len(fires) < 3 && next.Before(now.AddDate(1, 1, 0)); next = next.Add(time.Minute) {
			if !matches(next.In(zone)) {
				continue
			}
			if n := len(fires); n > 0 && next.Sub(fires[n-1]) < scheduleAddSpacing {
				return fail("trigger", "fires at %s and %s are less than 15m0s apart", fires[n-1].Format(time.RFC3339), next.Format(time.RFC3339))
			}
			fires = append(fires, next)
		}
		if len(fires) == 0 {
			return fail("trigger", "the cron expression never fires")
		}
		return out, fires, zone, "", nil
	}
	return fail("trigger", "trigger kind %q is not cron or every", t.Kind)
}

func scheduleCron(text string) (func(time.Time) bool, error) {
	fields := strings.Fields(text)
	if len(fields) != 5 {
		return nil, fmt.Errorf("a cron expression has five fields: minute, hour, day of month, month and day of week")
	}
	bounds := [][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}
	sets := make([]map[int]bool, len(fields))
	for i, field := range fields {
		sets[i] = map[int]bool{}
		for _, part := range strings.Split(field, ",") {
			span, stepText, stepped := strings.Cut(part, "/")
			from, to, step := bounds[i][0], bounds[i][1], 1
			var err error
			if stepped {
				if step, err = strconv.Atoi(stepText); err != nil || step < 1 {
					return nil, fmt.Errorf("cron field %q is not valid", field)
				}
			}
			if span != "*" {
				first, last, ranged := strings.Cut(span, "-")
				if from, err = strconv.Atoi(first); err != nil {
					return nil, fmt.Errorf("cron field %q is not valid", field)
				}
				to = from
				if ranged {
					if to, err = strconv.Atoi(last); err != nil {
						return nil, fmt.Errorf("cron field %q is not valid", field)
					}
				}
			}
			if from < bounds[i][0] || to > bounds[i][1] || from > to {
				return nil, fmt.Errorf("cron field %q is out of range", field)
			}
			for v := from; v <= to; v += step {
				sets[i][v] = true
			}
		}
	}
	return func(t time.Time) bool {
		day := int(t.Weekday())
		return sets[0][t.Minute()] && sets[1][t.Hour()] && sets[2][t.Day()] && sets[3][int(t.Month())] && (sets[4][day] || day == 0 && sets[4][7])
	}, nil
}

func (c *Core) scheduleAddDone(s studio.ScheduleItem, code string) (json.RawMessage, error) {
	executor := c.scheduleExecutor(c.now().UTC().Truncate(time.Second))
	text := fmt.Sprintf("Added schedule %q. ", s.Name)
	if code == "already_added" {
		text = fmt.Sprintf("Schedule %q is already saved; nothing was added again. ", s.Name)
	}
	if s.Enabled {
		text += "It has been enabled since."
	} else {
		text += "It is disabled; review and enable it on Schedules."
	}
	if executor.State != "recent" {
		text += " " + executor.Text
	}
	return scheduleAddResult(studio.ScheduleAddResult{Outcome: "done", Code: code, Text: text, ID: s.ID, Revision: s.Revision, Executor: &executor})
}

func (c *Core) ConfirmScheduleAdd(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.scheduleAddGuard(); err != nil {
		return nil, err
	}
	var req studio.ScheduleAddConfirmRequest
	if err := decodeStrict(body, &req); err != nil {
		return nil, err
	}
	if req.Action != scheduleAddAction || !scheduleAddIDPattern.MatchString(req.ID) {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	p, ok := c.scheduleAdd.forms[form]
	delete(c.scheduleAdd.forms, form)
	if i := slices.IndexFunc(c.schedules, func(s studio.ScheduleItem) bool { return s.ID == req.ID }); i >= 0 {
		return c.scheduleAddDone(c.schedules[i], "already_added")
	}
	if !ok || p.item.ID != req.ID || !c.now().Before(p.expires) || c.scheduleAdd.value == "expired" {
		return scheduleAddResult(studio.ScheduleAddResult{Outcome: "review_again", Code: "review_gone", Retry: true, Text: "This review expired, was already used, or does not match this schedule. Review it again; no schedule was added."})
	}
	switch c.scheduleAdd.value {
	case "full":
		return scheduleAddRefused("too_many_schedules", "", "This device already has 200 schedules, the most Studio shows.")
	case "changed", "route-gone":
		return scheduleAddResult(studio.ScheduleAddResult{Outcome: "review_again", Code: "definition_changed", Retry: true, Text: "The route, the folder or the prompt changed since this review. Review it again; no schedule was added."})
	case "prompt-failed":
		return scheduleAddResult(studio.ScheduleAddResult{Outcome: "failed", Code: "prompt_not_saved", Field: "prompt", Text: "The prompt could not be written to its private file, so no schedule was added."})
	case "failed":
		return scheduleAddResult(studio.ScheduleAddResult{Outcome: "failed", Code: "schedule_not_saved", Text: "The schedule could not be saved, so none was added."})
	}
	c.schedules = append(c.schedules, p.item)
	if c.scheduleAdd.value == "uncertain" {
		return scheduleAddResult(studio.ScheduleAddResult{Outcome: "uncertain", Code: "save_uncertain", ID: p.item.ID, Text: fmt.Sprintf("Schedule %q (%s) is in the list, but saving it reported an error, so it may not last. Check it on Schedules before adding it again. It is not enabled.", p.item.Name, p.item.ID)})
	}
	return c.scheduleAddDone(p.item, "added")
}
