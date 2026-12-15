package fixturecore

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type fixtureLogin struct {
	fingerprint string
	at          time.Time
	previous    *time.Time
}

func (c *Core) seedLogins() {
	now := c.now().UTC().Truncate(time.Second)
	c.loginAnswers = map[string]string{}
	c.loginFails = map[string]string{}
	c.logins = map[string]fixtureLogin{}
	for _, a := range c.accounts {
		if a.ID != "" {
			c.loginAnswers[a.ID] = "login-" + a.ID
		}
	}
	for _, id := range []string{"acct-1", "acct-2"} {
		if fp, ok := c.loginAnswers[id]; ok {
			c.logins[id] = fixtureLogin{fingerprint: fp, at: now.Add(-3 * time.Hour)}
		}
	}
	c.attachLogins()
}

func (c *Core) attachLogins() {
	for i := range c.accounts {
		a := &c.accounts[i]
		l, ok := c.logins[a.ID]
		if !ok || a.ID == "" {
			a.Login = nil
			continue
		}
		v := &studio.AccountLogin{State: "checked", Text: "Login checked " + l.at.Format("2006-01-02") + "; the same as no other entry.", CheckedAt: l.at}
		for _, o := range c.accounts {
			if o.ID != a.ID && o.Provider == a.Provider && c.logins[o.ID].fingerprint == l.fingerprint {
				v.SameAs = append(v.SameAs, o.Label)
			}
		}
		if len(v.SameAs) > 0 {
			v.State, v.Text = "same_as", "Same login as "+strings.Join(v.SameAs, ", ")+"."
		}
		if l.previous != nil {
			v.ChangedFrom = l.previous
			changed := "A different login than when checked on " + l.previous.Format("2006-01-02") + "."
			if v.State == "same_as" {
				v.Text = changed + " " + v.Text
			} else {
				v.State, v.Text = "changed", changed
			}
		}
		a.Login = v
	}
}

func (c *Core) ShareLogin(ids []string) {
	c.mu.Lock()
	if len(ids) > 0 {
		for _, id := range ids {
			c.loginAnswers[id] = "login-" + ids[0]
		}
	}
	c.mu.Unlock()
}

func (c *Core) FailLogin(id string) {
	c.mu.Lock()
	c.loginFails[id] = "the provider reports no login for this entry. Nothing was recorded."
	c.mu.Unlock()
}

func (c *Core) AgeLogin(id string, by time.Duration) {
	c.mu.Lock()
	if by < 0 {
		delete(c.logins, id)
	} else if fp, ok := c.loginAnswers[id]; ok {
		c.logins[id] = fixtureLogin{fingerprint: fp, at: c.now().UTC().Truncate(time.Second).Add(-by)}
	}
	c.attachLogins()
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) CheckAccount(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	var req studio.AccountRefreshRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Account == "" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "Invalid account check request."}
	}
	c.mu.Lock()
	if form != c.form {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	if !c.person || c.changes != "all" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session can check an account's sign-in."}
	}
	idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
	if idx < 0 {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
	}
	label := c.accounts[idx].Label
	if text, ok := c.loginFails[req.Account]; ok {
		c.mu.Unlock()
		return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "failed", Text: label + ": " + text}})
	}
	now := c.now().UTC().Truncate(time.Second)
	fp := c.loginAnswers[req.Account]
	if fp == "" {
		fp = "login-" + req.Account
	}
	next := fixtureLogin{fingerprint: fp, at: now}
	if old, ok := c.logins[req.Account]; ok {
		next.previous = old.previous
		if old.fingerprint != fp {
			at := old.at
			next.previous = &at
		}
	}
	c.logins[req.Account] = next
	c.attachLogins()
	c.mu.Unlock()
	c.broadcast()
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: "Checked the sign-in for " + label + "."}})
}
