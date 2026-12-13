package fixturecore

import (
	"strings"

	"github.com/looptender/looptender-studio/studio"
)

const routerFirst = "Subscription switching moves a Claude Code session that uses the router to its next subscription first; this line applies when none has room."

var fixtureAtLimit = map[string]studio.AtLimit{
	"k-api":    {Kind: "next", Route: "Codex · gpt-5.3-codex", Provider: "codex", ProviderName: "Codex", OtherProvider: true, Early: "switch_at", EarlyAt: 85, Text: "next at 85%: Codex · gpt-5.3-codex · other provider", Detail: "At a limit it moves to the first route in list order that passes its check; this is the first one now. It moves before the limit, at 85% use (switch at)."},
	"k-docs":   {Kind: "next", Route: "Codex · gpt-5.3-codex", Provider: "codex", ProviderName: "Codex", OtherProvider: true, Text: "next: Codex · gpt-5.3-codex · other provider", Detail: "At a limit it moves to the first route in list order that passes its check; this is the first one now."},
	"k-site":   {Kind: "held", Text: "held · no move until resumed", Detail: "A held loop is not checked, so nothing moves until a person resumes it."},
	"k-held":   {Kind: "held", Text: "held · no move until resumed", Detail: "A held loop is not checked, so nothing moves until a person resumes it."},
	"k-batch":  {Kind: "waits", Why: "none_ready", Text: "waits for reset · none ready", Detail: "No other route passed its last check; it moves when one does. If the provider reports no reset time, it holds for you after one re-prompt."},
	"k-paused": {Kind: "held", Text: "held · no move until resumed", Detail: "A held loop is not checked, so nothing moves until a person resumes it."},
}

var noOtherRoute = studio.AtLimit{Kind: "waits", Why: "list_empty", Text: "waits for reset · no other route", Detail: "Its route list has no routes. If the provider reports no reset time, it holds for you after one re-prompt."}

func intPtr(v int) *int { return &v }

func (c *Core) atLimitLocked(l studio.Loop) *studio.AtLimit {
	a, ok := fixtureAtLimit[l.Key]
	if !ok {
		return nil
	}
	if c.standardMissing && l.RouteMode == "standard" && a.Kind != "held" && a.Kind != "stopped" {
		a = noOtherRoute
	}
	if c.switching && l.Provider == "claude-code" && a.Kind != "held" && a.Kind != "stopped" {
		a.Router, a.Text, a.Detail = true, "router, then "+a.Text, strings.TrimSpace(a.Detail+" "+routerFirst)
	}
	return &a
}

func (c *Core) routeOrderLoopsLocked() *int {
	n := 0
	for _, l := range c.loops {
		if !l.Archived && !l.Inactive && c.routeModeLocked(l) == "standard" {
			n++
		}
	}
	return &n
}

func (c *Core) routeModeLocked(l studio.Loop) string {
	if c.standardMissing && l.RouteMode == "standard" {
		return "none"
	}
	return l.RouteMode
}

func (c *Core) EmptyStandardRoutes() {
	c.mu.Lock()
	c.standardMissing = true
	c.defaultRouteOrder = true
	c.mu.Unlock()
	c.broadcast()
}
