package fixturecore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type pendingImport struct {
	req     studio.MemoryImportActionRequest
	expires time.Time
}

const fixtureImportRun = "20300104T090000Z"

func initialImports() []studio.MemoryImportItem {
	return []studio.MemoryImportItem{
		{Run: fixtureImportRun, Name: "decision-release-window.md", State: "to_review", Kind: "person_decision", Date: "2030-01-04", Claim: "Ship the example release on Thursdays only", Words: "releases go out on thursdays", Supersedes: []string{"release-tuesday"}},
		{Run: fixtureImportRun, Name: "rule-changelog.md", State: "to_review", Kind: "fact", Date: "2030-01-04", Claim: "Changelog entries describe what changed for a user", Overlaps: []string{"release-hold.md"}},
		{Run: fixtureImportRun, Name: "obligation-export.md", State: "to_review", Kind: "lane_obligation", Date: "2030-01-04", Claim: "Rerun the export check before the next release"},
		{Run: fixtureImportRun, Name: "fact-sandbox.md", State: "check_rejected", Reasons: []string{"secret_api_key"}},
	}
}

func (c *Core) MemoryImports(_ context.Context, _ string) (json.RawMessage, error) {
	if err := c.memoryFailure("imports"); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	doc := studio.MemoryImports{SchemaVersion: studio.SchemaVersion, ReadAt: c.now().UTC().Truncate(time.Second), Project: "example-project", Items: c.imports}
	run := studio.MemoryImportRun{RunID: fixtureImportRun, State: "reviewed", Proposals: len(c.imports)}
	for _, it := range c.imports {
		switch it.State {
		case "to_review":
			run.OK++
			run.Remaining++
			run.State = "to_review"
		case "accepted", "rejected":
			run.OK++
		case "check_rejected":
			run.Rejected++
		}
	}
	doc.Runs = []studio.MemoryImportRun{run}
	if run.State == "to_review" {
		doc.Unread = c.importNotices()
	}
	if c.importRequested {
		doc.Runs = append([]studio.MemoryImportRun{{RunID: "20300105T090000Z", State: "requested"}}, doc.Runs...)
	}
	doc.Loops = []studio.MemoryImportLoop{{Name: "example-api", CanRequest: !c.importRequested && run.Remaining == 0}}
	if !doc.Loops[0].CanRequest {
		doc.Loops[0].Refusal = "an import is already pending for this project"
	}
	return json.Marshal(doc)
}

func (c *Core) importGuard() error {
	if !c.person || c.changes != "all" {
		return &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session can review imported memory or ask for an import."}
	}
	return nil
}

func decodeImportRequest(body json.RawMessage) (studio.MemoryImportActionRequest, error) {
	var req studio.MemoryImportActionRequest
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil {
		return req, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	switch req.Action {
	case "accept", "reject":
		if req.Run == "" || req.Name == "" {
			return req, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
	case "accept-remaining":
		if req.Run == "" {
			return req, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
	case "request":
		if req.Loop == "" {
			return req, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
	default:
		return req, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	return req, nil
}

func (c *Core) PrepareMemoryImport(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.importGuard(); err != nil {
		return nil, err
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	req, err := decodeImportRequest(body)
	if err != nil {
		return nil, err
	}
	if c.importAcceptRefused(req.Action) {
		return refused("refused", importMemoryUnread, false)
	}
	var title, confirm string
	var lines [][]studio.TextPart
	switch req.Action {
	case "accept":
		i := slices.IndexFunc(c.imports, func(it studio.MemoryImportItem) bool { return it.Name == req.Name })
		if i < 0 || c.imports[i].State != "to_review" {
			return refused("refused", "This proposal is not waiting for review. Nothing was changed.", false)
		}
		title, confirm = "Accept into memory?", "Accept"
		lines = [][]studio.TextPart{
			{{T: "Writes " + req.Name + " into project memory and proposes one index line."}},
			{{T: req.Name + " (0123456789abcdef):"}},
			{{T: fmt.Sprintf("```cortex-record\n{\n  \"kind\": %q,\n  \"claim\": %q\n}\n```", c.imports[i].Kind, c.imports[i].Claim)}},
		}
	case "reject":
		title, confirm = "Reject this proposal?", "Reject"
		lines = [][]studio.TextPart{{{T: "Keeps it in the import folder as rejected, so a later import does not propose it again unchanged."}}}
	case "accept-remaining":
		title, confirm = "Accept all remaining?", "Accept all"
		lines = [][]studio.TextPart{{{T: "Accepts every remaining proposal that passed import check."}}}
	case "request":
		title, confirm = "Ask for a context import?", "Ask"
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("The next full wake of %s asks its conversation to write proposed project memory.", req.Loop)}},
			{{T: "Cost: about one ordinary turn of that conversation. You review every proposal before any is saved."}},
		}
	}
	if text := c.importUnreadText(); text != "" && req.Action != "request" {
		lines = append(lines, []studio.TextPart{{T: text}})
	}
	c.nextForm++
	token := fmt.Sprintf("import-form-%d", c.nextForm)
	expires := c.now().UTC().Add(2 * time.Minute)
	c.importForms[token] = pendingImport{req: req, expires: expires}
	return reply(studio.ChangeReply{Preview: &studio.Preview{Action: req.Action, Key: req.Name + req.Loop, Title: title, Lines: lines, Confirm: confirm, Form: token, ExpiresAt: expires}})
}

func (c *Core) ConfirmMemoryImport(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.importGuard(); err != nil {
		return nil, err
	}
	req, err := decodeImportRequest(body)
	if err != nil {
		return nil, err
	}
	p, ok := c.importForms[form]
	delete(c.importForms, form)
	if !ok || p.req != req || !c.now().UTC().Before(p.expires) {
		return refused("review_again", "This review expired, was already used, or does not match. Review again; nothing was changed.", true)
	}
	if c.importAcceptRefused(req.Action) {
		return refused("refused", importMemoryUnread, false)
	}
	switch req.Action {
	case "accept", "reject":
		state := "accepted"
		if req.Action == "reject" {
			state = "rejected"
		}
		for i := range c.imports {
			if c.imports[i].Name == req.Name {
				c.imports[i].State = state
			}
		}
		return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: fmt.Sprintf("%s %s.", map[string]string{"accepted": "Accepted", "rejected": "Rejected"}[state], req.Name)}})
	case "accept-remaining":
		n := 0
		for i := range c.imports {
			if c.imports[i].State == "to_review" {
				c.imports[i].State = "accepted"
				n++
			}
		}
		return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: fmt.Sprintf("Accepted %d proposals.", n)}})
	}
	c.importRequested = true
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: "Requested: the next full wake carries the import line."}})
}
