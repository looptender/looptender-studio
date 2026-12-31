package fixturecore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

type limitsStep struct {
	Account    string       `json:"account,omitempty"`
	Provider   string       `json:"provider"`
	Model      string       `json:"model"`
	Effort     string       `json:"effort,omitempty"`
	Kind       string       `json:"kind,omitempty"`
	Permission string       `json:"permission,omitempty"`
	Off        bool         `json:"off,omitempty"`
	Lanes      *limitsLanes `json:"lanes,omitempty"`
}

type limitsLanes struct {
	Keep       bool   `json:"keep,omitempty"`
	Model      string `json:"model,omitempty"`
	Effort     string `json:"effort,omitempty"`
	Permission string `json:"permission,omitempty"`
}

type limitsPending struct {
	loops   []string
	changes map[string]string
	titles  map[string]string
	steps   []limitsStep
	checks  map[string]int
	expires time.Time
	check   bool
}

type limitsSavedList struct {
	steps   []limitsStep
	checked bool
}

type limitsSeen struct {
	Key, Title, State string
	Now               limitsStep
	Steps             []limitsStep
}

var limitsNames = map[string]string{
	"claude-opus-5-6": "Opus 5.6", "claude-opus-5-5": "Opus 5.5", "claude-sonnet-5-5": "Sonnet 5.5", "claude-haiku-5-5": "Haiku 5.5",
	"gpt-6.3-astra": "GPT-6.3-Astra", "gpt-5.3-codex": "GPT-5.3-Codex",
}

func (s limitsStep) name() string {
	if name := limitsNames[s.Model]; name != "" {
		return name
	}
	return s.Model
}

func (s limitsStep) words() string {
	return strings.TrimSpace(s.name() + " " + s.Effort)
}

func usedSteps(now limitsStep, steps []limitsStep) []limitsStep {
	var out []limitsStep
	for _, s := range steps {
		if !s.Off && s.words() != now.words() {
			out = append(out, s)
		}
	}
	return out
}

func alreadyOn(now limitsStep, steps []limitsStep) string {
	next := usedSteps(now, steps)
	if len(next) == 0 {
		return "Already on " + now.name() + ", so nothing takes over."
	}
	if next[0].Provider == "codex" {
		return "Already on " + now.name() + ", so next is Codex."
	}
	return "Already on " + now.name() + ", so next is " + next[0].words() + "."
}

func (s limitsStep) said() string {
	if s.Provider == "codex" {
		return "Codex " + s.words()
	}
	return s.words()
}

func (c *Core) SetLimitsSetup(value string) bool {
	if !slices.Contains([]string{"", "refused", "unknown", "changed", "check-failed"}, value) {
		return false
	}
	c.mu.Lock()
	c.limitsSetup = value
	c.mu.Unlock()
	return true
}

func limitsRefusal(status int, code, text string) error {
	raw, _ := json.Marshal(fields{"error": text, "code": code})
	return &Refusal{Status: status, Text: string(raw)}
}

func joinSteps(steps []limitsStep) string {
	var words []string
	for _, s := range steps {
		if !s.Off {
			words = append(words, s.said())
		}
	}
	return strings.Join(words, ", then ")
}

func limitsNamesLine(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (c *Core) seenLoops() (map[string]limitsSeen, error) {
	raw, err := c.limitsPlanDoc(true)
	if err != nil {
		return nil, err
	}
	var doc struct{ Loops []limitsSeen }
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]limitsSeen{}
	for _, l := range doc.Loops {
		out[l.Key] = l
	}
	return out, nil
}

func (c *Core) prepareLimits(body json.RawMessage, form string) (json.RawMessage, error) {
	var req struct {
		Loops   []string     `json:"loops"`
		Steps   []limitsStep `json:"steps"`
		Default bool         `json:"default"`
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil {
		return nil, limitsRefusal(http.StatusBadRequest, "not_understood", "This list could not be read. Nothing was changed.")
	}
	if len(req.Loops) == 0 || len(req.Steps) == 0 {
		return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", "Choose at least one coordinator and one step. Nothing was changed.")
	}
	seen, err := c.seenLoops()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form {
		return nil, limitsRefusal(http.StatusForbidden, "session", "This page is out of date. Reload it.")
	}
	pending := limitsPending{loops: req.Loops, changes: map[string]string{}, titles: map[string]string{}, checks: map[string]int{}, steps: req.Steps, expires: c.now().Add(10 * time.Minute)}
	rows, stays, more, can := []any{}, []string{}, []string{}, false
	asked := slices.ContainsFunc(req.Steps, func(s limitsStep) bool { return !s.Off && s.Permission == "full" })
	for i, key := range req.Loops {
		l, ok := seen[key]
		if !ok {
			return nil, limitsRefusal(http.StatusNotFound, "unknown_loop", "One of these coordinators is not here any more.")
		}
		before, after := joinSteps(l.Steps), joinSteps(req.Steps)
		had := "Had " + before + "."
		if before == "" {
			had = "Had no fallbacks."
		}
		change, text := "changed", had
		switch {
		case l.State == "watched":
			change, text = "refused", "Looptender can see this session but cannot move it."
		case c.limitsSetup == "refused" && i == 0:
			change, text = "refused", "It is archived, or another coordinator carries on its work."
		case before == after:
			change, text = "same", "Already set this way."
		case slices.ContainsFunc(req.Steps, func(s limitsStep) bool { return s.words() == l.Now.words() }):
			text = had + " " + alreadyOn(l.Now, req.Steps)
		}
		pending.changes[key], pending.titles[key], pending.checks[key] = change, l.Title, len(usedSteps(l.Now, req.Steps))
		if change == "changed" {
			can = true
			switch name := strings.TrimSuffix(l.Title, " · Coordinator"); {
			case l.Now.Permission == "full":
				stays = append(stays, name)
			case asked:
				more = append(more, name)
			}
		}
		rows = append(rows, fields{"key": key, "title": l.Title, "change": change, "before": before, "after": after, "text": text})
	}
	allows := []any{}
	if slices.ContainsFunc(req.Steps, func(s limitsStep) bool { return s.Provider == "codex" }) {
		allows = append(allows, fields{"code": "new_conversation", "title": "Starts new conversations on Codex.", "text": "At most 3 per coordinator, an hour apart."})
	}
	if len(stays) > 0 {
		allows = append(allows, fields{"code": "full_permission", "title": "Full permission stays for " + limitsNamesLine(stays) + ":", "text": "any file, any command, without asking."})
	}
	if len(more) > 0 {
		allows = append(allows, fields{"code": "full_permission", "title": "Full permission, more than now, for " + limitsNamesLine(more) + ":", "text": "any file, any command, without asking."})
	}
	notes := []string{}
	for i, s := range req.Steps {
		switch {
		case s.Off:
			notes = append(notes, fmt.Sprintf("Step %d is off.", i+1))
		case s.Provider == "claude-code" || s.Lanes != nil && s.Lanes.Keep:
			notes = append(notes, fmt.Sprintf("Step %d: lanes stay on their own model at this step for now.", i+1))
		case s.Lanes != nil && s.Lanes.Model != "":
			notes = append(notes, fmt.Sprintf("Step %d: lanes go to %s.", i+1, limitsStep{Model: s.Lanes.Model, Effort: s.Lanes.Effort}.words()))
		default:
			notes = append(notes, fmt.Sprintf("Step %d: lanes go to it too.", i+1))
		}
	}
	reply := fields{"schemaVersion": 1, "preview": fields{
		"lead": joinSteps(req.Steps), "notes": notes, "loops": rows, "allows": allows, "can": can || req.Default,
		"default": fields{"change": "changed", "text": "Changes the default list, which Example-site also follows.", "followers": []string{"Example-site · Coordinator"}},
	}}
	if !can && !req.Default {
		return json.Marshal(reply)
	}
	c.limitsSeq++
	id := fmt.Sprintf("limits-%d", c.limitsSeq)
	c.limitsPendings[id] = pending
	reply["confirmation"], reply["expiresAt"] = id, pending.expires
	return json.Marshal(reply)
}

func (c *Core) takeLimits(body json.RawMessage, form string, check bool) (limitsPending, error) {
	var req struct{ Confirmation string }
	_ = json.Unmarshal(body, &req)
	p, ok := c.limitsPendings[req.Confirmation]
	delete(c.limitsPendings, req.Confirmation)
	if form != c.form {
		return p, limitsRefusal(http.StatusForbidden, "session", "This page is out of date. Reload it.")
	}
	if !ok || p.check != check || c.now().After(p.expires) {
		return p, limitsRefusal(http.StatusConflict, "expired", "This review expired or was already used. Review again; nothing was changed.")
	}
	return p, nil
}

func (c *Core) confirmLimits(body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.takeLimits(body, form, false)
	if err != nil {
		return nil, err
	}
	if c.limitsSetup == "changed" {
		c.limitsSetup = ""
		return nil, limitsRefusal(http.StatusConflict, "changed", "Something changed since this review. Nothing was changed; review again.")
	}
	results, saved, requests := []any{}, []string{}, 0
	for i, key := range p.loops {
		outcome, text := "saved", "Saved. Not checked yet."
		switch {
		case p.changes[key] == "refused":
			outcome, text = "refused", "Not saved."
		case p.changes[key] == "same":
			outcome, text = "unchanged", "No change."
		case c.limitsSetup == "unknown" && i == 0:
			outcome, text = "unknown", "Looptender cannot tell whether this was saved. Look at the list before trying again."
		default:
			saved = append(saved, key)
			requests += p.checks[key]
			c.limitsSaved[key] = &limitsSavedList{steps: p.steps}
		}
		results = append(results, fields{"key": key, "title": p.titles[key], "outcome": outcome, "text": text})
	}
	out := fields{"results": results, "summary": "When a limit hits: " + joinSteps(p.steps) + "."}
	if len(saved) > 0 {
		out["check"] = fields{"loops": saved, "requests": requests, "text": fmt.Sprintf("Only a checked step is used. Each coordinator checks its own steps: %d small real requests in all.", requests)}
	}
	return json.Marshal(out)
}

func (c *Core) prepareLimitsCheck(body json.RawMessage, form string) (json.RawMessage, error) {
	var req struct{ Loops []string }
	_ = json.Unmarshal(body, &req)
	seen, err := c.seenLoops()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form || len(req.Loops) == 0 {
		return nil, limitsRefusal(http.StatusForbidden, "session", "This page is out of date. Reload it.")
	}
	titles := map[string]string{}
	for _, key := range req.Loops {
		titles[key] = seen[key].Title
	}
	c.limitsSeq++
	id := fmt.Sprintf("limits-%d", c.limitsSeq)
	c.limitsPendings[id] = limitsPending{loops: req.Loops, titles: titles, expires: c.now().Add(10 * time.Minute), check: true}
	return json.Marshal(fields{"confirmation": id, "text": "One small real request per step."})
}

func (c *Core) confirmLimitsCheck(body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.takeLimits(body, form, true)
	if err != nil {
		return nil, err
	}
	results := []any{}
	for i, key := range p.loops {
		outcome, text := "passed", "Ready"
		if c.limitsSetup == "check-failed" && i == 0 {
			outcome, text = "failed", "Codex did not accept the model."
		} else if saved := c.limitsSaved[key]; saved != nil {
			saved.checked = true
		}
		results = append(results, fields{"key": key, "title": p.titles[key], "outcome": outcome, "text": text})
	}
	return json.Marshal(fields{"results": results})
}

func (c *Core) applySavedLimits(now time.Time, loops []any) {
	for _, entry := range loops {
		loop := entry.(fields)
		saved := c.limitsSaved[loop["key"].(string)]
		if saved == nil {
			continue
		}
		route := loop["now"].(fields)
		effort, _ := route["effort"].(string)
		used := usedSteps(limitsStep{Model: route["model"].(string), Effort: effort}, saved.steps)
		if len(used) == 0 {
			continue
		}
		steps := []any{}
		for i, s := range used {
			provider, kind, after := "Claude Code", "same_conversation", "model"
			if s.Provider == "codex" {
				provider, kind, after = "Codex", "new_conversation", "provider"
			}
			to := planRoute(s.Provider, provider, s.Model, limitsNames[s.Model], s.Effort, "claude-a")
			to["permission"], to["permissionText"] = route["permission"], route["permissionText"]
			if s.Permission == "full" {
				to["permission"], to["permissionText"] = "full", "Full"
			}
			steps = append(steps, planStep(now, i+1, to, kind, after, saved.checked))
		}
		loop["steps"], loop["list"] = steps, "own"
		if loop["state"] == "held" {
			continue
		}
		loop["gaps"], loop["outcome"], loop["summary"] = []any{}, "next", "At a limit: "+used[0].said()+" takes over. Ready; checked 1m ago."
		if !saved.checked {
			loop["outcome"], loop["summary"] = "waits", "At a limit: it waits for the reset, because none of its fallbacks was checked."
			loop["gaps"] = []any{planGap("never_checked", "Step 1 has never been checked, and only a step that passed a check is used.", "check_now", "Check it now. A check is one small real request.", "")}
		}
	}
}
