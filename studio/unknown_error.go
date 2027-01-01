package studio

import (
	"regexp"
	"slices"
	"strings"
	"time"
)

type UnknownErrorView struct {
	Key          string
	Loop         string
	InternalName string
	Question     string
	Route        string
	Usage        string
	UsageAt      string
	UsageAtText  string
	UsageAfter   string
	Facts        []string
	Offer        bool
	LikelyLimit  bool
	TryAgain     bool
}

var questionID = regexp.MustCompile(`^q_[0-9a-f]{32}$`)

func buildUnknownError(l Loop) *UnknownErrorView {
	e := l.UnknownError
	if e == nil {
		return nil
	}
	v := &UnknownErrorView{
		Key:          l.Key,
		Loop:         l.Name,
		InternalName: l.InternalName,
		Question:     e.Question,
		Route:        e.RouteText,
		Usage:        e.UsageText,
		LikelyLimit:  e.LooksLikeALimit,
		TryAgain:     slices.Contains(l.Can, "resume"),
		Offer:        slices.Contains(e.Answers, "as_limit") && slices.Contains(l.Can, "resume") && questionID.MatchString(e.Question),
	}
	if e.ResetsAt != nil {
		at := e.ResetsAt.UTC()
		if before, after, found := strings.Cut(e.UsageText, at.Format(time.RFC3339)); found {
			v.Usage, v.UsageAfter = before, after
			v.UsageAt, v.UsageAtText = at.Format(time.RFC3339), at.Format("2 Jan 15:04 UTC")
		}
	}
	for _, f := range []struct{ label, value string }{{"HTTP ", e.HTTPStatus}, {"code ", e.Code}, {"", words(e.Category)}, {"exit ", e.ExitCode}} {
		if strings.TrimSpace(f.value) != "" {
			v.Facts = append(v.Facts, f.label+f.value)
		}
	}
	return v
}

func actionsBesideTheQuestion(l Loop) []ActionView {
	actions := loopActions(l)
	if l.UnknownError == nil {
		return actions
	}
	return slices.DeleteFunc(actions, func(a ActionView) bool { return a.Action == "resume" })
}

func atLimitBesideTheQuestion(l Loop, notes *noteSet) *AtLimitView {
	if l.UnknownError != nil {
		return nil
	}
	return buildAtLimit(l.AtLimit, notes)
}
