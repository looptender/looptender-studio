package fixturecore

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

//go:embed limits-plan.example.json
var limitsPlanExampleJSON []byte

type fields = map[string]any

func (c *Core) SetLimitsPlan(value string) bool {
	if !slices.Contains([]string{"", "ready", "long", "many", "older", "failed", "partial", "empty", "headless", "watched", "core", "fable", "last-step", "later-step", "earlier-step"}, value) {
		return false
	}
	c.mu.Lock()
	c.limitsPlan = value
	c.mu.Unlock()
	return true
}

func planLimit(scope, label string, used int, resets time.Time, next bool) fields {
	out := fields{"scope": scope, "label": label}
	if used >= 0 {
		out["usedPercent"], out["resetsAt"] = used, resets
	}
	if next {
		out["next"] = true
	}
	return out
}

func planRoute(provider, providerName, model, modelName, effort, account string) fields {
	out := fields{
		"provider": provider, "providerName": providerName, "model": model, "modelName": modelName,
		"can":          fields{"seesLimit": "yes", "saysReset": "yes", "showsUsage": "sometimes", "movesAway": "yes", "takesOver": "yes", "resumesOwnSession": "yes", "lanes": "yes"},
		"accountLabel": account, "accountBy": "stated", "firstRoute": true, "permission": "full", "permissionText": "Full", "limits": []any{},
	}
	if effort != "" {
		out["effort"] = effort
	}
	return out
}

func planStep(now time.Time, rank int, route fields, kind, after string, ready bool) fields {
	delete(route, "firstRoute")
	delete(route, "can")
	route["rank"], route["kind"], route["after"], route["ready"], route["next"] = rank, kind, after, ready, ready && rank == 1
	route["lanes"] = fields{"what": "follow", "follow": true, "ownModel": false, "text": "Lanes follow."}
	route["check"] = fields{"result": "passed", "at": now.Add(-20 * time.Minute), "nextAt": now.Add(12 * time.Hour), "text": "Passed 20m ago."}
	route["reason"] = fields{"code": "ready", "text": "Ready; checked 20m ago."}
	if !ready {
		route["check"] = fields{"result": "never", "text": "Never checked."}
		route["reason"] = fields{"code": "never_checked", "text": "It has never been checked, and only a step that passed a check is used."}
	}
	return route
}

func planLoop(key, name, title, role, state, stateText, list, outcome, summary string) fields {
	return fields{
		"key": key, "name": name, "title": title, "role": role, "state": state, "stateText": stateText, "list": list, "outcome": outcome, "summary": summary,
		"gaps": []any{}, "steps": []any{}, "skipped": []any{}, "historyState": "known", "history": []any{},
		"triggers": fields{
			"moves": []any{fields{"code": "usage_limit", "text": "The provider reports that a usage limit is reached."}},
			"stays": []any{fields{"code": "reset_soon", "text": "A limit that resets within 30m: it waits, because a move costs more than the wait."}},
		},
		"return": fields{"by": "automatic", "text": "It goes back to what it ran first by itself, once that limit has reset and a check passes."},
	}
}

func (c *Core) planRunsIn(loop fields) {
	headless := func(route fields) fields {
		if route["provider"] == "codex" {
			return fields{"code": "codex_headless", "text": "Codex, headless"}
		}
		return fields{"code": "claude_headless", "text": "Claude Code, headless"}
	}
	now, _ := loop["now"].(fields)
	alone := c.limitsPlan == "headless" || loop["key"] == "k-mobile" || loop["role"] == "other"
	loop["runsIn"] = fields{"code": "bb_thread", "text": "BB thread"}
	if alone {
		loop["runsIn"] = headless(now)
	}
	now["runsIn"] = loop["runsIn"]
	for _, entry := range loop["steps"].([]any) {
		step := entry.(fields)
		step["runsIn"] = loop["runsIn"]
		if alone {
			step["kind"], step["runsIn"] = "headless", headless(step)
		}
	}
	if !alone {
		return
	}
	delete(loop, "caps")
	if loop["outcome"] == "next" {
		steps, skipped := loop["steps"].([]any), ""
		at := slices.IndexFunc(steps, func(s any) bool { return s.(fields)["next"] == true })
		if at > 0 {
			skipped = "step 1 is skipped (never checked), and "
		}
		loop["summary"] = "At a Claude limit: " + skipped + planWords(steps[max(at, 0)].(fields)) + " takes over in a session of its own, starting from a brief. Ready; checked 20m ago."
	}
}

func planWords(route fields) string {
	effort, _ := route["effort"].(string)
	return strings.TrimSpace(route["modelName"].(string) + " " + effort)
}

func planGap(code, text, action, label, command string) fields {
	do := fields{"code": action, "label": label}
	if command != "" {
		do["command"] = command
	}
	return fields{"code": code, "text": text, "action": do}
}

func (c *Core) limitsPlanDoc(identifiers bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limitsPlan == "older" {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "404 page not found"}
	}
	if c.limitsPlan == "failed" {
		return nil, &Refusal{Status: http.StatusInternalServerError, Text: "The plan could not be read."}
	}
	if c.limitsPlan == "core" {
		return bytes.Clone(limitsPlanExampleJSON), nil
	}
	now := c.now().UTC().Truncate(time.Second)
	resets, weekly := now.Add(160*time.Minute), now.Add(66*time.Hour)
	opus := func() fields {
		r := planRoute("claude-code", "Claude Code", "claude-opus-5-5", "Opus 5.5", "high", "claude-a")
		r["limits"] = []any{planLimit("model", "Opus weekly", 96, resets, true), planLimit("account", "Claude weekly", 76, weekly, false)}
		return r
	}
	if c.limitsPlan == "fable" {
		opus = func() fields {
			r := planRoute("claude-code", "Claude Code", "claude-fable-5-2", "Fable 5.2", "medium", "claude-a")
			r["limits"] = []any{planLimit("model", "Fable weekly", 96, resets, true), planLimit("account", "Claude weekly", 76, weekly, false)}
			return r
		}
	}
	claude := func(rank int, model, name, effort string) fields {
		return planStep(now, rank, planRoute("claude-code", "Claude Code", model, name, effort, "claude-b"), "same_conversation", "model", true)
	}
	codex := func(rank int, ready bool) fields {
		return planStep(now, rank, planRoute("codex", "Codex", "gpt-5.3-codex", "GPT-5.3-Codex", "high", "codex-a"), "new_conversation", "provider", ready)
	}
	standard := func() []any {
		return []any{codex(1, true), claude(2, "claude-sonnet-5-5", "Sonnet 5.5", "medium")}
	}
	caps := fields{"newConversations": fields{"used": 1, "max": 3}, "spacingMinutes": 60, "text": "1 of 3 new conversations used over the loop's life, started at least 1h apart."}

	api := planLoop("k-api", "example-api", "Example API · Coordinator", "coordinator", "working", "Working.", "default", "next",
		"At a Claude limit: Codex GPT-5.3-Codex high takes over in a new conversation. Ready; checked 20m ago.")
	api["now"], api["caps"], api["steps"] = opus(), caps, standard()
	api["history"] = []any{fields{"at": now.Add(-50 * time.Hour), "kind": "move", "from": "Sonnet 5.5 medium", "to": "Opus 5.5 high", "text": "From Sonnet 5.5 medium to Opus 5.5 high, because a person moved it."}}

	mobile := planLoop("k-mobile", "example-mobile", "Example mobile · Coordinator", "coordinator", "idle", "Idle.", "own", "next",
		"At a Claude limit: Sonnet 5.5 medium takes over in the same conversation. Ready; checked 20m ago.")
	mobile["now"], mobile["caps"] = planRoute("claude-code", "Claude Code", "claude-opus-5-5", "Opus 5.5", "medium", "claude-a"), caps
	mobile["steps"] = []any{claude(1, "claude-sonnet-5-5", "Sonnet 5.5", "medium"), claude(2, "claude-sonnet-5-5", "Sonnet 5.5", "low"), claude(3, "claude-haiku-5-5", "Haiku 5.5", ""), codex(4, true)}

	if c.limitsPlan == "fable" {
		mobile["now"] = planRoute("claude-code", "Claude Code", "claude-opus-5-6", "Opus 5.6", "medium", "claude-a")
		api["history"] = []any{}
	}
	if at := map[string]int{"later-step": 4, "earlier-step": 1}[c.limitsPlan]; at > 0 {
		steps := mobile["steps"].([]any)
		step, words := steps[at-1].(fields), "Codex GPT-5.3-Codex high"
		if at == 1 {
			words = "Claude Code Sonnet 5.5 medium"
			step["next"], steps[1].(fields)["next"] = false, true
		}
		step["ready"], step["check"], step["reason"] = false, fields{"result": "never", "text": "Never checked."}, fields{"code": "never_checked", "text": "It has never been checked, and only a step that passed a check is used."}
		gap := planGap("never_checked", fmt.Sprintf("Step %d (%s): it has never been checked, and only a step that passed a check is used.", at, words), "check_now", "Check it now. A check is one small real request.", "looptender fallbacks check --loop example-mobile")
		gap["step"] = at
		mobile["gaps"] = []any{gap}
	}

	loops := []any{api, mobile}
	if c.limitsPlan != "ready" && c.limitsPlan != "empty" {
		docs := planLoop("k-docs", "example-docs", "Example docs · Coordinator", "coordinator", "working", "Working.", "own", "waits",
			"At a Claude limit: it waits for the reset, because none of its fallbacks can take over now.")
		docs["now"], docs["steps"], docs["caps"] = planRoute("claude-code", "Claude Code", "claude-sonnet-5-5", "Sonnet 5.5", "medium", "claude-a"), []any{codex(1, false)}, caps
		docs["now"].(fields)["limits"] = []any{planLimit("account", "Claude weekly", 76, weekly, true)}
		if c.limitsPlan == "fable" {
			docs["now"] = opus()
		}
		docs["now"].(fields)["permission"], docs["now"].(fields)["permissionText"] = "accept-edits", "accept-edits"
		docs["gaps"] = []any{planGap("never_checked", "Step 1 (Codex GPT-5.3-Codex high): it has never been checked, and only a step that passed a check is used.", "check_now", "Check it now. A check is one small real request.", "looptender fallbacks check --loop example-docs")}

		billing := planLoop("k-billing", "example-billing", "Example billing · Coordinator", "coordinator", "working", "Working.", "none", "waits",
			"At a Claude limit: it waits for the reset. No fallbacks are set up.")
		billing["now"] = opus()
		billing["gaps"] = []any{planGap("no_fallback", "No fallbacks are set up, so at a limit it waits for the reset.", "add_step", "Add a step that draws on another limit.", "looptender fallbacks add --loop example-billing")}

		site := planLoop("k-site", "example-site-coordinator-2", "Example-site · Coordinator", "coordinator", "held", "Held for a person, so nothing moves until someone resumes it.", "default", "held",
			"At a Claude limit: nothing moves. Held for a person, so nothing moves until someone resumes it.")
		site["now"], site["stateSince"], site["steps"] = opus(), now.Add(-41*time.Hour), standard()
		for _, entry := range site["steps"].([]any) {
			step := entry.(fields)
			step["ready"], step["next"] = false, false
			step["reason"] = fields{"code": "passed", "text": "Its last check passed 20m ago, but nothing moves to it now."}
		}
		site["gaps"] = []any{planGap("held", "Held for a person, so nothing moves until someone resumes it.", "resume", "Resume it in Studio when it should carry on.", "")}

		if c.limitsPlan == "last-step" {
			billing["list"], billing["summary"] = "own", "At a Codex limit: it waits for the reset, because none of its fallbacks can take over now."
			billing["now"] = planRoute("codex", "Codex", "gpt-5.3-codex", "GPT-5.3-Codex", "high", "codex-a")
			skipped := planRoute("codex", "Codex", "gpt-5.3-codex", "GPT-5.3-Codex", "high", "codex-a")
			billing["skipped"] = []any{fields{"provider": "codex", "providerName": "Codex", "model": skipped["model"], "modelName": skipped["modelName"], "effort": "high", "code": "in_use_now", "text": "It runs on this one now."}}
			billing["gaps"] = []any{planGap("no_fallback", "None of its fallbacks can be used, so at a limit nothing takes over.", "add_step", "Add a step that draws on another limit.", "looptender fallbacks add --loop example-billing")}
		}

		loops = []any{api, mobile, docs, site, billing}
	}
	if c.limitsPlan == "long" {
		long := planLoop("k-long", "example-long", "Example internationalisation and accessibility review · Coordinator", "coordinator", "working", "Working.", "own", "next", "At a Claude limit: a fallback takes over.")
		long["now"] = opus()
		steps := []any{}
		for i := range 7 {
			steps = append(steps, claude(i+1, fmt.Sprintf("example-organisation/example-model-with-a-long-name-%d", i+1), "", "extra high"))
		}
		long["steps"] = steps
		loops = append(loops, long)
	}
	others := 1
	if c.limitsPlan == "many" {
		others = 6
	}
	if c.limitsPlan == "ready" {
		others = 0
	}
	if c.limitsPlan == "empty" {
		loops, others = []any{}, 0
	}
	for i := range others {
		key, name, title := "k-batch", "example-batch", "Nightly report"
		if i > 0 {
			key, name, title = fmt.Sprintf("k-job-%d", i), fmt.Sprintf("example-job-%d", i), fmt.Sprintf("Example job %d", i)
		}
		job := planLoop(key, name, title, "other", "waiting", "Waiting for a usage limit to reset.", "none", "waits", "At a Codex limit: it waits for the reset. No fallbacks are set up.")
		job["now"] = planRoute("codex", "Codex", "gpt-5.3-codex", "GPT-5.3-Codex", "high", "codex-a")
		job["now"].(fields)["limits"] = []any{fields{"scope": "account", "label": "Codex weekly", "resetsAt": resets, "reached": true, "next": true}}
		if i > 0 {
			job["state"], job["stateText"], job["list"], job["outcome"] = "idle", "Idle.", "own", "next"
			job["steps"], job["summary"] = []any{claude(1, "claude-sonnet-5-5", "Sonnet 5.5", "medium")}, "At a Codex limit: Sonnet 5.5 medium takes over. Ready; checked 20m ago."
			job["now"].(fields)["limits"] = []any{}
			loops = append(loops, job)
			continue
		}
		job["gaps"] = []any{planGap("no_fallback", "No fallbacks are set up, so at a limit it waits for the reset.", "add_step", "Add a step that draws on another limit.", "looptender fallbacks add --loop "+name)}
		loops = append(loops, job)
	}
	c.applySavedLimits(now, loops)
	for _, entry := range loops {
		loop := entry.(fields)
		key := loop["key"].(string)
		if c.limitsBack[key] == "person" || c.limitsSetup == "back" && c.limitsBack[key] == "" && (key == "k-api" || key == "k-mobile") {
			loop["return"] = fields{"by": "person", "text": "It stays where it moved until a person moves it back."}
			if c.limitsBack[key] == "" {
				text := "It moves at a limit but does not come back: it stays where it moved until a person moves it back, and nobody has chosen that."
				gap := planGap("does_not_come_back", text, "set_going_back", "Let it go back by itself after the reset, or choose that it stays.", "looptender limits set --loop example-api --go-back automatic")
				if key == "k-mobile" {
					gap = planGap("does_not_come_back", text+" "+backWhy, "edit_config", backFix, "")
				}
				loop["gaps"] = append(loop["gaps"].([]any), gap)
			}
		}
	}
	for _, entry := range loops {
		c.planRunsIn(entry.(fields))
	}
	if c.limitsPlan == "watched" || c.limitsPlan == "fable" {
		seen := planLoop("k-watched", "example-editor", "Example editor · Coordinator", "coordinator", "watched", "Looptender can see this session but cannot move it.", "not_possible", "waits", "At a Claude limit: nothing moves. Looptender can see this session but cannot move it.")
		seen["now"] = opus()
		seen["runsIn"] = fields{"code": "watched", "text": "Another app, watched through sessionpipe"}
		seen["now"].(fields)["runsIn"] = seen["runsIn"]
		seen["gaps"] = []any{planGap("watched", "Looptender can see this session but cannot move it.", "none", "To give this work fallbacks, start it as a loop Looptender runs itself.", "")}
		loops = append(loops, seen)
	}
	doc := fields{
		"schemaVersion": 1, "readAt": now, "identifiers": identifiers && c.changes != "remote", "complete": true,
		"default": fields{"state": "ok", "followers": 3}, "notShown": fields{"archived": 1, "off": 1, "completed": 0, "loops": []any{
			fields{"key": "k-old", "name": "example-old", "title": "example-old", "state": "off"},
			fields{"key": "k-past", "name": "example-past", "title": "Example past · Coordinator", "state": "archived"},
		}},
		"summary": fmt.Sprintf("%d loops.", len(loops)), "loops": loops,
		"basis": "This is what is known now. The check at the limit decides: it tries a step once more before moving to it, and goes on to the next one if that fails.",
	}
	if c.limitsPlan == "partial" {
		doc["complete"], doc["problem"] = false, "Reading stopped before every coordinator was read."
	}
	return json.Marshal(doc)
}
