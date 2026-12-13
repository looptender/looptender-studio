package fixturecore

import (
	"strings"

	"github.com/looptender/looptender-studio/studio"
)

const routerFirst = "Subscription switching serves this session's login folder, so the router moves it to the next Claude Code subscription with room first; this line applies when none has room."

var fixtureAtLimit = map[string]studio.AtLimit{
	"k-api":    {Kind: "next", Route: "Codex · gpt-5.3-codex", Provider: "codex", ProviderName: "Codex", OtherProvider: true, Early: "switch_at", EarlyAt: 85, Text: "next at 85%: Codex · gpt-5.3-codex · other provider", Detail: "At a limit it moves to the first route in list order that passes its check; this is the first one now. It moves before the limit, at 85% use (switch at)."},
	"k-docs":   {Kind: "next", Route: "Codex · gpt-5.3-codex", Provider: "codex", ProviderName: "Codex", OtherProvider: true, Text: "next: Codex · gpt-5.3-codex · other provider", Detail: "At a limit it moves to the first route in list order that passes its check; this is the first one now."},
	"k-site":   {Kind: "held", Text: "held · no move until resumed", Detail: "A held loop is still checked, but it sends nothing and moves nowhere until a person resumes it."},
	"k-held":   {Kind: "held", Text: "held · no move until resumed", Detail: "A held loop is still checked, but it sends nothing and moves nowhere until a person resumes it."},
	"k-batch":  {Kind: "waits", Why: "none_ready", Text: "waits for reset · none ready", Detail: "No other route passed its last check; it moves when one does. If the provider reports no reset time, it holds for you after one re-prompt."},
	"k-paused": {Kind: "held", Text: "held · no move until resumed", Detail: "A held loop is still checked, but it sends nothing and moves nowhere until a person resumes it."},
}

var noOtherRoute = studio.AtLimit{Kind: "waits", Why: "list_empty", Text: "waits for reset · no other route", Detail: "Its route list has no routes. If the provider reports no reset time, it holds for you after one re-prompt."}

var newThreadCapUsed = studio.AtLimit{Kind: "holds", Why: "new_thread_cap", Text: "holds for you · new-thread cap used", Detail: "The only ready routes start a new BB thread, and this loop has used its new-thread cap (limits.max_new_threads), so it holds for you."}

func intPtr(v int) *int { return &v }

func (c *Core) atLimitLocked(l studio.Loop) *studio.AtLimit {
	a, ok := fixtureAtLimit[l.Key]
	if !ok {
		return nil
	}
	if (c.standardMissing || c.standardEmpty) && l.RouteMode == "standard" && a.Kind != "held" && a.Kind != "stopped" {
		a = noOtherRoute
	}
	if c.newThreadCapUsed && l.Key == "k-api" {
		a = newThreadCapUsed
	}
	if c.switching && l.Provider == "claude-code" && a.Kind != "held" && a.Kind != "stopped" {
		a.Router, a.Detail = true, strings.TrimSpace(a.Detail+" "+routerFirst)
	}
	return &a
}

func (c *Core) routeOrderLoopsLocked() *int {
	n := 0
	for _, l := range c.loops {
		if !l.Archived && !l.Inactive && l.RouteMode == "standard" {
			n++
		}
	}
	return &n
}

func (c *Core) EmptyStandardRoutes() {
	c.mu.Lock()
	c.standardMissing = true
	c.defaultRouteOrder = true
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) EmptyWrittenStandardRoutes() {
	c.mu.Lock()
	c.standardEmpty = true
	c.defaultRouteOrder = true
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) UseNewThreadCap() {
	c.mu.Lock()
	c.newThreadCapUsed = true
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) SetSwitching(on bool) {
	c.mu.Lock()
	c.switching = on
	c.routerService = c.routerService || on
	c.accountsRevision++
	c.mu.Unlock()
	c.broadcast()
}
