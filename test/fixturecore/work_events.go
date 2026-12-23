package fixturecore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type pendingWorkAction struct {
	loop      string
	lane      string
	action    string
	requestID string
	optionID  string
	text      string
	digest    string
	challenge string
	passkey   bool
	expires   time.Time
}

func workLaneKey(loop, lane string) string {
	return loop + "/" + lane
}

func fixtureWorkDigest(parts ...string) string {
	h := sha256.New()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func initialWorkEvents(now time.Time) map[string][]studio.WorkEvent {
	perm1 := studio.WorkEvent{
		Version:    1,
		Seq:        8,
		At:         now.Add(-2 * time.Minute),
		Provider:   "acp",
		TurnID:     "turn-1",
		Kind:       "permission.requested",
		RequestID:  "perm-1",
		ToolCallID: "tc-2",
		ToolName:   "run_command",
		ToolKind:   "execute",
		Summary:    "execute: go test ./docs/...",
		Risk:       "elevated",
		Options: []studio.WorkPermissionOption{
			{ID: "allow_once", Name: "Allow once", Kind: "allow_once"},
			{ID: "allow_session", Name: "Allow for lane", Kind: "allow_always"},
		},
	}
	perm1.Digest = fixtureWorkDigest(perm1.Kind, perm1.RequestID, perm1.Summary, perm1.Risk)

	q1 := studio.WorkEvent{
		Version:   1,
		Seq:       9,
		At:        now.Add(-90 * time.Second),
		Provider:  "acp",
		TurnID:    "turn-1",
		Kind:      "question.requested",
		RequestID: "q-1",
		Summary:   "Should the guide include the CLI flags table?",
		Risk:      "standard",
		Options: []studio.WorkPermissionOption{
			{ID: "yes_table", Name: "Include flags table", Kind: "choice"},
			{ID: "no_short", Name: "Keep it brief", Kind: "choice"},
		},
	}
	q1.Digest = fixtureWorkDigest(q1.Kind, q1.RequestID, q1.Summary, q1.Risk)

	return map[string][]studio.WorkEvent{
		workLaneKey("k-api", "docs-page"): {
			{
				Version:  1,
				Seq:      1,
				At:       now.Add(-6 * time.Minute),
				Provider: "acp",
				TurnID:   "turn-1",
				Kind:     "turn.started",
			},
			{
				Version:  1,
				Seq:      2,
				At:       now.Add(-5*time.Minute - 50*time.Second),
				Provider: "acp",
				TurnID:   "turn-1",
				Kind:     "message.user",
				Text:     "Write the fictional docs page for example-app.",
				By:       "local",
			},
			{
				Version:  1,
				Seq:      3,
				At:       now.Add(-5 * time.Minute),
				Provider: "acp",
				TurnID:   "turn-1",
				Kind:     "message.assistant.delta",
				Text:     "Reading the existing docs layout ",
			},
			{
				Version:  1,
				Seq:      4,
				At:       now.Add(-4*time.Minute - 50*time.Second),
				Provider: "acp",
				TurnID:   "turn-1",
				Kind:     "message.assistant.delta",
				Text:     "and checking navigation links.",
			},
			{
				Version:    1,
				Seq:        5,
				At:         now.Add(-4 * time.Minute),
				Provider:   "acp",
				TurnID:     "turn-1",
				Kind:       "tool.call",
				ToolCallID: "tc-1",
				ToolName:   "read_file",
				ToolKind:   "read",
				Summary:    "read docs/index.md",
				Payload:    `{"path":"docs/index.md"}`,
			},
			{
				Version:    1,
				Seq:        6,
				At:         now.Add(-3*time.Minute - 50*time.Second),
				Provider:   "acp",
				TurnID:     "turn-1",
				Kind:       "tool.result",
				ToolCallID: "tc-1",
				ToolName:   "read_file",
				Status:     "ok",
				Summary:    "Read 48 lines from docs/index.md",
				Payload:    "# Example App Docs\n- Getting started\n- CLI reference\n",
			},
			{
				Version:  1,
				Seq:      7,
				At:       now.Add(-3 * time.Minute),
				Provider: "acp",
				TurnID:   "turn-1",
				Kind:     "raw.fallback",
				Reason:   "unrecognized provider frame",
				Raw:      `{"type":"vendor.trace","step":7}`,
			},
			perm1,
			q1,
		},
		workLaneKey("k-api", "usage-reading"): {
			{
				Version:  1,
				Seq:      1,
				At:       now.Add(-50 * time.Minute),
				Provider: "claude-code",
				TurnID:   "turn-1",
				Kind:     "turn.started",
			},
			{
				Version:  1,
				Seq:      2,
				At:       now.Add(-49 * time.Minute),
				Provider: "claude-code",
				TurnID:   "turn-1",
				Kind:     "message.user",
				Text:     "Add the fictional usage reading.",
				By:       "local",
			},
			{
				Version:    1,
				Seq:        3,
				At:         now.Add(-30 * time.Minute),
				Provider:   "claude-code",
				TurnID:     "turn-1",
				Kind:       "tool.call",
				ToolCallID: "tc-u1",
				ToolName:   "edit_file",
				ToolKind:   "edit",
				Summary:    "edit usage/reader.go",
				Payload:    `{"path":"usage/reader.go"}`,
			},
			{
				Version:    1,
				Seq:        4,
				At:         now.Add(-29 * time.Minute),
				Provider:   "claude-code",
				TurnID:     "turn-1",
				Kind:       "tool.result",
				ToolCallID: "tc-u1",
				ToolName:   "edit_file",
				Status:     "ok",
				Summary:    "Updated usage/reader.go",
			},
			{
				Version:  1,
				Seq:      5,
				At:       now.Add(-19 * time.Minute),
				Provider: "claude-code",
				TurnID:   "turn-1",
				Kind:     "message.assistant",
				Text:     "Opened example-app pull request 42 with the usage reading. All 9 checks passed.",
			},
			{
				Version:    1,
				Seq:        6,
				At:         now.Add(-18 * time.Minute),
				Provider:   "claude-code",
				TurnID:     "turn-1",
				Kind:       "turn.ended",
				StopReason: "end_turn",
			},
		},
	}
}

func computeWorkPending(events []studio.WorkEvent) []studio.WorkPendingItem {
	byID := map[string]studio.WorkPendingItem{}
	for _, ev := range events {
		switch ev.Kind {
		case "permission.requested", "question.requested":
			if ev.RequestID == "" {
				continue
			}
			byID[ev.RequestID] = studio.WorkPendingItem{
				RequestID:  ev.RequestID,
				Kind:       ev.Kind,
				Seq:        ev.Seq,
				At:         ev.At,
				ToolCallID: ev.ToolCallID,
				ToolName:   ev.ToolName,
				ToolKind:   ev.ToolKind,
				Summary:    ev.Summary,
				Risk:       ev.Risk,
				Options:    ev.Options,
				Digest:     ev.Digest,
			}
		case "permission.resolved", "question.resolved":
			delete(byID, ev.RequestID)
		}
	}
	out := make([]studio.WorkPendingItem, 0, len(byID))
	for _, item := range byID {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	return out
}

func (c *Core) workEventsDocLocked(loop, lane string, after int64, limit int) studio.LaneEventsDoc {
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	events := c.workEvents[workLaneKey(loop, lane)]
	pending := computeWorkPending(events)
	var lastSeq int64
	if len(events) > 0 {
		lastSeq = events[len(events)-1].Seq
	}
	filtered := make([]studio.WorkEvent, 0, len(events))
	hasMore := false
	for _, ev := range events {
		if ev.Seq <= after {
			continue
		}
		if len(filtered) >= limit {
			hasMore = true
			break
		}
		filtered = append(filtered, ev)
	}
	return studio.LaneEventsDoc{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        c.now().UTC().Truncate(time.Second),
		Loop:          loop,
		Lane:          lane,
		EventsVersion: 1,
		Events:        filtered,
		LastSeq:       lastSeq,
		HasMore:       hasMore,
		Pending:       pending,
	}
}

func (c *Core) WorkEvents(_ context.Context, loop, lane string, after int64, limit int) (json.RawMessage, error) {
	if _, ok := c.findLane(loop, lane); !ok {
		return nil, errNoLane
	}
	c.mu.Lock()
	unread := c.eventsUnreadLocked()
	doc := c.workEventsDocLocked(loop, lane, after, limit)
	c.mu.Unlock()
	if unread {
		return nil, errEventsUnread
	}
	return json.Marshal(doc)
}

func (c *Core) AppendWorkEvent(loop, lane string, ev studio.WorkEvent) (studio.WorkEvent, error) {
	f, ok := c.findLane(loop, lane)
	if !ok {
		return studio.WorkEvent{}, errNoLane
	}
	c.mu.Lock()
	key := workLaneKey(loop, lane)
	list := c.workEvents[key]
	var lastSeq int64
	if len(list) > 0 {
		lastSeq = list[len(list)-1].Seq
	}
	ev.Version = 1
	ev.Seq = lastSeq + 1
	if ev.At.IsZero() {
		ev.At = c.now().UTC().Truncate(time.Second)
	}
	if ev.Provider == "" {
		ev.Provider = f.lane.Harness
	}
	if ev.Kind == "" {
		ev.Kind = "message.assistant"
	}
	if (ev.Kind == "permission.requested" || ev.Kind == "question.requested") && ev.Digest == "" {
		if ev.Risk != "standard" && ev.Risk != "elevated" {
			ev.Risk = "elevated"
		}
		ev.Digest = fixtureWorkDigest(ev.Kind, ev.RequestID, ev.Summary, ev.Risk)
	}
	c.workEvents[key] = append(list, ev)
	subs := make([]chan struct{}, 0, len(c.workSubscribers[key]))
	for ch := range c.workSubscribers[key] {
		subs = append(subs, ch)
	}
	c.mu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return ev, nil
}

func (c *Core) notifyWorkLocked(key string) []chan struct{} {
	subs := make([]chan struct{}, 0, len(c.workSubscribers[key]))
	for ch := range c.workSubscribers[key] {
		subs = append(subs, ch)
	}
	return subs
}

func workActionNeedsPerson(action string) bool {
	switch action {
	case "approve", "reply", "queue":
		return true
	default:
		return false
	}
}

func workActionValid(action string) bool {
	switch action {
	case "approve", "deny", "interrupt", "reply", "queue":
		return true
	default:
		return false
	}
}

func (c *Core) PrepareWorkAction(_ context.Context, _, loop, lane string, body json.RawMessage, form string) (json.RawMessage, error) {
	if _, ok := c.findLane(loop, lane); !ok {
		return nil, errNoLane
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.changes == "off" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused: this panel is read-only"}
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	var req studio.WorkActionPrepareRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	if !workActionValid(req.Action) {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "Unsupported lane action."}
	}
	remote := c.changes == "remote"
	if !remote && workActionNeedsPerson(req.Action) && !c.person {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused: this action requires a person's Studio session"}
	}
	if err := c.prepareActionFailureLocked(req.Action); err != nil {
		return nil, err
	}
	now := c.now().UTC().Truncate(time.Second)
	expires := now.Add(2 * time.Minute)
	key := workLaneKey(loop, lane)
	var (
		requestID string
		optionID  string
		text      string
		risk      string
		elevated  bool
		summary   string
		digest    string
	)
	switch req.Action {
	case "approve", "deny":
		var found *studio.WorkPendingItem
		for _, item := range computeWorkPending(c.workEvents[key]) {
			if item.RequestID == strings.TrimSpace(req.RequestID) {
				cp := item
				found = &cp
				break
			}
		}
		if found == nil {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: "No matching pending request was found for this lane."}
		}
		requestID = found.RequestID
		optionID = strings.TrimSpace(req.OptionID)
		risk = found.Risk
		elevated = found.Risk == "elevated"
		summary = found.Summary
		digest = fixtureWorkDigest(loop, lane, req.Action, requestID, optionID, found.Digest)
	case "interrupt":
		summary = "Interrupt the current turn on " + lane
		digest = fixtureWorkDigest(loop, lane, req.Action)
	case "reply", "queue":
		text = strings.TrimSpace(req.Text)
		if text == "" {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: "A reply or queued message cannot be empty."}
		}
		summary = strings.Join(strings.Fields(text), " ")
		digest = fixtureWorkDigest(loop, lane, req.Action, text)
	}
	c.nextForm++
	token := fmt.Sprintf("work-form-%d", c.nextForm)
	pend := pendingWorkAction{
		loop:      loop,
		lane:      lane,
		action:    req.Action,
		requestID: requestID,
		optionID:  optionID,
		text:      text,
		digest:    digest,
		expires:   expires,
	}
	reply := studio.WorkActionReply{
		Form: token,
		Preview: &studio.WorkActionPreview{
			Action:    req.Action,
			Loop:      loop,
			Lane:      lane,
			RequestID: requestID,
			OptionID:  optionID,
			Risk:      risk,
			Elevated:  elevated,
			Summary:   summary,
			Digest:    digest,
			Form:      token,
			ExpiresAt: expires,
		},
	}
	if remote && workActionNeedsPerson(req.Action) {
		cid := fmt.Sprintf("chal-%d", c.nextForm)
		pend.challenge = cid
		pend.passkey = true
		reply.Passkey = true
		reply.Challenge = cid
		chalBytes := sha256.Sum256([]byte(cid + ":" + digest))
		reply.Options = map[string]any{
			"publicKey": map[string]any{
				"challenge":        base64.RawURLEncoding.EncodeToString(chalBytes[:]),
				"rpId":             "127.0.0.1",
				"userVerification": "required",
				"allowCredentials": []map[string]any{
					{
						"type": "public-key",
						"id":   base64.RawURLEncoding.EncodeToString([]byte("fixture-passkey-1")),
					},
				},
			},
		}
	}
	c.workActionForms[token] = pend
	return json.Marshal(reply)
}

func (c *Core) ConfirmWorkAction(_ context.Context, _, loop, lane string, body json.RawMessage, form string) (json.RawMessage, error) {
	f, ok := c.findLane(loop, lane)
	if !ok {
		return nil, errNoLane
	}
	c.mu.Lock()
	if c.changes == "off" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused: this panel is read-only"}
	}
	if form != c.form {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	var req studio.WorkActionConfirmRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	remote := c.changes == "remote"
	if !remote && workActionNeedsPerson(req.Action) && !c.person {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused: this action requires a person's Studio session"}
	}
	if err := c.confirmActionFailureLocked(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	pend, found := c.workActionForms[req.Form]
	delete(c.workActionForms, req.Form)
	now := c.now().UTC().Truncate(time.Second)
	if !found || pend.loop != loop || pend.lane != lane || pend.action != req.Action || !now.Before(pend.expires) {
		c.mu.Unlock()
		return json.Marshal(studio.WorkActionReply{Result: &studio.WorkActionResult{
			Outcome: "review_again",
			Text:    "This review was already used, expired, or is no longer current. Review it again.",
			Retry:   true,
		}})
	}
	if pend.passkey {
		if req.Challenge == "" || req.Challenge != pend.challenge || len(req.Credential) == 0 {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Passkey check did not match this review. Nothing was changed."}
		}
		var cred struct {
			ID       string `json:"id"`
			Response struct {
				ClientDataJSON string `json:"clientDataJSON"`
				Signature      string `json:"signature"`
			} `json:"response"`
		}
		if json.Unmarshal(req.Credential, &cred) != nil || cred.ID == "" || cred.Response.ClientDataJSON == "" || cred.Response.Signature == "" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Passkey assertion was invalid. Nothing was changed."}
		}
	}
	key := workLaneKey(loop, lane)
	by := "local"
	if remote {
		by = "remote"
	}
	var ev studio.WorkEvent
	switch pend.action {
	case "approve", "deny":
		var pendingItem *studio.WorkPendingItem
		for _, item := range computeWorkPending(c.workEvents[key]) {
			if item.RequestID == pend.requestID {
				cp := item
				pendingItem = &cp
				break
			}
		}
		if pendingItem == nil {
			c.mu.Unlock()
			return json.Marshal(studio.WorkActionReply{Result: &studio.WorkActionResult{
				Outcome: "review_again",
				Text:    "No matching pending request was found for this lane.",
				Retry:   true,
			}})
		}
		decision := "deny"
		if pend.action == "approve" {
			decision = "approve"
		}
		kind := "permission.resolved"
		if pendingItem.Kind == "question.requested" {
			kind = "question.resolved"
		}
		ev = studio.WorkEvent{
			Version:   1,
			At:        now,
			Provider:  f.lane.Harness,
			Kind:      kind,
			RequestID: pend.requestID,
			Decision:  decision,
			OptionID:  pend.optionID,
			By:        by,
		}
	case "reply", "queue":
		ev = studio.WorkEvent{
			Version:  1,
			At:       now,
			Provider: f.lane.Harness,
			Kind:     "message.user",
			Text:     pend.text,
			By:       by,
		}
	case "interrupt":
		ev = studio.WorkEvent{
			Version:    1,
			At:         now,
			Provider:   f.lane.Harness,
			Kind:       "turn.ended",
			StopReason: "interrupted",
			By:         by,
		}
	}
	list := c.workEvents[key]
	var lastSeq int64
	if len(list) > 0 {
		lastSeq = list[len(list)-1].Seq
	}
	ev.Seq = lastSeq + 1
	c.workEvents[key] = append(list, ev)
	subs := c.notifyWorkLocked(key)
	c.mu.Unlock()
	for _, ch := range subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	return json.Marshal(studio.WorkActionReply{Result: &studio.WorkActionResult{
		Outcome: "done",
		Text:    "Recorded " + pend.action + ".",
		Seq:     ev.Seq,
	}})
}

func (c *Core) workEventsStream(w http.ResponseWriter, r *http.Request, loop, lane string) {
	if _, ok := c.findLane(loop, lane); !ok {
		http.Error(w, errNoLane.Text, errNoLane.Status)
		return
	}
	c.mu.Lock()
	unreadable := c.transcriptUnreadableLocked()
	c.mu.Unlock()
	if unreadable {
		http.Error(w, errEventsUnread.Text, errEventsUnread.Status)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported.", http.StatusInternalServerError)
		return
	}
	after, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("after")), 10, 64)
	if after < 0 {
		after = 0
	}
	if lastID, err := strconv.ParseInt(strings.TrimSpace(r.Header.Get("Last-Event-ID")), 10, 64); err == nil && lastID > after {
		after = lastID
	}
	key := workLaneKey(loop, lane)
	ch := make(chan struct{}, 1)
	c.mu.Lock()
	if c.workSubscribers[key] == nil {
		c.workSubscribers[key] = map[chan struct{}]struct{}{}
	}
	c.workSubscribers[key][ch] = struct{}{}
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.workSubscribers[key], ch)
		c.mu.Unlock()
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	_, _ = fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()

	sentInitial := false
	send := func() bool {
		for {
			c.mu.Lock()
			unread := c.eventsUnreadLocked()
			doc := c.workEventsDocLocked(loop, lane, after, 200)
			c.mu.Unlock()
			if unread {
				return true
			}
			raw, err := json.Marshal(doc)
			if err != nil {
				return false
			}
			if len(doc.Events) == 0 {
				if sentInitial {
					return true
				}
				sentInitial = true
				if _, err := fmt.Fprintf(w, "id: %d\nevent: worklog\ndata: %s\n\n", after, raw); err != nil {
					return false
				}
				flusher.Flush()
				return true
			}
			after = doc.Events[len(doc.Events)-1].Seq
			sentInitial = true
			if _, err := fmt.Fprintf(w, "id: %d\nevent: worklog\ndata: %s\n\n", after, raw); err != nil {
				return false
			}
			flusher.Flush()
			if !doc.HasMore {
				return true
			}
		}
	}
	if !send() {
		return
	}
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ch:
			if !send() {
				return
			}
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": keep-alive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
