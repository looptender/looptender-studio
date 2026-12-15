package studio

import (
	"strconv"
	"strings"
	"time"
)

const (
	loginResultFor = 10 * time.Minute
	loginStaleAt   = 24 * time.Hour
)

type LoginLineView struct {
	Key   string
	Text  string
	Check string
	Label string
	Tone  string
}

func loginRowText(l *AccountLogin, now time.Time) string {
	if l == nil {
		return ""
	}
	checked := "checked just now"
	if now.Sub(l.CheckedAt) >= time.Minute {
		checked = "checked " + age(now, l.CheckedAt) + " ago"
	}
	switch l.State {
	case "same_as":
		return "Same login as " + strings.Join(l.SameAs, ", ") + " · " + checked
	case "changed":
		text := "A different login than when checked on " + loginChangedDate(l)
		if len(l.SameAs) > 0 {
			text += "; same login as " + strings.Join(l.SameAs, ", ")
		}
		return text + " · " + checked
	}
	return "Login " + checked + " · no other entry has this login"
}

func loginResultPhrase(l *AccountLogin) string {
	switch l.State {
	case "same_as":
		return "same login as " + strings.Join(l.SameAs, ", ")
	case "changed":
		text := "a different login than when checked on " + loginChangedDate(l)
		if len(l.SameAs) > 0 {
			text += ", and the same login as " + strings.Join(l.SameAs, ", ")
		}
		return text
	}
	return "no other entry has this login"
}

func loginChangedDate(l *AccountLogin) string {
	if l.ChangedFrom == nil {
		return "an earlier check"
	}
	return l.ChangedFrom.Local().Format("Jan 2")
}

func loginShared(l *AccountLogin) string {
	if l == nil || len(l.SameAs) == 0 {
		return ""
	}
	return "usage shared with " + strings.Join(l.SameAs, ", ")
}

func buildLoginLines(g *AccountGroupView, byID map[string]Account, now time.Time) {
	if g.Provider != "claude-code" {
		return
	}
	var unchecked []string
	for _, v := range g.Accounts {
		a, ok := byID[v.ID]
		if !ok || v.ID == "" {
			continue
		}
		if a.Login == nil {
			unchecked = append(unchecked, a.ID)
		}
		if a.Use != "in_use" && !a.DefaultLogin {
			continue
		}
		base := "Not confirmed which login " + a.Label + " uses."
		if a.DefaultLogin {
			base = "Not confirmed which account the default login is."
		}
		line := LoginLineView{Key: "entry-" + a.ID, Check: a.ID, Label: "Check sign-in", Tone: "warn"}
		switch {
		case a.Login == nil:
			line.Text = base + " It was never checked."
		case now.Sub(a.Login.CheckedAt) < loginResultFor:
			when := "just now"
			if d := now.Sub(a.Login.CheckedAt); d >= time.Minute {
				when = age(now, a.Login.CheckedAt) + " ago"
			}
			line = LoginLineView{Key: line.Key, Text: "Checked " + a.Label + " " + when + ": " + loginResultPhrase(a.Login) + "."}
		case now.Sub(a.Login.CheckedAt) >= loginStaleAt:
			line.Text = base + " It was last checked " + age(now, a.Login.CheckedAt) + " ago."
		default:
			continue
		}
		g.LoginLines = append(g.LoginLines, line)
	}
	if len(unchecked) >= 2 {
		g.LoginLines = append(g.LoginLines, LoginLineView{
			Key:   "all-" + g.Provider,
			Text:  strconv.Itoa(len(unchecked)) + " entries not checked: they may share one login and one allowance.",
			Check: strings.Join(unchecked, ","),
			Label: "Check all",
			Tone:  "warn",
		})
	}
}
