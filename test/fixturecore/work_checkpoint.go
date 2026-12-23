package fixturecore

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type pendingWorkCheckpoint struct {
	loop            string
	lane            string
	packet          studio.WorkCheckpointPacket
	digest          string
	spawnSuccessor  bool
	successorID     string
	successorBranch string
	strongerRoute   bool
	lastEventSeq    int64
	passkey         bool
	challenge       string
	expires         time.Time
}

type recordedWorkCheckpoint struct {
	id     string
	at     time.Time
	seq    int64
	status string
}

type fixtureCheckpointRoute struct {
	route        string
	source       string
	provider     string
	providerName string
	model        string
	effort       string
	accountID    string
	accountLabel string
	startsLane   bool
}

func (c *Core) SetHeadlessRoutes() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.ContainsFunc(c.standardRoutes, func(rt fixtureStandardRoute) bool { return rt.enter == "headless" }) {
		return
	}
	c.standardRoutes = append(c.standardRoutes,
		fixtureStandardRoute{
			id: "claude-opus-headless", provider: "claude-code", providerName: "Claude Code",
			model: "claude-opus-5-5", effort: "high", group: "claude-pro-b", enter: "headless",
			account: "acct-2", accountLabel: "claude-b",
		},
		fixtureStandardRoute{
			id: "claude-sonnet-headless", provider: "claude-code", providerName: "Claude Code",
			model: "claude-sonnet-5-5", effort: "medium", group: "claude-pro-b", enter: "headless",
			account: "acct-2", accountLabel: "claude-b",
		},
		fixtureStandardRoute{
			id: "codex-headless", provider: "codex", providerName: "Codex",
			model: "gpt-5.3-codex", effort: "high", group: "codex-plus-a", enter: "headless",
			account: "acct-3", accountLabel: "codex-a",
		},
	)
	c.routesRevision++
}

func (cfg *fixtureLoopRouteConfig) follows(rt fixtureStandardRoute) bool {
	return cfg.headless || rt.enter != "headless"
}

func checkpointRouteOf(rt fixtureStandardRoute, source string, startsLane bool) fixtureCheckpointRoute {
	return fixtureCheckpointRoute{
		route: rt.id, source: source, provider: rt.provider, providerName: rt.providerName,
		model: rt.model, effort: rt.effort, accountID: rt.account, accountLabel: rt.accountLabel, startsLane: startsLane,
	}
}

func (c *Core) checkpointRouteLocked(loop, name string) (fixtureCheckpointRoute, bool) {
	standard := c.standardRoutes
	if c.standardMissing || c.standardEmpty {
		standard = nil
	}
	if cfg := c.loopRoutes[loop]; cfg != nil {
		if name == cfg.first.ID {
			return fixtureCheckpointRoute{
				route: name, source: "loop", provider: cfg.first.Provider, providerName: cfg.first.ProviderName,
				model: cfg.first.Model, effort: cfg.first.Effort, startsLane: cfg.headless,
			}, true
		}
		var own []fixtureStandardRoute
		switch cfg.mode {
		case "own":
			own = cfg.ownRoutes
		case "standard":
			own = standard
		}
		for _, rt := range own {
			if rt.id == name && !rt.disabled && cfg.follows(rt) {
				return checkpointRouteOf(rt, "loop", rt.enter == "headless"), true
			}
		}
	}
	for _, rt := range standard {
		if rt.id == name && !rt.disabled {
			return checkpointRouteOf(rt, "standard", rt.enter == "headless" && rt.provider == "claude-code"), true
		}
	}
	return fixtureCheckpointRoute{}, false
}

func (c *Core) successorRefusalLocked(loop string, dest fixtureCheckpointRoute) string {
	if !dest.startsLane {
		return fmt.Sprintf("route %q cannot spawn a headless successor lane in this build", dest.route)
	}
	if lanes := c.laneProviders[loop]; lanes != "" && dest.provider != lanes {
		return fmt.Sprintf("native lanes: route provider %q is not this loop's lane provider %q; a person names another lane provider with `looptender lanes enable --provider`", dest.provider, lanes)
	}
	return ""
}

func (c *Core) routeStartsLaneLocked(loop, id string) *bool {
	if c.startsLaneOlder {
		return nil
	}
	dest, ok := c.checkpointRouteLocked(loop, id)
	if ok && loop != "" && dest.source != "loop" {
		return nil
	}
	starts := ok && c.successorRefusalLocked(loop, dest) == ""
	return &starts
}

func (c *Core) SetStartsLane(value string) bool {
	if value != "" && value != "older" {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.startsLaneOlder = value == "older"
	return true
}

func (c *Core) SetHeadlessCoordinator(loop string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	cfg := c.loopRoutes[loop]
	if cfg == nil {
		return false
	}
	cfg.headless = true
	cfg.revision++
	return true
}

func (c *Core) SetLaneProvider(loop, provider string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loopRoutes[loop] == nil || (provider != "" && provider != "claude-code" && provider != "codex") {
		return false
	}
	c.laneProviders[loop] = provider
	return true
}

var fixtureSuccessorIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

func isDeclinedErrorClass(errorClass string) bool {
	c := strings.ToLower(strings.TrimSpace(errorClass))
	return c == "refused" || c == "restricted"
}

func checkTurnBoundaryLocked(lane studio.WorkLane, events []studio.WorkEvent) studio.WorkCheckpointTurnBoundary {
	tb := studio.WorkCheckpointTurnBoundary{EventCount: len(events)}
	if len(events) > 0 {
		tb.LastEventSeq = events[len(events)-1].Seq
	}
	if lane.State == "unknown" {
		tb.Reason = "unknown_state"
		tb.Message = "Lane state is unknown; checkpoint is refused until the lane state is known."
		return tb
	}
	if len(computeWorkPending(events)) > 0 {
		tb.Reason = "pending_request"
		tb.Message = "Lane has a pending permission or question request; resolve it before checkpointing."
		return tb
	}
	inTurn := false
	seenTurnEnd := false
	openTools := map[string]bool{}
	unnamedTools := 0
	for _, ev := range events {
		switch ev.Kind {
		case "turn.started", "message.assistant.delta":
			inTurn = true
		case "tool.call":
			inTurn = true
			if ev.ToolCallID != "" {
				openTools[ev.ToolCallID] = true
			} else {
				unnamedTools++
			}
		case "tool.result":
			if ev.ToolCallID != "" {
				delete(openTools, ev.ToolCallID)
			} else if unnamedTools > 0 {
				unnamedTools--
			}
		case "turn.ended":
			inTurn = false
			seenTurnEnd = true
			tb.LastTurnStopReason = ev.StopReason
			clear(openTools)
			unnamedTools = 0
		}
	}
	if len(openTools) > 0 || unnamedTools > 0 {
		tb.Reason = "mid_tool_call"
		tb.Message = "Lane is mid-tool-call; wait for the turn to finish before checkpointing."
		return tb
	}
	if inTurn {
		tb.Reason = "mid_turn"
		tb.Message = "Lane is mid-turn; wait for the turn to finish before checkpointing."
		return tb
	}
	if lane.State == "running" && !seenTurnEnd {
		tb.Reason = "mid_turn"
		tb.Message = "Lane is currently running a turn; wait for the turn to finish before checkpointing."
		return tb
	}
	tb.Clean = true
	return tb
}

func (c *Core) laneCheckpointMetaLocked(loop string, f fixtureLane) *studio.LaneCheckpointMeta {
	key := workLaneKey(loop, f.lane.ID)
	tb := checkTurnBoundaryLocked(f.lane, c.workEvents[key])
	meta := &studio.LaneCheckpointMeta{
		AtTurnBoundary: tb.Clean && !isDeclinedErrorClass(f.lane.ErrorClass),
	}
	if isDeclinedErrorClass(f.lane.ErrorClass) {
		meta.BoundaryReason = "declined_lane"
	} else if !tb.Clean {
		meta.BoundaryReason = tb.Reason
	}
	if c.eventsUnreadLocked() {
		meta.AtTurnBoundary, meta.BoundaryReason = false, "event_log_unreadable"
	}
	if recs := c.workCheckpoints[key]; len(recs) > 0 {
		last := recs[len(recs)-1]
		meta.LastCheckpointID = last.id
		at := last.at
		meta.LastCheckpointAt = &at
	}
	if diff, ok := c.workDiffs[key]; ok {
		meta.ReserveStatus = diff.Header.ReserveStatus
		meta.ReservePercent = diff.Header.ReservePercent
		if !isDeclinedErrorClass(f.lane.ErrorClass) {
			meta.SuggestCheckpoint = diff.Header.SuggestCheckpoint
			meta.SuggestReason = diff.Header.SuggestReason
		}
	}
	return meta
}

func (c *Core) PrepareWorkCheckpoint(_ context.Context, _, loop, lane string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.changes == "off" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "This panel is read-only."}
	}
	if !c.person && c.changes != "remote" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Checkpoint and handoff requires a person's Studio session."}
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The session form value did not match."}
	}
	var fl *fixtureLane
	for i := range c.lanes[loop] {
		if c.lanes[loop][i].lane.ID == lane {
			fl = &c.lanes[loop][i]
			break
		}
	}
	if fl == nil {
		return nil, errNoLane
	}
	var req studio.WorkCheckpointPrepareRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "The checkpoint request was not valid JSON."}
	}
	if isDeclinedErrorClass(fl.lane.ErrorClass) {
		return c.checkpointConflictLocked("This lane ended with a provider refusal or account restriction and cannot be handed off to another route.")
	}
	routeName := strings.TrimSpace(req.Route)
	if routeName == "" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "A destination route is required."}
	}
	dest, ok := c.checkpointRouteLocked(loop, routeName)
	if !ok {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "Destination route is not an enabled route on this loop or in the standard route list."}
	}
	if c.eventsUnreadLocked() {
		return nil, errEventsUnread
	}
	key := workLaneKey(loop, lane)
	events := c.workEvents[key]
	tb := checkTurnBoundaryLocked(fl.lane, events)
	if !tb.Clean {
		return c.checkpointConflictLocked(tb.Message)
	}
	now := c.now().UTC().Truncate(time.Second)
	c.nextForm++
	token := fmt.Sprintf("work-chk-form-%d", c.nextForm)
	packetID := fmt.Sprintf("chk-%06x", c.nextForm*2654435761&0xffffff)

	succID := ""
	succBranch := ""
	if req.SpawnSuccessor {
		if refusal := c.successorRefusalLocked(loop, dest); refusal != "" {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: refusal}
		}
		succID = strings.TrimSpace(req.SuccessorID)
		if succID == "" {
			short := strings.TrimPrefix(packetID, "chk-")
			base := lane
			if len(base) > 30 {
				base = strings.TrimRight(base[:30], "-")
			}
			succID = base + "-c-" + short
		}
		if !fixtureSuccessorIDPattern.MatchString(succID) {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: "Successor lane ID must be 1-40 lowercase letters, digits or dashes."}
		}
		for _, existing := range c.lanes[loop] {
			if existing.lane.ID == succID {
				return c.checkpointConflictLocked(fmt.Sprintf("Successor lane %q already exists on this loop.", succID))
			}
		}
		succBranch = strings.TrimSpace(req.SuccessorBranch)
		if succBranch == "" {
			succBranch = "lt/" + succID
		}
	}

	stronger, strongerWarning := false, ""
	if req.SpawnSuccessor {
		stronger, strongerWarning = c.successorStrongerLocked(loop, dest.model, dest.effort)
	}

	diffSummary := studio.WorkCheckpointDiffSummary{
		Available: false,
		Branch:    "cb/" + lane,
		Base:      "origin/main",
		Files:     []studio.LaneDiffFile{},
		Error:     "worktree unavailable",
	}
	srcSummary := studio.WorkCheckpointRouteSummary{
		Route:        fl.lane.Harness,
		Provider:     fl.lane.Harness,
		ProviderName: fl.lane.Harness,
	}
	d, hasDiff := c.workDiffs[key]
	if hasDiff {
		adds, dels := 0, 0
		for _, f := range d.Files {
			adds += f.Additions
			dels += f.Deletions
		}
		diffSummary = studio.WorkCheckpointDiffSummary{
			Available:      true,
			Branch:         d.Branch,
			Base:           d.Base,
			Ahead:          d.Ahead,
			Behind:         d.Behind,
			Dirty:          d.Dirty,
			StagedFiles:    d.StagedFiles,
			UnstagedFiles:  d.UnstagedFiles,
			UntrackedFiles: d.UntrackedFiles,
			Additions:      adds,
			Deletions:      dels,
			Files:          d.Files,
			OmittedFiles:   d.OmittedFiles,
		}
		srcSummary = studio.WorkCheckpointRouteSummary{
			Route:        d.Header.Route,
			Provider:     d.Header.Provider,
			ProviderName: d.Header.ProviderName,
			Model:        d.Header.Model,
			Effort:       d.Header.Effort,
			AccountID:    d.Header.AccountID,
			AccountLabel: d.Header.AccountLabel,
		}
		if srcSummary.Route == "" {
			srcSummary.Route = d.Header.Provider
		}
	}
	if hasDiff && c.laneFiles == "diff-unavailable" {
		diffSummary = studio.WorkCheckpointDiffSummary{Branch: d.Branch, Base: d.Base, Files: []studio.LaneDiffFile{}, Error: "worktree unavailable"}
	}

	recent := make([]studio.WorkCheckpointEventSummary, 0, len(events))
	for _, ev := range events {
		if ev.Kind == "message.assistant.delta" {
			continue
		}
		sum := ev.Summary
		if sum == "" {
			if ev.Text != "" {
				sum = ev.Text
			} else if ev.Kind == "turn.ended" && ev.StopReason != "" {
				sum = "Turn ended (" + ev.StopReason + ")"
			} else {
				sum = ev.Kind
			}
		}
		recent = append(recent, studio.WorkCheckpointEventSummary{
			Seq:     ev.Seq,
			At:      ev.At.UTC(),
			Kind:    ev.Kind,
			Summary: sum,
		})
	}
	if len(recent) > 12 {
		recent = recent[len(recent)-12:]
	}

	cortex := studio.WorkCheckpointCortexPointer{
		Configured: true,
		Project:    "example-app",
		IndexFile:  "MEMORY.md",
		RecallHint: "Run `looptender cortex recall` before searching conversation history.",
	}
	destSummary := studio.WorkCheckpointRouteSummary{
		Route:        dest.route,
		Source:       dest.source,
		Provider:     dest.provider,
		ProviderName: dest.providerName,
		Model:        dest.model,
		Effort:       dest.effort,
		AccountID:    dest.accountID,
		AccountLabel: dest.accountLabel,
	}
	destLine := fmt.Sprintf("Destination route: %s · %s (%s)", dest.route, dest.model, dest.effort)
	if dest.accountLabel != "" {
		destLine += " · account " + dest.accountLabel
	}
	carryOver := []string{
		destLine + ".",
		fmt.Sprintf("Git status: branch %s vs %s (ahead %d, behind %d; %d files, +%d/-%d).", diffSummary.Branch, diffSummary.Base, diffSummary.Ahead, diffSummary.Behind, len(diffSummary.Files)+diffSummary.OmittedFiles, diffSummary.Additions, diffSummary.Deletions),
		fmt.Sprintf("Recent activity: %d bounded event summaries through seq %d.", len(recent), tb.LastEventSeq),
		fmt.Sprintf("Cortex memory pointer: %s (%s).", cortex.Project, cortex.IndexFile),
	}
	note := strings.TrimSpace(req.Note)
	if note != "" {
		carryOver = append(carryOver, "Handoff note: "+note)
	}
	summaryText := fmt.Sprintf("# Checkpoint %s\n\nLane %s on loop %s handed off to %s.\n", packetID, lane, loop, dest.route)
	h := sha256.Sum256([]byte(loop + "\x00" + lane + "\x00" + packetID + "\x00" + dest.route + "\x00" + note))
	digest := "sha256:" + hex.EncodeToString(h[:])

	pkt := studio.WorkCheckpointPacket{
		Version:      1,
		ID:           packetID,
		CreatedAt:    now,
		Loop:         loop,
		Lane:         lane,
		Source:       srcSummary,
		Destination:  destSummary,
		Note:         note,
		TurnBoundary: tb,
		RecentEvents: recent,
		Diff:         diffSummary,
		Cortex:       cortex,
		CarryOver:    carryOver,
		SummaryText:  summaryText,
		Digest:       digest,
	}

	expires := now.Add(2 * time.Minute)
	needPasskey := c.changes == "remote"
	challenge := ""
	var options any
	if needPasskey {
		challenge = fmt.Sprintf("work-chk-ch-%d", c.nextForm)
		options = map[string]any{
			"publicKey": map[string]any{
				"challenge":        base64.RawURLEncoding.EncodeToString([]byte(challenge)),
				"rpId":             "localhost",
				"userVerification": "required",
			},
		}
	}

	c.workCheckpointForms[token] = pendingWorkCheckpoint{
		loop:            loop,
		lane:            lane,
		packet:          pkt,
		digest:          digest,
		spawnSuccessor:  req.SpawnSuccessor,
		successorID:     succID,
		successorBranch: succBranch,
		strongerRoute:   stronger,
		lastEventSeq:    tb.LastEventSeq,
		passkey:         needPasskey,
		challenge:       challenge,
		expires:         expires,
	}

	reply := studio.WorkCheckpointReply{
		SchemaVersion: studio.SchemaVersion,
		Preview: &studio.WorkCheckpointPreview{
			Action:               "checkpoint",
			Loop:                 loop,
			Lane:                 lane,
			Elevated:             true,
			Summary:              fmt.Sprintf("Checkpoint %s and hand off to %s", lane, dest.route),
			Digest:               digest,
			Form:                 token,
			ExpiresAt:            expires,
			SpawnSuccessor:       req.SpawnSuccessor,
			SuccessorID:          succID,
			SuccessorBranch:      succBranch,
			StrongerRoute:        stronger,
			StrongerRouteWarning: strongerWarning,
			Packet:               pkt,
		},
		Form:      token,
		Passkey:   needPasskey,
		Challenge: challenge,
		Options:   options,
	}
	return json.Marshal(reply)
}

func (c *Core) successorStrongerLocked(loop, model, effort string) (bool, string) {
	i := c.loopIndex(loop)
	if i < 0 || c.loops[i].Model == "" {
		return false, ""
	}
	return fixtureStrongerRoute(model, effort, c.loops[i].Model)
}

func checkpointResult(outcome, text string) (json.RawMessage, error) {
	return json.Marshal(studio.WorkCheckpointReply{
		SchemaVersion: studio.SchemaVersion,
		Result:        &studio.WorkCheckpointResult{Outcome: outcome, Text: text, Retry: true},
	})
}

func (c *Core) checkpointConflictLocked(text string) (json.RawMessage, error) {
	raw, err := json.Marshal(studio.WorkCheckpointReply{
		SchemaVersion: studio.SchemaVersion,
		Result: &studio.WorkCheckpointResult{
			Outcome: "refused",
			Text:    text,
			Retry:   true,
		},
	})
	if err != nil {
		return nil, err
	}
	return nil, &Refusal{Status: http.StatusConflict, Text: string(raw), JSON: true}
}

func (c *Core) ConfirmWorkCheckpoint(_ context.Context, _, loop, lane string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	if c.changes == "off" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "This panel is read-only."}
	}
	if !c.person && c.changes != "remote" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Checkpoint and handoff requires a person's Studio session."}
	}
	if form != c.form {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The session form value did not match."}
	}
	var req studio.WorkCheckpointConfirmRequest
	if err := json.Unmarshal(body, &req); err != nil {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "The confirm request was not valid JSON."}
	}
	if err := c.confirmActionFailureLocked(); err != nil {
		c.mu.Unlock()
		return nil, err
	}
	p, ok := c.workCheckpointForms[req.Form]
	delete(c.workCheckpointForms, req.Form)
	now := c.now().UTC().Truncate(time.Second)
	if !ok || p.loop != loop || p.lane != lane || !now.Before(p.expires) {
		c.mu.Unlock()
		return json.Marshal(studio.WorkCheckpointReply{
			SchemaVersion: studio.SchemaVersion,
			Result: &studio.WorkCheckpointResult{
				Outcome: "review_again",
				Text:    "Review this checkpoint again before confirming.",
				Retry:   true,
			},
		})
	}
	if p.passkey {
		if req.Challenge != p.challenge || len(req.Credential) == 0 {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Passkey verification is required. Nothing was changed."}
		}
		var cred map[string]any
		if json.Unmarshal(req.Credential, &cred) != nil || cred["id"] == nil {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Passkey verification failed. Nothing was changed."}
		}
	}
	if p.strongerRoute && !req.ConfirmStrongerRoute {
		c.mu.Unlock()
		return checkpointResult("refused", strongerRouteUnconfirmed+" If this review shows no such confirmation, use New lane in Studio on the loop's own device instead.")
	}
	if p.spawnSuccessor {
		dest, ok := c.checkpointRouteLocked(loop, p.packet.Destination.Route)
		if !ok || !dest.startsLane {
			c.mu.Unlock()
			return checkpointResult("review_again", "The destination route can no longer spawn a headless successor lane. Review it again.")
		}
		if c.successorRefusalLocked(loop, dest) != "" {
			c.mu.Unlock()
			return checkpointResult("review_again", "The loop's lane settings no longer allow the destination route. Review it again.")
		}
	}
	if p.spawnSuccessor && !p.strongerRoute {
		if now, _ := c.successorStrongerLocked(loop, p.packet.Destination.Model, p.packet.Destination.Effort); now {
			c.mu.Unlock()
			return checkpointResult("review_again", strongerRouteSinceReview)
		}
	}
	var fl *fixtureLane
	for i := range c.lanes[loop] {
		if c.lanes[loop][i].lane.ID == lane {
			fl = &c.lanes[loop][i]
			break
		}
	}
	if fl == nil {
		c.mu.Unlock()
		return nil, errNoLane
	}
	key := workLaneKey(loop, lane)
	tb := checkTurnBoundaryLocked(fl.lane, c.workEvents[key])
	if !tb.Clean || tb.LastEventSeq != p.lastEventSeq {
		c.mu.Unlock()
		return json.Marshal(studio.WorkCheckpointReply{
			SchemaVersion: studio.SchemaVersion,
			Result: &studio.WorkCheckpointResult{
				Outcome: "review_again",
				Text:    "New lane activity arrived since this checkpoint was prepared. Review it again.",
				Retry:   true,
			},
		})
	}
	seq := int64(len(c.workCheckpoints[key]) + 1)
	status := "recorded"
	var successor *studio.WorkLane
	text := fmt.Sprintf("Recorded checkpoint %s for handoff to %s.", p.packet.ID, p.packet.Destination.Route)
	if p.spawnSuccessor {
		status = "handed_off"
		harness := p.packet.Destination.Provider
		if harness == "" {
			harness = "claude-code"
		}
		newLane := studio.WorkLane{
			ID:        p.successorID,
			Kind:      "native",
			Name:      p.successorID,
			Harness:   harness,
			State:     "running",
			Phrase:    "Running",
			StartedAt: at(now),
		}
		c.lanes[loop] = append(c.lanes[loop], fixtureLane{
			lane:  newLane,
			brief: p.packet.SummaryText,
		})
		successor = &newLane
		text = fmt.Sprintf("Recorded checkpoint %s and started successor lane %s on route %s.", p.packet.ID, newLane.ID, p.packet.Destination.Route)
	}
	c.workCheckpoints[key] = append(c.workCheckpoints[key], recordedWorkCheckpoint{
		id:     p.packet.ID,
		at:     now,
		seq:    seq,
		status: status,
	})
	c.mu.Unlock()
	if successor != nil {
		c.broadcast()
	}
	return json.Marshal(studio.WorkCheckpointReply{
		SchemaVersion: studio.SchemaVersion,
		Result: &studio.WorkCheckpointResult{
			Outcome:       "done",
			Text:          text,
			CheckpointID:  p.packet.ID,
			Digest:        p.digest,
			Seq:           seq,
			Status:        status,
			SuccessorLane: successor,
		},
	})
}
