package fixturecore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/looptender/looptender-studio/studio"
)

type fixtureStandardRoute struct {
	id           string
	provider     string
	providerName string
	model        string
	effort       string
	group        string
	enter        string
	account      string
	accountLabel string
	probeModel   string
	switchAt     *float64
	disabled     bool
}

type fixtureLoopRouteConfig struct {
	mode                  string
	handoff               string
	allowsNewConversation bool
	current               string
	first                 studio.LoopRouteRow
	ownRoutes             []fixtureStandardRoute
	sendUsed              int64
	sendMax               int64
	timingOwn             string
	timingReserve         int64
	revision              int
	headless              bool
}

type pendingRoute struct {
	action           string
	loopKey          string
	id               string
	to               int
	ladder           []fixtureStandardRoute
	allowance        int64
	reserve          int64
	expectedRevision string
	standardRev      int
	loopRev          int
	timingOff        bool
	expires          time.Time
	route            fixtureStandardRoute
	at               int
}

func f64(v float64) *float64 { return &v }

func initialStandardRoutes() []fixtureStandardRoute {
	return []fixtureStandardRoute{
		{
			id:           "claude-opus-a",
			provider:     "claude-code",
			providerName: "Claude Code",
			model:        "claude-opus-5-5",
			effort:       "high",
			group:        "claude-pro-a",
			enter:        "same_conversation",
			account:      "acct-1",
			accountLabel: "claude-a",
			probeModel:   "claude-haiku-4-5",
			switchAt:     f64(0.85),
		},
		{
			id:           "codex-high-a",
			provider:     "codex",
			providerName: "Codex",
			model:        "gpt-5.3-codex",
			effort:       "high",
			group:        "codex-plus-a",
			enter:        "new_conversation",
			account:      "acct-3",
			accountLabel: "codex-a",
			probeModel:   "gpt-5.3-codex-mini",
			switchAt:     f64(0.90),
		},
		{
			id:           "claude-sonnet-b",
			provider:     "claude-code",
			providerName: "Claude Code",
			model:        "claude-sonnet-5-5",
			effort:       "medium",
			group:        "claude-pro-b",
			enter:        "same_conversation",
			account:      "acct-2",
			accountLabel: "claude-b",
		},
		{
			id:           "cursor-grok",
			provider:     "cursor",
			providerName: "Grok Build",
			model:        "grok-build",
			enter:        "new_conversation",
			account:      "acct-4",
			accountLabel: "Grok Build",
			disabled:     true,
		},
	}
}

func initialLoopRouteConfigs() map[string]*fixtureLoopRouteConfig {
	return map[string]*fixtureLoopRouteConfig{
		"k-site": {
			mode:    "standard",
			handoff: "off",
			current: "claude-opus-a",
			first: studio.LoopRouteRow{
				Rank: 1, ID: "primary", Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-opus-5-5", Effort: "high",
				Group: "claude-pro-a", Enter: "same_conversation", Source: "primary", Current: true, Healthy: true,
			},
			sendUsed: 4, sendMax: 50, revision: 1,
		},
		"k-old": {
			mode:    "standard",
			handoff: "off",
			current: "claude-opus-a",
			first: studio.LoopRouteRow{
				Rank: 1, ID: "primary", Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-opus-5-5", Effort: "high",
				Group: "claude-pro-a", Enter: "same_conversation", Source: "primary", Healthy: true,
			},
			revision: 1,
		},
		"k-api": {
			mode:                  "standard",
			handoff:               "on",
			allowsNewConversation: true,
			current:               "claude-opus-a",
			first: studio.LoopRouteRow{
				Rank:         1,
				ID:           "primary",
				Provider:     "claude-code",
				ProviderName: "Claude Code",
				Model:        "claude-opus-5-5",
				Effort:       "high",
				Group:        "claude-pro-a",
				Enter:        "same_conversation",
				Source:       "primary",
				SwitchAt:     f64(0.85),
				Current:      true,
				Healthy:      true,
			},
			sendUsed:      59,
			sendMax:       200,
			timingOwn:     "on",
			timingReserve: 15,
			revision:      1,
		},
		"k-docs": {
			mode:                  "own",
			handoff:               "on",
			allowsNewConversation: false,
			current:               "claude-sonnet-b",
			first: studio.LoopRouteRow{
				Rank:         1,
				ID:           "primary",
				Provider:     "claude-code",
				ProviderName: "Claude Code",
				Model:        "claude-sonnet-5-5",
				Effort:       "medium",
				Group:        "claude-pro-a",
				Enter:        "same_conversation",
				Source:       "primary",
				Current:      true,
				Healthy:      true,
			},
			ownRoutes: []fixtureStandardRoute{
				{
					id:           "claude-sonnet-b",
					provider:     "claude-code",
					providerName: "Claude Code",
					model:        "claude-sonnet-5-5",
					effort:       "medium",
					group:        "claude-pro-b",
					enter:        "same_conversation",
					account:      "acct-2",
					accountLabel: "claude-b",
					switchAt:     f64(0.80),
				},
				{
					id:           "codex-high-a",
					provider:     "codex",
					providerName: "Codex",
					model:        "gpt-5.3-codex",
					effort:       "high",
					group:        "codex-plus-a",
					enter:        "new_conversation",
					account:      "acct-3",
					accountLabel: "codex-a",
				},
			},
			sendUsed:      186,
			sendMax:       200,
			timingOwn:     "on",
			timingReserve: 10,
			revision:      1,
		},
		"k-batch": {
			headless:              true,
			mode:                  "none",
			handoff:               "off",
			allowsNewConversation: false,
			first: studio.LoopRouteRow{
				Rank:         1,
				ID:           "primary",
				Provider:     "codex",
				ProviderName: "Codex",
				Model:        "gpt-5.3-codex",
				Effort:       "high",
				Group:        "codex-plus-a",
				Enter:        "same_conversation",
				Source:       "primary",
				Current:      true,
				Healthy:      true,
			},
			sendUsed:      12,
			sendMax:       100,
			timingOwn:     "off",
			timingReserve: 0,
			revision:      1,
		},
	}
}

func (c *Core) standardRevisionStringLocked() string {
	return fmt.Sprintf("std-rev-%d", c.routesRevision)
}

func (c *Core) loopRevisionStringLocked(key string) string {
	cfg := c.loopRoutes[key]
	if cfg == nil {
		return ""
	}
	if cfg.mode == "standard" {
		return c.standardRevisionStringLocked()
	}
	return fmt.Sprintf("loop-%s-rev-%d", key, cfg.revision)
}

func (c *Core) Routes(_ context.Context, identifiers bool) (json.RawMessage, error) {
	if err := c.readFailure("routes"); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now().UTC().Truncate(time.Second)
	if c.changes == "remote" {
		identifiers = false
	}
	swState := "on"
	swCan := []string{"timing_off"}
	if c.timingOff {
		swState = "off"
		swCan = []string{"timing_on"}
	}
	stdRoutes := make([]studio.StandardRoute, 0, len(c.standardRoutes))
	for i, rt := range c.standardRoutes {
		row := studio.StandardRoute{
			Rank:         i + 1,
			Provider:     rt.provider,
			ProviderName: rt.providerName,
			Model:        rt.model,
			Effort:       rt.effort,
			Enter:        rt.enter,
			AccountLabel: rt.accountLabel,
			SwitchAt:     rt.switchAt,
			Disabled:     rt.disabled,
			StartsLane:   c.routeStartsLaneLocked("", rt.id),
		}
		if identifiers {
			row.ID = rt.id
			row.Group = rt.group
			row.Account = rt.account
			row.ProbeModel = rt.probeModel
		}
		stdRoutes = append(stdRoutes, row)
	}
	stdState := "ok"
	if c.standardMissing {
		stdState, stdRoutes = "missing", []studio.StandardRoute{}
	}
	if c.standardEmpty {
		stdRoutes = []studio.StandardRoute{}
	}
	followers := []string{}
	loopsOut := make([]studio.LoopRoutes, 0, len(c.loops))
	for _, l := range c.loops {
		cfg, ok := c.loopRoutes[l.Key]
		if !ok {
			continue
		}
		if cfg.mode == "standard" {
			followers = append(followers, l.Key)
		}
		first := cfg.first
		first.StartsLane = c.routeStartsLaneLocked(l.Key, first.ID)
		if !identifiers {
			first.ID = ""
			first.Group = ""
		}
		srcRoutes := c.standardRoutes
		sourceLabel := "standard"
		if cfg.mode == "own" {
			srcRoutes = cfg.ownRoutes
			sourceLabel = "own"
		} else if cfg.mode == "none" {
			srcRoutes = nil
		}
		rows := make([]studio.LoopRouteRow, 0, len(srcRoutes))
		for _, rt := range srcRoutes {
			if !cfg.follows(rt) {
				continue
			}
			r := studio.LoopRouteRow{
				Rank:         len(rows) + 2,
				Provider:     rt.provider,
				ProviderName: rt.providerName,
				Model:        rt.model,
				Effort:       rt.effort,
				Enter:        rt.enter,
				Source:       sourceLabel,
				SwitchAt:     rt.switchAt,
				Current:      rt.id == cfg.current,
				Disabled:     rt.disabled,
				Healthy:      !rt.disabled,
				StartsLane:   c.routeStartsLaneLocked(l.Key, rt.id),
			}
			if identifiers {
				r.ID = rt.id
				r.Group = rt.group
			}
			rows = append(rows, r)
		}
		mode := cfg.mode
		if (c.standardMissing || c.standardEmpty) && mode == "standard" {
			rows = []studio.LoopRouteRow{}
		}
		can := []string{"set_send_allowance", "set_timing_reserve"}
		switch mode {
		case "standard":
			can = append([]string{"own"}, can...)
		case "own":
			can = append([]string{"follow_standard", "ladder", "move", "off", "on", "remove"}, can...)
		default:
			can = append([]string{"follow_standard"}, can...)
		}
		addReason := fixtureAddReason(cfg)
		if addReason == "" {
			can = append(can, "add")
		}
		rem := cfg.sendMax - cfg.sendUsed
		if rem < 0 {
			rem = 0
		}
		activeTiming := !c.timingOff && cfg.timingOwn == "on" && cfg.timingReserve > 0
		lr := studio.LoopRoutes{
			Key:                   l.Key,
			Name:                  l.Name,
			Mode:                  mode,
			Revision:              c.loopRevisionStringLocked(l.Key),
			Handoff:               cfg.handoff,
			AllowsNewConversation: cfg.allowsNewConversation,
			First:                 &first,
			Routes:                rows,
			Skipped:               []studio.SkippedRoute{},
			Warnings:              []string{},
			SendAllowance: &studio.LoopSendAllowance{
				Configured: cfg.sendMax > 0,
				Used:       cfg.sendUsed,
				Max:        cfg.sendMax,
				Remaining:  rem,
			},
			Timing: &studio.LoopTimingView{
				Switch:         swState,
				Own:            cfg.timingOwn,
				Active:         activeTiming,
				ReservePercent: float64(cfg.timingReserve),
				Reserve:        fmt.Sprintf("%d%%", cfg.timingReserve),
				Changes:        []studio.RouteTimingChange{},
			},
			Can:       can,
			AddReason: addReason,
		}
		if identifiers {
			lr.Current = cfg.current
		}
		loopsOut = append(loopsOut, lr)
	}
	doc := studio.RoutesDoc{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        now,
		Identifiers:   identifiers,
		TimingSwitch: studio.RouteTimingSwitch{
			State:   swState,
			Off:     c.timingOff,
			Can:     swCan,
			History: slices.Clone(c.timingHistory),
		},
		Standard: studio.StandardRoutes{
			State:             stdState,
			Revision:          c.standardRevisionStringLocked(),
			DefaultRouteOrder: c.defaultRouteOrder,
			Routes:            stdRoutes,
			Followers:         followers,
			Can:               []string{"add", "ladder", "move", "off", "on", "remove"},
		},
		AddAccounts: c.routeAddAccountsLocked(identifiers),
		AddOmitted:  c.routeAddOmittedLocked(),
		AddEfforts:  c.routeAddEffortsLocked(identifiers),
		Loops:       loopsOut,
		Omitted:     0,
	}
	return json.Marshal(doc)
}

func (c *Core) RoutesPreview(_ context.Context, scope, loopKey, limitedRaw, host string, identifiers bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now().UTC().Truncate(time.Second)
	if c.changes == "remote" {
		identifiers = false
	}
	if scope == "" {
		if loopKey != "" {
			scope = "loop"
		} else {
			scope = "standard"
		}
	}
	if scope != "standard" && scope != "loop" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	if host != "" && host != "chat" && host != "headless" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	if host == "" {
		host = "chat"
	}
	limitedRanks := []int{}
	limitedIDs := []string{}
	if strings.TrimSpace(limitedRaw) != "" {
		for _, tok := range strings.Split(limitedRaw, ",") {
			part := strings.TrimSpace(tok)
			if part == "" {
				return nil, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
			}
			if rank, err := strconv.Atoi(part); err == nil {
				if rank < 1 || rank > 32 {
					return nil, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
				}
				if !slices.Contains(limitedRanks, rank) {
					limitedRanks = append(limitedRanks, rank)
				}
			} else {
				limitedIDs = append(limitedIDs, part)
			}
		}
	}

	var src []fixtureStandardRoute
	var loopName string
	var usesStd bool
	var rev string
	if scope == "loop" {
		if loopKey == "" {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
		cfg, ok := c.loopRoutes[loopKey]
		if !ok {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "not found"}
		}
		for _, l := range c.loops {
			if l.Key == loopKey {
				loopName = l.Name
				break
			}
		}
		usesStd = cfg.mode == "standard"
		rev = c.loopRevisionStringLocked(loopKey)
		if cfg.mode == "own" {
			src = cfg.ownRoutes
		} else if cfg.mode == "standard" {
			for _, rt := range c.standardRoutes {
				if cfg.follows(rt) {
					src = append(src, rt)
				}
			}
		}
		first := fixtureStandardRoute{id: cfg.first.ID, provider: cfg.first.Provider, providerName: cfg.first.ProviderName, model: cfg.first.Model, effort: cfg.first.Effort, group: cfg.first.Group, enter: cfg.first.Enter, switchAt: cfg.first.SwitchAt}
		src = append([]fixtureStandardRoute{first}, src...)
	} else {
		rev = c.standardRevisionStringLocked()
		src = c.standardRoutes
	}

	ladder := make([]studio.RoutePlanRung, 0, len(src))
	readyCount := 0
	for i, rt := range src {
		rank := i + 1
		isLim := slices.Contains(limitedRanks, rank) || slices.Contains(limitedIDs, rt.id)
		badge := "ready"
		tone := "good"
		label := "Ready"
		reachable := !rt.disabled
		skipReason := ""
		if rt.disabled {
			badge = "disabled"
			tone = "muted"
			label = "Off"
			skipReason = "Disabled by person."
		} else if isLim {
			badge = "limited"
			tone = "limit"
			label = "Simulated limit"
			skipReason = "Simulated at usage limit."
		} else {
			readyCount++
		}
		rung := studio.RoutePlanRung{
			Rank:         rank,
			Primary:      rank == 1,
			Provider:     rt.provider,
			AccountLabel: rt.accountLabel,
			Model:        rt.model,
			Effort:       rt.effort,
			Takeover:     rt.enter,
			Health:       "healthy",
			Disabled:     rt.disabled,
			Badge:        badge,
			BadgeTone:    tone,
			BadgeLabel:   label,
			Reachable:    reachable,
			SkipReason:   skipReason,
		}
		if rt.switchAt != nil {
			rung.SwitchAt = *rt.switchAt
		}
		if identifiers {
			rung.ID = rt.id
			rung.AccountHandle = rt.account
			rung.Group = rt.group
		}
		ladder = append(ladder, rung)
	}

	steps := []studio.RoutePlanSimStep{}
	winnerRank := 0
	winnerID := ""
	for _, rung := range ladder {
		if rung.Disabled {
			steps = append(steps, studio.RoutePlanSimStep{
				FromRank: rung.Rank,
				ToRank:   rung.Rank,
				Action:   "skip",
				Reason:   "disabled",
				Label:    fmt.Sprintf("Skip #%d (%s %s): turned off.", rung.Rank, rung.Provider, rung.Model),
			})
			continue
		}
		if rung.Badge == "limited" {
			steps = append(steps, studio.RoutePlanSimStep{
				FromRank: rung.Rank,
				ToRank:   rung.Rank,
				Action:   "skip",
				Reason:   "limited",
				Label:    fmt.Sprintf("Skip #%d (%s %s): simulated at limit.", rung.Rank, rung.Provider, rung.Model),
			})
			continue
		}
		winnerRank = rung.Rank
		winnerID = rung.ID
		action := "stay"
		label := fmt.Sprintf("Stay on #%d (%s %s).", rung.Rank, rung.Provider, rung.Model)
		if rung.Rank > 1 {
			action = "switch"
			label = fmt.Sprintf("Switch to #%d (%s %s).", rung.Rank, rung.Provider, rung.Model)
		}
		steps = append(steps, studio.RoutePlanSimStep{
			FromRank: 1,
			ToRank:   rung.Rank,
			Action:   action,
			Reason:   "available",
			Label:    label,
		})
		break
	}

	outcome := "wait"
	verdict := "No available fallback route; loop waits for a limit reset."
	if winnerRank == 1 {
		outcome = "stay"
		verdict = fmt.Sprintf("Stays on rank #1 (%s %s).", ladder[0].Provider, ladder[0].Model)
	} else if winnerRank > 1 {
		outcome = "switched"
		w := ladder[winnerRank-1]
		verdict = fmt.Sprintf("Switches to rank #%d (%s %s).", winnerRank, w.Provider, w.Model)
	}
	sim := &studio.RoutePlanSimulation{
		LimitedRanks: limitedRanks,
		LimitedIDs:   []string{},
		Steps:        steps,
		Outcome:      outcome,
		WinnerRank:   winnerRank,
		Verdict:      verdict,
	}
	if identifiers {
		sim.LimitedIDs = limitedIDs
		sim.WinnerID = winnerID
	}

	armedState := "armed"
	armedLabel := "Armed"
	armedReason := fmt.Sprintf("%d ready route(s) available for %s.", readyCount, host)
	if readyCount == 0 {
		armedState = "exhausted"
		armedLabel = "No ready routes"
		armedReason = "All routes are disabled or simulated limited."
	}

	doc := studio.RoutesPreviewDoc{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        now,
		Identifiers:   identifiers,
		Plan: studio.RoutePlanResult{
			SchemaVersion: 1,
			Scope:         scope,
			LoopKey:       loopKey,
			LoopName:      loopName,
			UsesStandard:  usesStd,
			Revision:      rev,
			Triggers:      "limit or switch threshold",
			Ladder:        ladder,
			Armed: studio.RoutePlanArmed{
				State:       armedState,
				Label:       armedLabel,
				ReadyCount:  readyCount,
				TotalCount:  len(ladder),
				BackupCount: max(0, readyCount-1),
				Reason:      armedReason,
			},
			Simulation: sim,
		},
	}
	return json.Marshal(doc)
}

func (c *Core) checkRoutesEditGuard() error {
	if c.changes == "remote" || !c.person {
		return &Refusal{Status: http.StatusForbidden, Text: "Route changes require a person's own local Studio session."}
	}
	if c.changes != "all" {
		return &Refusal{Status: http.StatusForbidden, Text: "refused: this Studio session only allows loop controls (pause, stop, resume); restart with looptender panel --allow-changes --studio for route changes"}
	}
	return nil
}

func decodeRouteActionRequest(body json.RawMessage, prepare bool) (studio.RouteActionRequest, error) {
	var req studio.RouteActionRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	validActions := map[string]bool{
		"ladder": true, "add": true, "move": true, "off": true, "on": true, "remove": true,
		"follow_standard": true, "own": true, "set_send_allowance": true,
		"timing_off": true, "timing_on": true, "set_timing_reserve": true,
	}
	if !validActions[req.Action] {
		return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	if !prepare {
		if req.ID != "" || req.To != 0 || len(req.Order) > 0 || len(req.Disabled) > 0 || len(req.SwitchAt) > 0 || req.ExpectedRevision != "" || req.Allowance != nil || req.Reserve != nil || req.Account != "" || req.Model != "" || req.Effort != "" || req.Limit != "" || req.Behavior != "" || req.NewConversation || req.At != 0 {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
		return req, nil
	}
	if req.Action != "add" && (req.Account != "" || req.Model != "" || req.Effort != "" || req.Limit != "" || req.Behavior != "" || req.NewConversation || req.At != 0) {
		return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
	}
	switch req.Action {
	case "add":
		if req.Account == "" || req.Model == "" || req.Limit == "" || req.Behavior == "" || req.At < 0 || req.ID != "" || req.To != 0 || len(req.Account) > 64 || len(req.Model) > 128 || len(req.Effort) > 64 || len(req.Limit) > 128 {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
	case "move":
		if req.ID == "" || req.To < 1 {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
	case "off", "on", "remove":
		if req.ID == "" {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
	case "ladder":
		if len(req.Order) == 0 {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
		for _, v := range req.SwitchAt {
			if v < 0 || v > 1 {
				return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
			}
		}
	case "follow_standard", "own":
		if req.Loop == "" {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
	case "set_send_allowance":
		if req.Loop == "" || req.Allowance == nil || *req.Allowance <= 0 {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
	case "set_timing_reserve":
		if req.Loop == "" || req.Reserve == nil || *req.Reserve < 0 || *req.Reserve > 99 {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
	case "timing_off", "timing_on":
		if req.Loop != "" {
			return studio.RouteActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "invalid request"}
		}
	}
	return req, nil
}

func (c *Core) PrepareRoutes(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkRoutesEditGuard(); err != nil {
		return nil, err
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	req, err := decodeRouteActionRequest(body, true)
	if err != nil {
		return nil, err
	}
	var loopCfg *fixtureLoopRouteConfig
	loopName := ""
	if req.Loop != "" {
		var ok bool
		loopCfg, ok = c.loopRoutes[req.Loop]
		if !ok {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "not found"}
		}
		for _, l := range c.loops {
			if l.Key == req.Loop {
				loopName = l.Name
				break
			}
		}
	}
	if req.ExpectedRevision != "" {
		curRev := c.standardRevisionStringLocked()
		if req.Loop != "" {
			curRev = c.loopRevisionStringLocked(req.Loop)
		}
		if req.ExpectedRevision != curRev {
			return nil, &Refusal{Status: http.StatusConflict, Text: `{"schemaVersion":2,"result":{"outcome":"conflict","text":"Routes changed elsewhere. Reload and review again; nothing was changed.","retry":true}}`, JSON: true}
		}
	}

	var title, confirm, summary string
	var lines [][]studio.TextPart
	var loopsAtLimit []studio.ReviewAtLimit
	p := pendingRoute{
		action:           req.Action,
		loopKey:          req.Loop,
		id:               req.ID,
		to:               req.To,
		expectedRevision: req.ExpectedRevision,
		standardRev:      c.routesRevision,
		timingOff:        c.timingOff,
		expires:          c.now().UTC().Truncate(time.Second).Add(2 * time.Minute),
	}
	if loopCfg != nil {
		p.loopRev = loopCfg.revision
	}

	switch req.Action {
	case "add":
		rt, at, refusal := c.planRouteAddLocked(req, loopCfg)
		if refusal != "" {
			return refused("refused", refusal, false)
		}
		p.route, p.at = rt, at
		title, confirm, summary, lines = c.routeAddPreviewLocked(req, loopCfg, loopName, rt, at)
		loopsAtLimit = c.routeAddAtLimitLocked(req.Loop)
	case "timing_off":
		title = "Turn device timing switch off"
		confirm = "Turn off"
		lines = [][]studio.TextPart{{{T: "Turn off automatic timing-based route switching across all loops on this device."}}}
	case "timing_on":
		title = "Turn device timing switch on"
		confirm = "Turn on"
		lines = [][]studio.TextPart{{{T: "Re-enable automatic timing-based route switching for loops with a reserve configured."}}}
	case "move":
		title = fmt.Sprintf("Move route to position #%d", req.To)
		confirm = "Move route"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Move %s to rank #%d.", req.ID, req.To)}}}
	case "off":
		title = "Turn route off"
		confirm = "Turn off"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Disable %s so it will be skipped during failover.", req.ID)}}}
	case "on":
		title = "Turn route on"
		confirm = "Turn on"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Re-enable %s for failover.", req.ID)}}}
	case "remove":
		title = "Remove route"
		confirm = "Remove"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Remove %s from the route list.", req.ID)}}}
	case "ladder":
		next, refusal := c.planLadderLocked(req, loopCfg)
		if refusal != "" {
			return refused("refused", refusal, false)
		}
		if next == nil {
			return refused("unchanged", "Routes already match the requested arrangement. Nothing was changed.", false)
		}
		p.ladder = next
		title = "Update route ladder and thresholds"
		confirm = "Save ladder"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Save updated route order and switch thresholds (%d routes).", len(req.Order))}}}
	case "follow_standard":
		title = fmt.Sprintf("Follow standard routes for %s", loopName)
		confirm = "Follow standard"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Switch %s to follow the device's standard route order.", loopName)}}}
	case "own":
		title = fmt.Sprintf("Pin own route list for %s", loopName)
		confirm = "Pin own list"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Give %s its own copy of the current standard routes.", loopName)}}}
	case "set_send_allowance":
		p.allowance = *req.Allowance
		title = fmt.Sprintf("Set send allowance for %s", loopName)
		confirm = "Save allowance"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Set maximum sends for %s to %d.", loopName, p.allowance)}}}
	case "set_timing_reserve":
		p.reserve = *req.Reserve
		title = fmt.Sprintf("Set timing reserve for %s", loopName)
		confirm = "Save reserve"
		lines = [][]studio.TextPart{{{T: fmt.Sprintf("Set timing reserve for %s to %d%%.", loopName, p.reserve)}}}
	}

	c.nextForm++
	token := fmt.Sprintf("routes-form-%d", c.nextForm)
	c.routeForms[token] = p
	key := "routes"
	if req.Loop != "" {
		key = req.Loop
	}
	return reply(studio.ChangeReply{
		Preview: &studio.Preview{
			Action:    req.Action,
			Key:       key,
			Title:     title,
			Summary:   summary,
			Lines:     lines,
			Confirm:   confirm,
			Form:      token,
			ExpiresAt: p.expires,

			LoopsAtLimit: loopsAtLimit,
		},
	})
}

func (c *Core) ConfirmRoutes(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkRoutesEditGuard(); err != nil {
		return nil, err
	}
	req, err := decodeRouteActionRequest(body, false)
	if err != nil {
		return nil, err
	}
	p, ok := c.routeForms[form]
	delete(c.routeForms, form)
	now := c.now().UTC().Truncate(time.Second)
	if !ok || now.After(p.expires) || p.action != req.Action || p.loopKey != req.Loop {
		return refused("review_again", "This review has expired or was already used. Review again.", true)
	}
	if p.standardRev != c.routesRevision || p.timingOff != c.timingOff {
		return refused("review_again", "Routes changed since this review was prepared. Review again.", true)
	}
	var loopCfg *fixtureLoopRouteConfig
	if p.loopKey != "" {
		loopCfg = c.loopRoutes[p.loopKey]
		if loopCfg == nil || loopCfg.revision != p.loopRev {
			return refused("review_again", "Loop routes changed since this review was prepared. Review again.", true)
		}
	}

	targetList := &c.standardRoutes
	if loopCfg != nil && loopCfg.mode == "own" {
		targetList = &loopCfg.ownRoutes
	}

	var text string
	switch p.action {
	case "add":
		text = c.applyRouteAddLocked(p, loopCfg)
	case "timing_off":
		c.timingOff = true
		c.timingHistory = append([]studio.RouteTimingChange{{At: at(now), By: "person", Action: "timing_off", Summary: "Turned timing switch off."}}, c.timingHistory...)
		text = "Device timing switch turned off."
	case "timing_on":
		c.timingOff = false
		c.timingHistory = append([]studio.RouteTimingChange{{At: at(now), By: "person", Action: "timing_on", Summary: "Turned timing switch on."}}, c.timingHistory...)
		text = "Device timing switch turned on."
	case "move":
		list := *targetList
		idx := -1
		for i, rt := range list {
			if rt.id == p.id {
				idx = i
				break
			}
		}
		if idx < 0 || p.to < 1 || p.to > len(list) {
			return refused("refused", "Route not found.", false)
		}
		item := list[idx]
		list = append(list[:idx], list[idx+1:]...)
		pos := p.to - 1
		list = append(list[:pos], append([]fixtureStandardRoute{item}, list[pos:]...)...)
		*targetList = list
		text = fmt.Sprintf("Moved route to rank #%d.", p.to)
	case "off", "on":
		list := *targetList
		found := false
		for i := range list {
			if list[i].id == p.id {
				list[i].disabled = p.action == "off"
				found = true
				break
			}
		}
		if !found {
			return refused("refused", "Route not found.", false)
		}
		*targetList = list
		if p.action == "off" {
			text = "Route turned off."
		} else {
			text = "Route turned on."
		}
	case "remove":
		list := *targetList
		next := make([]fixtureStandardRoute, 0, len(list))
		found := false
		for _, rt := range list {
			if rt.id == p.id {
				found = true
				continue
			}
			next = append(next, rt)
		}
		if !found {
			return refused("refused", "Route not found.", false)
		}
		*targetList = next
		text = "Route removed."
	case "ladder":
		*targetList = p.ladder
		text = "Saved route order and switch thresholds."
	case "follow_standard":
		loopCfg.mode = "standard"
		loopCfg.ownRoutes = nil
		text = "Loop now follows standard routes."
	case "own":
		loopCfg.mode = "own"
		loopCfg.ownRoutes = slices.Clone(c.standardRoutes)
		text = "Pinned own route list for loop."
	case "set_send_allowance":
		loopCfg.sendMax = p.allowance
		text = fmt.Sprintf("Updated send allowance to %d.", p.allowance)
	case "set_timing_reserve":
		loopCfg.timingReserve = p.reserve
		if p.reserve > 0 {
			loopCfg.timingOwn = "on"
		} else {
			loopCfg.timingOwn = "off"
		}
		text = fmt.Sprintf("Updated timing reserve to %d%%.", p.reserve)
	}

	if loopCfg != nil {
		loopCfg.revision++
	} else {
		c.routesRevision++
	}
	return reply(studio.ChangeReply{
		Result: &studio.Result{Outcome: "done", Text: text},
	})
}

const fixtureLadderRefusal = "The route change was refused (not_possible). Review the current list before trying again."

func (c *Core) planLadderLocked(req studio.RouteActionRequest, loopCfg *fixtureLoopRouteConfig) ([]fixtureStandardRoute, string) {
	current, order := c.standardRoutes, req.Order
	for id := range req.SwitchAt {
		if !slices.Contains(req.Order, id) {
			return nil, "Every switchAt route ID must appear in the route order. Nothing was changed."
		}
	}
	if loopCfg != nil {
		if loopCfg.mode != "own" || len(order) < 2 || order[0] != loopCfg.first.ID {
			return nil, fixtureLadderRefusal
		}
		firstAt := 0.0
		if loopCfg.first.SwitchAt != nil {
			firstAt = *loopCfg.first.SwitchAt
		}
		if v, ok := req.SwitchAt[order[0]]; ok && v != firstAt {
			return nil, fixtureLadderRefusal
		}
		current, order = loopCfg.ownRoutes, order[1:]
	}
	next := make([]fixtureStandardRoute, 0, len(order))
	seen := map[string]bool{}
	for _, id := range order {
		i := slices.IndexFunc(current, func(rt fixtureStandardRoute) bool { return rt.id == id })
		if i < 0 || seen[id] {
			return nil, fixtureLadderRefusal
		}
		seen[id] = true
		rt := current[i]
		rt.disabled = slices.Contains(req.Disabled, id)
		if req.SwitchAt != nil {
			rt.switchAt = nil
			if v := req.SwitchAt[id]; v > 0 && v < 1 {
				rt.switchAt = f64(v)
			}
		}
		next = append(next, rt)
	}
	for _, id := range req.Disabled {
		if !seen[id] {
			return nil, fixtureLadderRefusal
		}
	}
	if loopCfg != nil && loopCfg.current != loopCfg.first.ID && slices.ContainsFunc(current, func(rt fixtureStandardRoute) bool { return rt.id == loopCfg.current }) && (!seen[loopCfg.current] || slices.Contains(req.Disabled, loopCfg.current)) {
		return nil, fixtureLadderRefusal
	}
	if slices.EqualFunc(current, next, func(a, b fixtureStandardRoute) bool {
		return a.id == b.id && a.disabled == b.disabled && (a.switchAt == nil) == (b.switchAt == nil) && (a.switchAt == nil || *a.switchAt == *b.switchAt)
	}) {
		return nil, ""
	}
	return next, ""
}

func fixtureAddReason(cfg *fixtureLoopRouteConfig) string {
	switch {
	case cfg.mode == "standard":
		return "follows_standard"
	case !cfg.headless:
		return "conversation_loop"
	}
	return ""
}

const (
	fixtureAddRefusalBilling      = "This account is recorded as metered or local. Metered and local routes are added with `looptender routes add --billing` for now. Nothing was changed."
	fixtureAddRefusalConversation = "Studio adds headless routes for a catalog account. A route that continues or starts a BB conversation is added with `looptender routes add` for now. Nothing was changed."
)

func fixtureAccountMetered(id string) bool { return id == "acct-7" }

func (c *Core) routeAddOmittedLocked() int {
	n := 0
	for _, a := range c.accounts {
		if (a.Provider == "claude-code" || a.Provider == "codex") && fixtureAccountMetered(a.ID) {
			n++
		}
	}
	return n
}

func (c *Core) routeAddAccountsLocked(identifiers bool) []studio.RouteAddAccount {
	out := []studio.RouteAddAccount{}
	for _, a := range c.accounts {
		if a.Provider != "claude-code" && a.Provider != "codex" {
			continue
		}
		if fixtureAccountMetered(a.ID) {
			continue
		}
		limit := ""
		for _, r := range c.standardRoutes {
			if identifiers && !c.standardMissing && !c.standardEmpty && r.account == a.ID && limit == "" {
				limit = r.group
			}
		}
		out = append(out, studio.RouteAddAccount{Account: a.ID, Label: a.Label, Provider: a.Provider, ProviderName: a.ProviderName, Selection: "explicit_directory", Enter: []string{"headless"}, Limit: limit})
	}
	return out
}

func fixtureUnprintable(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r)
}

func fixtureValidRouteName(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") || !utf8.ValidString(s) {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || fixtureUnprintable(r)
	})
}

func fixtureValidLimitLabel(s string) bool {
	return s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.") == ""
}

func (c *Core) planRouteAddLocked(req studio.RouteActionRequest, loopCfg *fixtureLoopRouteConfig) (fixtureStandardRoute, int, string) {
	if fixtureAccountMetered(req.Account) {
		return fixtureStandardRoute{}, 0, fixtureAddRefusalBilling
	}
	if req.Behavior != "headless" {
		return fixtureStandardRoute{}, 0, fixtureAddRefusalConversation
	}
	var acct *studio.RouteAddAccount
	for _, a := range c.routeAddAccountsLocked(false) {
		if a.Account == req.Account {
			copy := a
			acct = &copy
		}
	}
	if acct == nil {
		return fixtureStandardRoute{}, 0, "Choose an existing Claude Code or Codex account selection. Nothing was changed."
	}
	if !slices.Contains(acct.Enter, req.Behavior) {
		return fixtureStandardRoute{}, 0, "This account cannot run a route that way. Nothing was changed."
	}
	if req.Behavior == "new_conversation" && !req.NewConversation {
		return fixtureStandardRoute{}, 0, "Starting a conversation requires explicit permission. Nothing was changed."
	}
	if !fixtureValidRouteName(req.Model) || (req.Effort != "" && (!fixtureValidRouteName(req.Effort) || strings.ContainsRune(req.Effort, '/'))) {
		return fixtureStandardRoute{}, 0, "Enter a plain model name and, if used, a plain effort name. Nothing was changed."
	}
	if !fixtureValidLimitLabel(req.Limit) {
		return fixtureStandardRoute{}, 0, "Choose a limit relationship and a label using letters, digits, dots, underscores or hyphens. Nothing was changed."
	}
	if refusal := c.routeAddEffortRefusalLocked(acct.Provider, acct.ProviderName, req.Effort, loopCfg != nil); refusal != "" {
		return fixtureStandardRoute{}, 0, refusal
	}
	list := c.standardRoutes
	if c.standardMissing || c.standardEmpty {
		list = nil
	}
	if loopCfg != nil {
		if reason := fixtureAddReason(loopCfg); reason != "" {
			return fixtureStandardRoute{}, 0, "This loop cannot take a route here (" + reason + "). Nothing was changed."
		}
		list = loopCfg.ownRoutes
	}
	at := req.At
	if at > len(list)+1 {
		return fixtureStandardRoute{}, 0, "The route was refused (bad_position). Review the current list before trying again."
	}
	if at == 0 {
		at = len(list) + 1
	}
	c.nextRouteID++
	return fixtureStandardRoute{
		id:           fmt.Sprintf("route-added-%d", c.nextRouteID),
		provider:     acct.Provider,
		providerName: acct.ProviderName,
		model:        req.Model,
		effort:       req.Effort,
		group:        req.Limit,
		enter:        req.Behavior,
		account:      acct.Account,
		accountLabel: acct.Label,
	}, at, ""
}

func (c *Core) routeAddPreviewLocked(req studio.RouteActionRequest, loopCfg *fixtureLoopRouteConfig, loopName string, rt fixtureStandardRoute, at int) (string, string, string, [][]studio.TextPart) {
	label := func(r fixtureStandardRoute) string {
		model := r.model
		if model == "" {
			model = "the CLI's default model"
		}
		out := r.providerName + " · " + model
		if r.effort != "" {
			out += " (" + r.effort + ")"
		}
		if r.accountLabel != "" && r.accountLabel != r.providerName {
			out += " on " + r.accountLabel
		}
		return out
	}
	before := c.standardRoutes
	if c.standardMissing || c.standardEmpty {
		before = nil
	}
	if loopCfg != nil {
		before = loopCfg.ownRoutes
	}
	pos := at - 1
	if pos < 0 || pos > len(before) {
		pos = len(before)
	}
	after := append(append(append([]fixtureStandardRoute{}, before[:pos]...), rt), before[pos:]...)
	order := func(list []fixtureStandardRoute) string {
		if len(list) == 0 {
			return "no routes"
		}
		parts := make([]string, len(list))
		for i, r := range list {
			parts[i] = fmt.Sprintf("%d. %s", i+1, label(r))
		}
		return strings.Join(parts, ", ")
	}
	effort := rt.effort
	if effort == "" {
		effort = "the provider's default"
	}
	lines := [][]studio.TextPart{
		{{T: fmt.Sprintf("Adds %s at #%d of %d.", label(rt), pos+1, len(after))}},
		{{T: "Order before: " + order(before) + "."}},
		{{T: "Order after: " + order(after) + "."}},
	}
	var used []string
	for _, r := range before {
		if r.account == rt.account && r.group != "" && r.group != rt.group && !slices.Contains(used, r.group) {
			used = append(used, r.group)
		}
	}
	summary := ""
	if len(used) > 0 {
		summary = "Warning: routes already on " + rt.accountLabel + " use the limit label " + strings.Join(used, ", ") + ", not " + rt.group + ". Different labels record separate limits; use the same label if these routes share one."
	}
	lines = append(lines, [][]studio.TextPart{
		{{T: "Model: " + rt.model + ". Effort: " + effort + "."}},
		{{T: "Billing: saved as subscription, as the account catalog records this account."}},
		{{T: "Recorded limit label: " + rt.group + ". Sharing or independence is your configuration statement, not verified quota."}},
	}...)
	title := "Add a route to the default route order?"
	if loopCfg != nil {
		title = "Add a route to " + loopName + "?"
		if loopCfg.mode == "none" {
			lines = append(lines, []studio.TextPart{{T: "This loop has no other routes yet: this starts its own list. Scheduled checks stay off and automatic handoff stays off."}})
		}
	} else {
		following := 0
		for _, cfg := range c.loopRoutes {
			if cfg.mode == "standard" {
				following++
			}
		}
		lines = append(lines, []studio.TextPart{{T: fmt.Sprintf("Loops that follow the default order and gain this route at their next check: %d.", following+c.routeAddExtraLoopsLocked())}})
		if c.routeAddAtLimit == "unread" {
			lines = append(lines, []studio.TextPart{{T: "Loops whose configuration cannot be read, so it is not known whether they gain this route: 1."}})
		}
	}
	lines = append(lines, []studio.TextPart{{T: "No model or probe is run, and nothing signs in. Holds and limits stay in place."}})
	return title, "Add route", summary, lines
}

func (c *Core) applyRouteAddLocked(p pendingRoute, loopCfg *fixtureLoopRouteConfig) string {
	insert := func(list []fixtureStandardRoute) []fixtureStandardRoute {
		pos := p.at - 1
		if pos < 0 || pos > len(list) {
			pos = len(list)
		}
		return append(list[:pos:pos], append([]fixtureStandardRoute{p.route}, list[pos:]...)...)
	}
	if loopCfg != nil {
		loopCfg.ownRoutes = insert(loopCfg.ownRoutes)
		loopCfg.mode = "own"
		return "Added the route to this loop's own list. No model or probe was run."
	}
	if c.standardMissing || c.standardEmpty {
		c.standardRoutes = nil
		c.standardMissing, c.standardEmpty = false, false
	}
	c.standardRoutes = insert(c.standardRoutes)
	return "Added the route to the default route order. No model or probe was run."
}
