package fixturecore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type pendingApproval struct {
	kind             string
	action           string
	id               string
	key              string
	digest           string
	requiresPresence bool
	expires          time.Time
}

func sampleApprovals(now time.Time) []studio.ApprovalItem {
	return []studio.ApprovalItem{
		{
			Kind:             "handoff",
			Subkind:          "continue",
			ID:               "hr-1",
			Key:              "k-api",
			Loop:             "example-api",
			Digest:           "1111111111111111111111111111111111111111111111111111111111111111",
			Summary:          "Continue example-api on Codex fallback after Claude 5h limit.",
			ActionNote:       "Approving records handoff consent without prompting for Touch ID.",
			CreatedAt:        at(now.Add(-12 * time.Minute)),
			ExpiresAt:        at(now.Add(48 * time.Minute)),
			Grants:           false,
			RequiresPresence: false,
			Actions:          []string{"approve", "reject"},
			TargetLoop:       "example-api",
			TargetProvider:   "codex",
			TargetThread:     "thr_example_handoff_01",
			RequestedBy:      "looptender-check",
		},
		{
			Kind:             "local_claim",
			Subkind:          "enroll",
			Key:              "k-site",
			Loop:             "example-site",
			Digest:           "2222222222222222222222222222222222222222222222222222222222222222",
			Principal:        "owner-mac",
			Generation:       1,
			Summary:          "Enroll owner-mac as local owner of example-site (generation 1).",
			ActionNote:       "Approving grants local authority and requires the operating system's Touch ID or password check. Rejecting never prompts.",
			CreatedAt:        at(now.Add(-8 * time.Minute)),
			Grants:           true,
			RequiresPresence: true,
			Actions:          []string{"approve", "reject"},
		},
		{
			Kind:             "local_claim",
			Subkind:          "withdraw",
			Key:              "k-batch",
			Loop:             "example-batch",
			Digest:           "3333333333333333333333333333333333333333333333333333333333333333",
			Principal:        "owner-mac",
			Generation:       2,
			Summary:          "Withdraw local owner of example-batch (keeps holds).",
			ActionNote:       "Withdrawing removes the local owner and keeps holds. Withdrawing and rejecting never prompt for Touch ID or password.",
			CreatedAt:        at(now.Add(-5 * time.Minute)),
			Grants:           false,
			RequiresPresence: false,
			Actions:          []string{"approve", "reject"},
		},
	}
}

func sampleCleanup(now time.Time) []studio.ApprovalItem {
	return []studio.ApprovalItem{{
		Kind:       "handoff",
		Subkind:    "lane-cleanup",
		ID:         "hr-2",
		Key:        "k-api",
		Loop:       "example-api",
		Digest:     "4444444444444444444444444444444444444444444444444444444444444444",
		Summary:    "Free 2.4 GiB from example-api's finished lanes: 3 worktrees, 2 caches.",
		ActionNote: "Approving re-checks each item and frees only those still reclaimable. Thread history, transcripts, notes and memory are not touched.",
		CreatedAt:  at(now.Add(-6 * time.Minute)),
		ExpiresAt:  at(now.Add(54 * time.Minute)),
		Actions:    []string{"approve", "reject"},
	}}
}

func (c *Core) laneDiskLocked() *studio.LaneDisk {
	for _, item := range c.approvals {
		if item.Subkind == "lane-cleanup" && item.CreatedAt != nil && !c.laneDiskOlder {
			return &studio.LaneDisk{UsedBytes: 12 << 30, ReclaimableBytes: 2576980378, Used: "12 GiB", Reclaimable: "2.4 GiB", Loops: 1, MeasuredAt: *item.CreatedAt}
		}
	}
	return nil
}

func (c *Core) SetApprovalsState(state string) {
	c.mu.Lock()
	now := c.now().UTC().Truncate(time.Second)
	c.laneDiskOlder = state == "cleanup-older"
	switch state {
	case "pending":
		c.approvals = sampleApprovals(now)
	case "cleanup", "cleanup-older":
		c.approvals = sampleCleanup(now)
	default:
		c.approvals = nil
	}
	c.approvalForms = map[string]pendingApproval{}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) SetPresence(available bool, reason string) {
	c.mu.Lock()
	c.presence = available
	if available {
		c.presenceReason = ""
	} else if reason != "" {
		c.presenceReason = reason
	} else {
		c.presenceReason = "OS user-presence helper is not installed or verified on this device."
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) approvalNeedsLocked() []studio.Need {
	if len(c.approvals) == 0 {
		return nil
	}
	out := make([]studio.Need, 0, len(c.approvals))
	for _, item := range c.approvals {
		if item.Kind == "handoff" {
			key := item.Key
			if key == "" {
				key = item.ID
			}
			out = append(out, studio.Need{
				Key:              key,
				Loop:             item.Loop,
				Kind:             "handoff_approval",
				Reason:           item.Summary,
				Since:            item.CreatedAt,
				Actions:          slices.Clone(item.Actions),
				ApprovalKind:     item.Subkind,
				ApprovalID:       item.ID,
				Digest:           item.Digest,
				Grants:           false,
				RequiresPresence: false,
				ExpiresAt:        item.ExpiresAt,
				ActionNote:       item.ActionNote,
			})
			continue
		}
		out = append(out, studio.Need{
			Key:              item.Key,
			Loop:             item.Loop,
			Kind:             "local_claim_approval",
			Reason:           item.Summary,
			Since:            item.CreatedAt,
			Actions:          slices.Clone(item.Actions),
			ApprovalKind:     "local_claim",
			ApprovalAction:   item.Subkind,
			Digest:           item.Digest,
			Principal:        item.Principal,
			Generation:       item.Generation,
			Grants:           item.Grants,
			RequiresPresence: item.RequiresPresence,
			ActionNote:       item.ActionNote,
		})
	}
	return out
}

func (c *Core) Approvals(_ context.Context, identifiers bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.changes == "remote" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Approvals require a person's own local Studio session."}
	}
	now := c.now().UTC().Truncate(time.Second)
	canApprove := c.person && c.changes == "all"
	presenceAvailable := c.presence
	canGrant := canApprove && presenceAvailable
	items := make([]studio.ApprovalItem, 0, len(c.approvals))
	for _, item := range c.approvals {
		cp := item
		cp.Actions = slices.Clone(item.Actions)
		if !identifiers {
			cp.TargetThread = ""
			cp.RequestedBy = ""
			cp.ArchiveNote = ""
		}
		items = append(items, cp)
	}
	doc := studio.ApprovalsDoc{
		SchemaVersion:     studio.SchemaVersion,
		ReadAt:            now,
		CanApprove:        canApprove,
		CanGrant:          canGrant,
		PresenceAvailable: presenceAvailable,
		PresenceReason:    c.presenceReason,
		Items:             items,
		Omitted:           0,
	}
	return json.Marshal(doc)
}

func (c *Core) checkApprovalGuard() error {
	if c.changes == "remote" || !c.person {
		return &Refusal{Status: http.StatusForbidden, Text: "Approvals require a person's own local Studio session."}
	}
	if c.changes != "all" {
		return &Refusal{Status: http.StatusForbidden, Text: "refused: this Studio session only allows loop controls (pause, stop, resume); restart with looptender panel --allow-changes --studio for approvals"}
	}
	return nil
}

func decodeApprovalRequest(body json.RawMessage) (studio.ApprovalRequest, error) {
	var req studio.ApprovalRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		return studio.ApprovalRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	if (req.Kind != "handoff" && req.Kind != "local_claim") || (req.Action != "approve" && req.Action != "reject") {
		return studio.ApprovalRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	if req.Kind == "handoff" && req.ID == "" {
		return studio.ApprovalRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	if req.Kind == "local_claim" && (req.Key == "" || req.Digest == "") {
		return studio.ApprovalRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	return req, nil
}

func (c *Core) findApprovalLocked(req studio.ApprovalRequest) (int, studio.ApprovalItem, bool) {
	for i, item := range c.approvals {
		if item.Kind != req.Kind {
			continue
		}
		if req.Kind == "handoff" && item.ID == req.ID {
			if req.Digest != "" && item.Digest != req.Digest {
				continue
			}
			return i, item, true
		}
		if req.Kind == "local_claim" && item.Key == req.Key && item.Digest == req.Digest {
			return i, item, true
		}
	}
	return -1, studio.ApprovalItem{}, false
}

func (c *Core) PrepareApproval(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkApprovalGuard(); err != nil {
		return nil, err
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	req, err := decodeApprovalRequest(body)
	if err != nil {
		return nil, err
	}
	_, item, ok := c.findApprovalLocked(req)
	if !ok {
		return refused("refused", "Approval request was not found or already resolved.", false)
	}
	needsPresence := req.Kind == "local_claim" && req.Action == "approve" && item.RequiresPresence
	if needsPresence && !c.presence {
		reason := c.presenceReason
		if reason == "" {
			reason = "OS user-presence helper is not available on this device."
		}
		return refused("refused", reason, false)
	}

	var title, confirm string
	if req.Action == "reject" {
		title = fmt.Sprintf("Reject %s request for %s", item.Subkind, item.Loop)
		confirm = "Reject"
		if item.Subkind == "lane-cleanup" {
			title, confirm = fmt.Sprintf("Reject lane cleanup for %s?", item.Loop), "Reject request"
		}
	} else if item.Subkind == "lane-cleanup" {
		title, confirm = fmt.Sprintf("Free 2.4 GiB from %s's finished lanes?", item.Loop), "Free 2.4 GiB"
	} else if req.Kind == "handoff" {
		title = fmt.Sprintf("Approve handoff for %s", item.Loop)
		confirm = "Approve"
	} else {
		switch item.Subkind {
		case "enroll":
			title = fmt.Sprintf("Enroll local owner for %s", item.Loop)
			confirm = "Enroll"
		case "advance":
			title = fmt.Sprintf("Advance local owner for %s", item.Loop)
			confirm = "Advance"
		case "reenroll":
			title = fmt.Sprintf("Re-enroll local owner for %s", item.Loop)
			confirm = "Re-enroll"
		case "withdraw":
			title = fmt.Sprintf("Withdraw local owner for %s", item.Loop)
			confirm = "Withdraw"
		default:
			title = fmt.Sprintf("Approve local claim for %s", item.Loop)
			confirm = "Approve"
		}
	}
	lines := [][]studio.TextPart{{{T: item.Summary}}}
	if item.ActionNote != "" {
		lines = append(lines, []studio.TextPart{{T: item.ActionNote}})
	}

	c.nextForm++
	token := fmt.Sprintf("approval-form-%d", c.nextForm)
	expires := c.now().UTC().Truncate(time.Second).Add(2 * time.Minute)
	c.approvalForms[token] = pendingApproval{
		kind:             req.Kind,
		action:           req.Action,
		id:               req.ID,
		key:              req.Key,
		digest:           item.Digest,
		requiresPresence: needsPresence,
		expires:          expires,
	}
	key := item.Key
	if key == "" {
		key = item.ID
	}
	return reply(studio.ChangeReply{
		Preview: &studio.Preview{
			Action:    req.Action,
			Key:       key,
			Title:     title,
			Lines:     lines,
			Confirm:   confirm,
			Form:      token,
			ExpiresAt: expires,
		},
	})
}

func (c *Core) ConfirmApproval(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	if err := c.checkApprovalGuard(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	req, err := decodeApprovalRequest(body)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	p, ok := c.approvalForms[form]
	delete(c.approvalForms, form)
	now := c.now().UTC().Truncate(time.Second)
	if !ok || now.After(p.expires) || p.kind != req.Kind || p.action != req.Action || p.id != req.ID || p.key != req.Key {
		c.mu.Unlock()
		return refused("review_again", "This review has expired or was already used. Review again.", true)
	}
	idx, item, found := c.findApprovalLocked(req)
	if !found || item.Digest != p.digest {
		c.mu.Unlock()
		return refused("review_again", "This approval request changed since review. Review again.", true)
	}
	if p.requiresPresence && !c.presence {
		reason := c.presenceReason
		if reason == "" {
			reason = "OS user-presence helper is not available on this device."
		}
		c.mu.Unlock()
		return refused("refused", reason, false)
	}
	c.approvals = append(c.approvals[:idx], c.approvals[idx+1:]...)
	var text string
	if req.Action == "reject" {
		text = fmt.Sprintf("Rejected %s request for %s.", item.Subkind, item.Loop)
	} else if item.Subkind == "lane-cleanup" {
		text = "Freed about 2.4 GiB: 3 worktrees and 2 caches."
	} else if req.Kind == "handoff" {
		text = fmt.Sprintf("Approved handoff for %s.", item.Loop)
	} else if item.Subkind == "withdraw" {
		text = fmt.Sprintf("Withdrew local owner for %s.", item.Loop)
	} else {
		text = fmt.Sprintf("Approved %s for %s.", item.Subkind, item.Loop)
	}
	c.mu.Unlock()
	c.broadcast()
	return reply(studio.ChangeReply{
		Result: &studio.Result{Outcome: "done", Text: text},
	})
}
