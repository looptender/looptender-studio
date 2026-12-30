package fixturecore

import (
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const holdPersonOnly = "Only a person's local Studio session with changes enabled can change an account hold."

func holdAction(action string) bool {
	return action == "clear_account_hold" || action == "clear_provider_restriction" || action == "narrow_provider_restriction"
}

func validHoldRequest(req studio.AccountActionRequest, prepare bool) bool {
	if req.Enabled != nil || len(req.IDs) > 0 || req.ReservePercent != nil || req.Label != "" {
		return false
	}
	if !prepare {
		return req.Account == "" && req.Provider == ""
	}
	return (req.Account != "") == (req.Action != "clear_provider_restriction") && (req.Provider != "") == (req.Action != "clear_account_hold")
}

func holdName(h studio.AccountHold) string {
	if h.AccountLabel != "" {
		return h.AccountLabel
	}
	return h.Account
}

func (c *Core) SetAccountHolds(value string) {
	c.mu.Lock()
	since := c.now().UTC().Add(-3 * time.Hour)
	account := studio.AccountHold{Scope: "account", Provider: "claude-code", ProviderName: "Claude Code", Account: "acct-1", AccountLabel: "claude-a", Since: since, Signal: "billing_error, HTTP 402", SetBy: "signal", Loops: []string{"example-api", "example-docs"}, Can: []string{"clear"}}
	provider := studio.AccountHold{Scope: "provider", Provider: "claude-code", ProviderName: "Claude Code", Account: "acct-1", AccountLabel: "claude-a", Since: since, Signal: "permission_error, HTTP 403", Loops: []string{"example-api", "example-docs"}, Can: []string{"clear", "narrow"}}
	c.holds, c.holdsUnread = nil, false
	switch value {
	case "account":
		c.holds = []studio.AccountHold{account}
	case "provider":
		c.holds = []studio.AccountHold{provider}
	case "several":
		provider.SeveralRefused, provider.Can = true, []string{"clear"}
		provider.NarrowBlocked = "More than one account was refused, or a refused route stated none."
		c.holds = []studio.AccountHold{provider}
	case "unlisted":
		account.Account, account.AccountLabel, account.Loops = "00000000000000000000000000000001", "", []string{}
		c.holds = []studio.AccountHold{account}
	case "unread":
		c.holdsUnread = true
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) holdsLocked() []studio.AccountHold { return slices.Clone(c.holds) }

func (c *Core) holdFor(req studio.AccountActionRequest) (studio.AccountHold, bool) {
	for _, h := range c.holds {
		match := h.Scope == "provider" && h.Provider == req.Provider
		switch req.Action {
		case "clear_account_hold":
			match = h.Scope == "account" && h.Account == req.Account
		case "narrow_provider_restriction":
			match = match && h.Account == req.Account && slices.Contains(h.Can, "narrow")
		}
		if match {
			return h, true
		}
	}
	return studio.AccountHold{}, false
}

func (c *Core) applyHold(action string, h studio.AccountHold) bool {
	i := slices.IndexFunc(c.holds, func(x studio.AccountHold) bool { return reflect.DeepEqual(x, h) })
	if i < 0 {
		return false
	}
	c.holds = slices.Delete(slices.Clone(c.holds), i, i+1)
	if action == "narrow_provider_restriction" {
		h.Scope, h.SetBy, h.Can = "account", "person", []string{"clear"}
		c.holds = append(c.holds, h)
	}
	return true
}

func accountHoldReview(action string, h studio.AccountHold) (title, confirm, summary string, lines [][]studio.TextPart) {
	line := func(s string) []studio.TextPart { return []studio.TextPart{{T: s}} }
	name := holdName(h)
	if action == "narrow_provider_restriction" {
		return "Hold only " + name + "?", "Hold only this account", "Hold " + name + " instead of every " + h.ProviderName + " account.",
			[][]studio.TextPart{line("Loops on other " + h.ProviderName + " accounts can carry on after a resume."), line("Read the provider's message in the refused session first. Do this only when it is about this account's plan or billing.")}
	}
	if action == "clear_provider_restriction" {
		name = h.ProviderName
	}
	return "Clear the hold on " + name + "?", "Clear hold", "Let loops use " + name + " again after a resume.",
		[][]studio.TextPart{line(fmt.Sprintf("Loops waiting: %d. Each needs a resume.", len(h.Loops))), line("Fix the cause with the provider first. A new refusal holds it again.")}
}

func holdDone(action string, h studio.AccountHold) string {
	switch action {
	case "narrow_provider_restriction":
		return "Only " + holdName(h) + " is held now. Resume the waiting loops on other accounts."
	case "clear_provider_restriction":
		return "Cleared the hold on " + h.ProviderName + ". Resume the waiting loops."
	}
	return "Cleared the hold on " + holdName(h) + ". Resume the waiting loops."
}
