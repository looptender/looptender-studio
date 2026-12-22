package fixturecore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const (
	workNewCoordinatorAction     = "launch_coordinator"
	workNewCoordinatorPerDay     = 6
	workNewCoordinatorSliceLimit = 200
	workNewCoordinatorGoalLimit  = 300
)

type pendingWorkNewCoordinator struct {
	project string
	name    string
	loop    string
	route   string
	lanes   bool
	peers   []string
}

type fixtureCoordinatorProject struct {
	project studio.WorkNewCoordinatorProject
	refusal string
}

var fixtureCoordinatorGitRefusal = "The project's own Git settings %s. A coordinator launch runs no filter, hook or external driver and never fetches, so it does not start from this repository; start it from a terminal instead."

func fixtureCoordinatorProjects() []fixtureCoordinatorProject {
	return []fixtureCoordinatorProject{
		{project: studio.WorkNewCoordinatorProject{Path: "/workspace/example-api", Slug: "example-api", Agreement: "confirmed", Preset: "standard", Coordinators: []string{"Example API · Coordinator"}}},
		{project: studio.WorkNewCoordinatorProject{Path: "/workspace/example-site", Slug: "example-site", Agreement: "unset", Coordinators: []string{}}},
		{project: studio.WorkNewCoordinatorProject{Path: "/workspace/example-docs", Slug: "example-docs", Agreement: "changed outside a person's review", Preset: "local", Coordinators: []string{}}},
	}
}

var fixtureCoordinatorFolders = map[string]string{
	"/workspace/example-app":        "",
	"/workspace/example-submodules": "The project has submodules. A coordinator launch runs no Git in another repository, so it does not start from this one; start it from a terminal instead.",
	"/workspace/example-worktrees":  fmt.Sprintf(fixtureCoordinatorGitRefusal, "keep separate settings for each worktree, which this launch cannot check"),
	"/workspace/example-filter":     fmt.Sprintf(fixtureCoordinatorGitRefusal, "define a filter driver"),
	"/workspace/example-hooks":      fmt.Sprintf(fixtureCoordinatorGitRefusal, "set a hooks folder"),
	"/workspace/example-partial":    fmt.Sprintf(fixtureCoordinatorGitRefusal, "mark it as a partial clone, so checking out its base could need a fetch"),
	"/workspace/example-alternates": "The project borrows objects from another repository, so what a launch checks out could differ from what the review shows; start the coordinator from a terminal instead.",
	"/workspace/example-dirty":      "The project's checkout has uncommitted changes to tracked files. Commit or stash them first.",
	"/workspace/example-again":      "/home/example/.config/looptender/coordinators/example-again-coordinator already exists, perhaps from an earlier launch; finish or remove it first.",
}

var fixtureCoordinatorRoutes = []studio.WorkNewCoordinatorRoute{
	{ID: "claude-opus-high", Model: "claude-opus-5-5", Effort: "high", Account: "acct-1"},
	{ID: "claude-sonnet", Model: "claude-sonnet-5-5", Effort: "medium", Account: "acct-2"},
}

var fixtureCoordinatorAccounts = []studio.WorkNewCoordinatorAccount{
	{
		ID: "acct-1", Name: "claude-a", Provider: "claude-code",
		Models:       []studio.WorkNewCoordinatorModel{{ID: "claude-opus-5-5", Name: "Opus 5.5"}, {ID: "claude-sonnet-5-5", Name: "Sonnet 5.5"}},
		DefaultModel: "claude-opus-5-5", Efforts: []string{"low", "medium", "high"}, DefaultEffort: "medium",
	},
	{
		ID: "acct-2", Name: "claude-b", Provider: "claude-code",
		Models:       []studio.WorkNewCoordinatorModel{{ID: "claude-sonnet-5-5", Name: "Sonnet 5.5"}},
		DefaultModel: "claude-sonnet-5-5", Efforts: []string{"low", "medium", "high"}, DefaultEffort: "medium",
	},
}

func (c *Core) SetCoordinatorRunsOn(value string) bool {
	if !slices.Contains([]string{"", "accounts", "account", "none", "some-unavailable", "all-unavailable", "route-accounts", "older", "older-none"}, value) {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.coordinatorRunsOn = value
	return true
}

func (c *Core) coordinatorRoutes() []studio.WorkNewCoordinatorRoute {
	if c.coordinatorRunsOn == "route-accounts" {
		return append(slices.Clone(fixtureCoordinatorRoutes), studio.WorkNewCoordinatorRoute{ID: "claude-haiku", Model: "claude-haiku-5-5", Effort: "low", Account: "acct-9"})
	}
	if c.coordinatorRunsOn == "" || c.coordinatorRunsOn == "older" {
		return slices.Clone(fixtureCoordinatorRoutes)
	}
	return []studio.WorkNewCoordinatorRoute{}
}

func (c *Core) coordinatorAccounts() []studio.WorkNewCoordinatorAccount {
	switch c.coordinatorRunsOn {
	case "older", "older-none":
		return nil
	case "none", "all-unavailable":
		return []studio.WorkNewCoordinatorAccount{}
	case "account", "some-unavailable", "route-accounts":
		return slices.Clone(fixtureCoordinatorAccounts[:1])
	}
	return slices.Clone(fixtureCoordinatorAccounts)
}

func (c *Core) coordinatorUnavailableAccounts() []studio.WorkNewCoordinatorUnavailableAccount {
	switch c.coordinatorRunsOn {
	case "older", "older-none":
		return nil
	case "route-accounts":
		return []studio.WorkNewCoordinatorUnavailableAccount{{ID: "acct-2", Name: "claude-b", Reason: "Needs a review on Accounts."}}
	case "some-unavailable", "all-unavailable":
		return []studio.WorkNewCoordinatorUnavailableAccount{
			{ID: "acct-6", Name: "claude-c", Reason: "Check its sign-in on Accounts first."},
			{ID: "acct-7", Name: "claude-d", Reason: "Needs a review on Accounts."},
		}
	}
	return []studio.WorkNewCoordinatorUnavailableAccount{}
}

func (c *Core) coordinatorRuns(req studio.WorkNewCoordinatorPrepareRequest) (studio.WorkNewCoordinatorRoute, string, string, string) {
	none := studio.WorkNewCoordinatorRoute{}
	if req.Account == "" && req.Model == "" && req.Effort == "" {
		routes := c.coordinatorRoutes()
		if len(routes) == 0 {
			return none, "", "route", "No headless Claude Code route is turned on in the standard route list."
		}
		id := strings.TrimSpace(req.Route)
		if id == "" {
			id = routes[0].ID
		}
		i := slices.IndexFunc(routes, func(r studio.WorkNewCoordinatorRoute) bool { return r.ID == id })
		if i < 0 {
			return none, "", "route", fmt.Sprintf("Route %s is not in the standard route list.", id)
		}
		rt := routes[i]
		return rt, fmt.Sprintf("Starts one headless Claude Code session on route %s (%s, %s), handed to this device's service manager so it outlives Studio.", rt.ID, rt.Model, rt.Effort), "", ""
	}
	if req.Route != "" {
		return none, "", "account", "Choose either a standard route or an account, not both."
	}
	accounts := c.coordinatorAccounts()
	i := slices.IndexFunc(accounts, func(a studio.WorkNewCoordinatorAccount) bool { return a.ID == req.Account })
	if i < 0 {
		return none, "", "account", "That account cannot start a headless Claude Code session now."
	}
	a := accounts[i]
	if !slices.ContainsFunc(a.Models, func(m studio.WorkNewCoordinatorModel) bool { return m.ID == req.Model }) {
		return none, "", "model", fmt.Sprintf("%s does not offer that model.", a.Name)
	}
	if !slices.Contains(a.Efforts, req.Effort) {
		return none, "", "effort", fmt.Sprintf("%s does not offer that effort.", a.Name)
	}
	return studio.WorkNewCoordinatorRoute{Account: a.ID, Model: req.Model, Effort: req.Effort}, fmt.Sprintf("Starts one headless Claude Code session on %s (%s, %s), for this coordinator only. The standard routes stay as they are.", a.Name, req.Model, req.Effort), "", ""
}

func (c *Core) SetCoordinatorHold(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.coordinatorHold = reason
}

func (c *Core) coordinatorHoldText() string {
	switch c.coordinatorHold {
	case "busy":
		return "Another coordinator launch is running on this device."
	case "cap":
		return fmt.Sprintf("%d coordinators were launched in the last 24 hours, the most a day.", workNewCoordinatorPerDay)
	case "record":
		return "The record of coordinator launches cannot be used, so none can start."
	case "lock":
		return ""
	}
	if c.coordinatorToday >= workNewCoordinatorPerDay {
		return fmt.Sprintf("%d coordinators were launched in the last 24 hours, the most a day.", c.coordinatorToday)
	}
	return ""
}

func (c *Core) coordinatorPeers() []studio.WorkNewCoordinatorPeer {
	peers := []studio.WorkNewCoordinatorPeer{}
	for _, l := range c.loops {
		if l.Archived || l.State == "off" || l.State == "stopped" {
			continue
		}
		if strings.Contains(l.Name, "Coordinator") {
			peers = append(peers, studio.WorkNewCoordinatorPeer{Key: l.Key, Name: l.Name})
		}
	}
	return peers
}

func (c *Core) WorkNewCoordinatorOptions(_ context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.person || c.changes == "off" || c.changes == "remote" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: workNewRefusal}
	}
	out := studio.WorkNewCoordinatorOptions{
		SchemaVersion:       studio.SchemaVersion,
		Projects:            []studio.WorkNewCoordinatorProject{},
		Routes:              c.coordinatorRoutes(),
		Accounts:            c.coordinatorAccounts(),
		UnavailableAccounts: c.coordinatorUnavailableAccounts(),
		Peers:               c.coordinatorPeers(),
		Report:              "off",
		Presets:             []string{"standard", "local"},
		Launches:            studio.WorkNewCoordinatorCaps{Today: c.coordinatorToday, MaxPerDay: workNewCoordinatorPerDay},
		Hold:                c.coordinatorHoldText(),
	}
	if c.coordinatorHold == "cap" {
		out.Launches.Today = workNewCoordinatorPerDay
	}
	for _, p := range fixtureCoordinatorProjects() {
		out.Projects = append(out.Projects, p.project)
	}
	if c.coordinatorTelegram {
		out.Telegram, out.Report = true, "telegram"
	}
	return json.Marshal(out)
}

func workNewCoordinatorReply(r studio.WorkNewCoordinatorReply) (json.RawMessage, error) {
	r.SchemaVersion = studio.SchemaVersion
	return json.Marshal(r)
}

func workNewCoordinatorRefused(field, text string) (json.RawMessage, error) {
	return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Result: &studio.WorkNewCoordinatorResult{Outcome: "refused", Text: text + " Nothing was started.", Field: field}})
}

func (c *Core) coordinatorAdmission(confirm bool) string {
	switch c.coordinatorHold {
	case "busy":
		return "Another coordinator launch is running on this device."
	case "lock":
		if confirm {
			return "The coordinator launch lock cannot be taken: open /home/example/.local/state/looptender/coordinator-launches/launch.lock: permission denied."
		}
		return ""
	case "cap":
		return fmt.Sprintf("%d coordinators were launched in the last 24 hours, the most a day.", workNewCoordinatorPerDay)
	case "record":
		if confirm {
			return "The record of coordinator launches cannot be read, so no launch is counted or started."
		}
		return "The record of coordinator launches cannot be used, so no launch is counted or started."
	}
	if c.coordinatorToday >= workNewCoordinatorPerDay {
		return fmt.Sprintf("%d coordinators were launched in the last 24 hours, the most a day.", c.coordinatorToday)
	}
	return ""
}

func fixtureCoordinatorOneLine(field, label, s string, limit int) (string, json.RawMessage, error) {
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "\r\n") {
		raw, err := workNewCoordinatorRefused(field, label+" must be one line of text.")
		return "", raw, err
	}
	if len(s) > limit {
		raw, err := workNewCoordinatorRefused(field, fmt.Sprintf("%s must be at most %d bytes.", label, limit))
		return "", raw, err
	}
	return s, nil, nil
}

func (c *Core) PrepareWorkNewCoordinator(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.person || c.changes == "off" || c.changes == "remote" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: workNewRefusal}
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	var req studio.WorkNewCoordinatorPrepareRequest
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a coordinator launch request."}
	}
	if strings.HasPrefix(c.coordinatorRunsOn, "older") && (req.Account != "" || req.Model != "" || req.Effort != "") {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a coordinator launch request."}
	}
	if hold := c.coordinatorAdmission(false); hold != "" {
		return workNewCoordinatorRefused("", hold)
	}
	project := filepath.Clean(strings.TrimSpace(req.Project))
	if !filepath.IsAbs(project) {
		return workNewCoordinatorRefused("project", "Give the project folder as a full path.")
	}
	var known *studio.WorkNewCoordinatorProject
	for _, p := range fixtureCoordinatorProjects() {
		if p.project.Path == project {
			known = &p.project
		}
	}
	if known == nil {
		refusal, ok := fixtureCoordinatorFolders[project]
		if !ok {
			return workNewCoordinatorRefused("project", "The project folder cannot be found.")
		}
		if refusal != "" {
			return workNewCoordinatorRefused("project", refusal)
		}
	}
	rt, runsLine, runsField, runsRefusal := c.coordinatorRuns(req)
	if runsRefusal != "" {
		return workNewCoordinatorRefused(runsField, runsRefusal)
	}
	goal, refused, err := fixtureCoordinatorOneLine("goal", "The goal", req.Goal, workNewCoordinatorGoalLimit)
	if refused != nil || err != nil {
		return refused, err
	}
	preset := req.Agreement
	slug := filepath.Base(project)
	if known != nil {
		slug = known.Slug
		switch known.Agreement {
		case "confirmed":
			if (preset != "" && preset != known.Preset) || goal != "" {
				return workNewCoordinatorRefused("agreement", "The project already has a working agreement; a person changes it with looptender project agreement set.")
			}
			preset = known.Preset
		case "unset":
		default:
			return workNewCoordinatorRefused("agreement", fmt.Sprintf("The project's working agreement is %s; a person confirms it with looptender project agreement set first.", known.Agreement))
		}
	}
	if preset == "" {
		preset = "standard"
	}
	if preset != "standard" && preset != "local" {
		return workNewCoordinatorRefused("agreement", "Choose Standard or Local only. Hands-off is not offered until the presence check exists.")
	}
	slice, refused, err := fixtureCoordinatorOneLine("slice", "The slice", req.Slice, workNewCoordinatorSliceLimit)
	if refused != nil || err != nil {
		return refused, err
	}
	name := "Example " + strings.TrimPrefix(slug, "example-") + " · Coordinator (Claude Code)"
	if known != nil && len(known.Coordinators) > 0 {
		if slice == "" {
			return workNewCoordinatorRefused("slice", fmt.Sprintf("This project already has %s. Say in one line which slice of the work the new coordinator takes.", strings.Join(known.Coordinators, ", ")))
		}
		name = "Example " + strings.TrimPrefix(slug, "example-") + " · Coordinator 2 (Claude Code)"
	}
	peers := c.coordinatorPeers()
	var talks []string
	for _, key := range req.TalksTo {
		i := slices.IndexFunc(peers, func(p studio.WorkNewCoordinatorPeer) bool { return p.Key == key })
		if i < 0 {
			return workNewCoordinatorRefused("talksTo", "One of the coordinators to talk to is no longer running here; read the choices again.")
		}
		if !slices.Contains(talks, peers[i].Name) {
			talks = append(talks, peers[i].Name)
		}
	}
	report := req.Report
	switch report {
	case "", "off":
		report = "off"
	case "telegram":
		if !c.coordinatorTelegram {
			return workNewCoordinatorRefused("report", "Telegram is not set up on this device; choose no reports, or pair Telegram first.")
		}
	default:
		return workNewCoordinatorRefused("report", "Reports go to Telegram or nowhere.")
	}
	if len(req.Toolchains) > 0 {
		for _, t := range req.Toolchains {
			if t != "node" {
				return workNewCoordinatorRefused("toolchains", fmt.Sprintf("Only toolchains found in the project's root files are offered. Adding %s would give the coordinator more than its standard permissions, which needs the presence check that does not exist yet.", t))
			}
		}
	}
	loop := slug + "-coordinator"
	if known != nil && len(known.Coordinators) > 0 {
		loop = slug + "-coordinator-2"
	}
	if c.coordinatorHomes[loop] {
		return workNewCoordinatorRefused("project", "/home/example/.config/looptender/coordinators/"+loop+" already exists, perhaps from an earlier launch; finish or remove it first.")
	}
	now := c.now().UTC().Truncate(time.Second)
	expires := now.Add(2 * time.Minute)
	baseAt := now.Add(-3 * time.Hour)
	home := "/home/example/.config/looptender/coordinators/" + loop
	writable := []string{home + "/worktree", "/home/example/.config/looptender/cortex/projects/" + slug, home + "/setup/briefs"}
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.coordinatorForms[token] = pendingCoordinatorForm{expires: expires, plan: pendingWorkNewCoordinator{project: project, name: name, loop: loop, route: rt.ID, lanes: req.Lanes, peers: talks}}
	lanes := "Lanes: off."
	if req.Lanes {
		lanes = "Lanes: on, on the same route; at most 2 running, 6 a day."
	}
	talksLine := "Talks to: no other coordinator."
	if len(talks) > 0 {
		talksLine = "Talks to: " + strings.Join(talks, ", ") + " (messages, both ways)."
	}
	reportLine := "Reports: off."
	if report == "telegram" {
		reportLine = "Reports: to the Telegram chat paired on this device, from its first turn."
	}
	agreementLabel := map[string]string{"standard": "Standard", "local": "Local only"}[preset]
	memory := "Cortex memory for " + slug + " (new, 5 files), the working agreement " + agreementLabel
	if known != nil {
		memory = "Cortex memory for " + slug + " (the files it lacks; none is overwritten), the working agreement " + agreementLabel
		if known.Agreement == "confirmed" {
			memory += " (existing)"
		}
	}
	line := func(s string) []studio.TextPart { return []studio.TextPart{{T: s}} }
	lines := [][]studio.TextPart{
		line(fmt.Sprintf("Creates %s, and the loop %s (%s): at most 120 wakes, deadline 7 days.", memory, name, loop)),
		line(fmt.Sprintf("Creates one detached worktree of %s at main (commit 4f2a9c1, %s), with no fetch: %s/worktree.", project, baseAt.Format("2006-01-02 15:04 UTC"), home)),
		line(runsLine),
		line(lanes),
		line("Can run: looptender, git, gh, node, npm. Permission mode: accept edits. Can write: " + strings.Join(writable, ", ") + ", and its lanes' handoff and report files."),
		line("Cannot: skip permission checks, or edit files outside those folders with its edit tools. The commands above run as you, with your access."),
		line(talksLine),
		line(reportLine),
		line(fmt.Sprintf("Launches: %d of %d in the last 24 hours, this one included. An unknown outcome holds the loop for you and is never retried.", c.coordinatorToday+1, workNewCoordinatorPerDay)),
	}
	if slice != "" {
		lines = append(lines, line("Slice: "+slice))
	}
	first := "Looptender supervises this conversation.\n\nYou are the coordinator for " + slug + ". Read the project's Cortex memory and working agreement first. Run looptender status, and start no lanes or project work until it shows this loop supervised.\nWork in the detached worktree at " + home + "/worktree. Never commit to or push the default branch."
	if goal != "" {
		first += "\nGoal: " + goal
	}
	if slice != "" {
		first += "\nYour slice: " + slice
	}
	if talks == nil {
		talks = []string{}
	}
	preview := &studio.WorkNewCoordinatorPreview{
		Action:       workNewCoordinatorAction,
		Title:        fmt.Sprintf("Start %s?", name),
		Lines:        lines,
		FirstMessage: first,
		Confirm:      "Start on this device",
		Form:         token,
		ExpiresAt:    expires,
		Loop:         loop,
		Name:         name,
		Project:      project,
		Route:        rt.ID,
		Base:         "main",
		BaseCommit:   "4f2a9c1e8b7d6a5f4e3d2c1b0a9f8e7d6c5b4a39",
		BaseAt:       baseAt,
		Worktree:     home + "/worktree",
		Commands:     []string{"looptender", "git", "gh", "node", "npm"},
		CommandPaths: []string{"/usr/local/bin/looptender", "/usr/bin/git", "/usr/local/bin/gh", "/usr/local/bin/node", "/usr/local/bin/npm"},
		Writable:     writable,
		Agreement:    preset,
		Report:       report,
		TalksTo:      talks,
		Lanes:        req.Lanes,
		Launches:     studio.WorkNewCoordinatorCaps{Today: c.coordinatorToday, MaxPerDay: workNewCoordinatorPerDay},
	}
	if rt.ID == "" {
		preview.Account, preview.Model, preview.Effort = rt.Account, rt.Model, rt.Effort
	}
	return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Preview: preview})
}

type pendingCoordinatorForm struct {
	expires time.Time
	plan    pendingWorkNewCoordinator
}

func (c *Core) ConfirmWorkNewCoordinator(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	if !c.person || c.changes == "off" || c.changes == "remote" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: workNewRefusal}
	}
	var req studio.WorkNewCoordinatorConfirmRequest
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || (req.Action != "" && req.Action != workNewCoordinatorAction) {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a coordinator launch confirmation."}
	}
	p, ok := c.coordinatorForms[form]
	delete(c.coordinatorForms, form)
	if !ok || c.now().After(p.expires) {
		c.mu.Unlock()
		return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Result: &studio.WorkNewCoordinatorResult{Outcome: "review_again", Retry: true, Text: "This review is no longer valid. Review the launch again; nothing was started."}})
	}
	if hold := c.coordinatorAdmission(true); hold != "" {
		c.mu.Unlock()
		return workNewCoordinatorRefused("", hold)
	}
	if c.coordinatorChanged {
		c.mu.Unlock()
		return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Result: &studio.WorkNewCoordinatorResult{Outcome: "review_again", Retry: true, Text: "Something shown in the review has changed since it was read. Review the launch again; nothing was started."}})
	}
	c.coordinatorToday++
	plan := p.plan
	c.coordinatorHomes[plan.loop] = true
	outcome := c.coordinatorOutcome
	c.mu.Unlock()
	switch outcome {
	case "uncertain":
		return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Result: &studio.WorkNewCoordinatorResult{Outcome: "uncertain", Loop: plan.loop, Text: "The start of " + plan.name + " could not be confirmed. The loop is held for you, nothing is retried, and the launch counts against today's cap."}})
	case "uncertain-unheld":
		return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Result: &studio.WorkNewCoordinatorResult{Outcome: "uncertain", Loop: plan.loop, Text: "The start of " + plan.name + " could not be confirmed, and the hold could not be written, so the loop is not held. Stop it with looptender stop -c '/home/example/.config/looptender/coordinators/" + plan.loop + "/setup/looptender.yaml' before anything else. Nothing is retried, and the launch counts against today's cap."}})
	case "failed":
		return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Result: &studio.WorkNewCoordinatorResult{Outcome: "failed", Loop: plan.loop, Text: "Preparing the Cortex memory failed (open /home/example/.config/looptender/cortex/projects/registry.json: permission denied). Nothing was started; the steps done so far are kept, and the launch counts against today's cap."}})
	}
	return workNewCoordinatorReply(studio.WorkNewCoordinatorReply{Result: &studio.WorkNewCoordinatorResult{Outcome: "done", Loop: plan.loop, Text: "The service manager took " + plan.name + "'s supervisor and it acknowledged starting. Its first turn is not confirmed yet; the loop's page shows it."}})
}

func (c *Core) SetCoordinatorOutcome(outcome string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.coordinatorOutcome = outcome
}

func (c *Core) SetCoordinatorChanged(changed bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.coordinatorChanged = changed
}

func (c *Core) SetCoordinatorTelegram(on bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.coordinatorTelegram = on
}
