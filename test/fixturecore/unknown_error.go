package fixturecore

import (
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const (
	unknownErrorQuestion = "q_00000000000000000000000000000001"
	unknownErrorNext     = "q_00000000000000000000000000000002"
	unknownErrorLoop     = "k-site"
)

func (c *Core) SetUnknownError(value string) {
	c.mu.Lock()
	now := c.now().UTC().Truncate(time.Second)
	loop := &c.loops[c.loopIndex(unknownErrorLoop)]
	if value == "replaced" || value == "closed" || value == "unsaved" || value == "window-reset" {
		c.unknownErrorUnsaved = value == "unsaved"
		if e := loop.UnknownError; e != nil && value == "window-reset" {
			next := *e
			next.ResetsAt = at(now.Add(-time.Minute))
			loop.UnknownError = &next
		}
		if value == "replaced" && loop.UnknownError != nil {
			next := *loop.UnknownError
			next.Question = unknownErrorNext
			loop.UnknownError = &next
		}
		if value == "closed" {
			loop.UnknownError = nil
		}
		c.mu.Unlock()
		return
	}
	loop.UnknownError, c.unknownErrorUnsaved = nil, false
	reset := now.Add(3*time.Hour + 20*time.Minute)
	e := &studio.UnknownError{
		Question:  unknownErrorQuestion,
		RaisedAt:  now.Add(-12 * time.Minute),
		RouteText: "Claude Code · claude-opus-5-5",
		Answers:   []string{"as_limit", "try_again", "leave_held"},
	}
	switch value {
	case "limit":
		e.Code, e.HTTPStatus, e.LooksLikeALimit = "example_new_code", "429", true
		e.UsedPercent, e.ResetsAt = "100", &reset
		e.UsageText = "100% used in the weekly window, which resets at " + reset.Format(time.RFC3339) + ". It looks like a limit."
	case "unread":
		e.Code, e.ExitCode = "example_error", "1"
		e.UsageNotRead = "timed_out"
		e.UsageText = "Usage not read (timed out)."
	case "not-offered":
		e.UsedPercent, e.ResetsAt = "12", &reset
		e.UsageText = "12% used in the 5-hour window, which resets at " + reset.Format(time.RFC3339) + "."
		e.Answers = []string{"try_again", "leave_held"}
	case "no-fields":
		e.UsageNotRead = "timed_out"
		e.UsageText = "Usage not read (timed out)."
	default:
		e = nil
	}
	loop.UnknownError = e
	loop.Reason = "Its own thread asked for a person."
	if e != nil {
		loop.Reason = "Looptender does not recognise this error."
	}
	for i := range c.needs {
		if c.needs[i].Key == unknownErrorLoop {
			c.needs[i].Reason = loop.Reason
			c.needs[i].Note, c.needs[i].Waiting, c.needs[i].By = "", "held", "check"
			c.needs[i].Since = at(now.Add(-12 * time.Minute))
		}
	}
	c.mu.Unlock()
	c.broadcast()
}

func asLimitOf(body json.RawMessage) string {
	var req studio.ActionRequest
	if json.Unmarshal(body, &req) != nil {
		return ""
	}
	return req.AsLimit
}

func asLimitRefusal(loop studio.Loop, question string, now time.Time) *studio.Result {
	switch e := loop.UnknownError; {
	case e == nil || e.Question != question:
		return &studio.Result{Outcome: "refused", Code: "question_changed", Retry: true, Text: "The question you answered is closed or another one is open now. Nothing was changed. Read the loop again."}
	case !slices.Contains(e.Answers, "as_limit"):
		return &studio.Result{Outcome: "refused", Code: "as_limit_not_offered", Text: "This question cannot be answered as a limit: nothing the loop is configured with would help. Nothing was changed."}
	case e.LooksLikeALimit && e.ResetsAt != nil && !e.ResetsAt.After(now):
		return &studio.Result{Outcome: "refused", Code: "window_reset", Text: "That window has reset. Try again instead. Nothing was changed."}
	}
	return nil
}

func asLimitLines(e studio.UnknownError) [][]studio.TextPart {
	next := []studio.TextPart{{T: "The next check does the first of these that is possible: it steps down to a weaker model on the same account, moves to another configured route, or waits for the limit to reset. If none is possible, it tries again on the same route."}}
	if e.LooksLikeALimit {
		next = []studio.TextPart{{T: "The next check steps down from claude-opus-5-5 to claude-sonnet-5-5, on the same account, claude-b."}}
	}
	return [][]studio.TextPart{next, {{T: "It counts as a usage limit once, for this error only. The counts of re-prompts and nudges start over."}}, {{T: "It creates no new BB thread."}}}
}

func asLimitDone(text string) string {
	return strings.TrimSuffix(text, ".") + ": holds cleared; the next check treats that error as a usage limit, once."
}
