package fixturecore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const (
	workNewAction   = "launch_lane"
	workNewMaxBrief = 64 << 10
	workNewRefusal  = "refused: starting work requires a person's own local Studio session on this device"
)

var workNewLaneIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

type pendingWorkNew struct {
	parent        string
	parentName    string
	id            string
	repo          string
	base          string
	branch        string
	route         string
	routeModel    string
	routeEffort   string
	routeSource   string
	brief         string
	briefDigest   string
	strongerRoute bool
}

func workNewReply(r studio.WorkNewReply) (json.RawMessage, error) {
	r.SchemaVersion = studio.SchemaVersion
	return json.Marshal(r)
}

func workNewRefused(text string, retry bool) (json.RawMessage, error) {
	return workNewReply(studio.WorkNewReply{
		Result: &studio.WorkNewResult{Outcome: "refused", Text: text, Retry: retry},
	})
}

func workNewReviewAgain(text string) (json.RawMessage, error) {
	return workNewReply(studio.WorkNewReply{
		Result: &studio.WorkNewResult{Outcome: "review_again", Text: text, Retry: true},
	})
}

func validWorkRef(ref string) bool {
	if ref == "" || len(ref) > 200 || strings.HasPrefix(ref, "-") || strings.Contains(ref, "..") {
		return false
	}
	for _, r := range ref {
		if r <= 0x20 || r == 0x7f || strings.ContainsRune("~^:?*[\\", r) {
			return false
		}
	}
	return true
}

func deriveLaneID(branch string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(branch) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if b.Len() > 0 && !prevDash {
			b.WriteByte('-')
			prevDash = true
		}
		if b.Len() >= 40 {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

func fixtureModelTier(model string) int {
	m := strings.ToLower(strings.TrimSpace(model))
	switch {
	case strings.Contains(m, "opus"):
		return 3
	case strings.Contains(m, "sonnet"):
		return 2
	case strings.Contains(m, "haiku"):
		return 1
	default:
		return 0
	}
}

func fixtureResolveRoute(loop studio.Loop, requested string) (routeID, source, model, effort string, stronger bool, warning string, errText string) {
	req := strings.TrimSpace(requested)
	parentModel := loop.Model
	if parentModel == "" {
		parentModel = "claude-sonnet-5-5"
	}
	switch req {
	case "", "default", "standard":
		routeID, source, model, effort = "standard-claude-sonnet", "standard", "claude-sonnet-5-5", "medium"
	case "primary":
		routeID, source, model, effort = "primary", "loop", parentModel, "medium"
	case "claude-opus-high", "opus-high", "claude-opus-5-5":
		routeID, source, model, effort = req, "standard", "claude-opus-5-5", "high"
	case "claude-sonnet-medium", "claude-sonnet-5-5":
		routeID, source, model, effort = req, "standard", "claude-sonnet-5-5", "medium"
	case "claude-haiku-low", "claude-haiku-5-5":
		routeID, source, model, effort = req, "standard", "claude-haiku-5-5", "low"
	default:
		if strings.Contains(strings.ToLower(req), "opus") {
			routeID, source, model, effort = req, "standard", "claude-opus-5-5", "high"
		} else if strings.Contains(strings.ToLower(req), "sonnet") {
			routeID, source, model, effort = req, "standard", "claude-sonnet-5-5", "medium"
		} else {
			return "", "", "", "", false, "", fmt.Sprintf("Route unavailable: route %q is not in the standard route list or an enabled route on this loop. Nothing was started.", req)
		}
	}
	lt := fixtureModelTier(model)
	pt := fixtureModelTier(parentModel)
	if lt > pt {
		stronger = true
		warning = fmt.Sprintf("Selected lane route (%s (%s)) uses a stronger model than the parent loop (%s). Explicit confirmation is required.", model, effort, parentModel)
	} else if lt == pt && effort == "high" {
		stronger = true
		warning = fmt.Sprintf("Selected lane route (%s (%s)) uses higher effort than the parent loop (%s). Explicit confirmation is required.", model, effort, parentModel)
	}
	return routeID, source, model, effort, stronger, warning, ""
}

func (c *Core) PrepareWorkNew(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.person || c.changes == "off" || c.changes == "remote" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: workNewRefusal}
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	var req studio.WorkNewPrepareRequest
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a lane launch request."}
	}
	kind := strings.TrimSpace(req.Kind)
	if kind == "" {
		kind = "lane"
	}
	if kind == "coordinator" {
		return workNewRefused("Starting a new top-level coordinator from Studio is not available in this build. Run `looptender init` from a terminal or start a lane under an existing coordinator.", false)
	}
	if kind != "lane" {
		return workNewRefused("Unsupported work kind. Choose \"lane\".", false)
	}
	idx := c.loopIndex(req.Parent)
	if idx < 0 {
		return workNewRefused("The chosen parent loop is not registered. Nothing was started.", false)
	}
	loop := c.loops[idx]
	switch {
	case loop.Archived:
		return workNewRefused("The parent loop is archived. Nothing was started.", false)
	case loop.State == "paused":
		return workNewRefused("The parent loop is paused. Resume it first; nothing was started.", false)
	case loop.State == "waiting_for_you":
		return workNewRefused("The parent loop is waiting for a person. Resolve its hold first; nothing was started.", false)
	case loop.State == "waiting_on_limit":
		return workNewRefused("The parent loop is waiting on a rate limit. Nothing was started.", false)
	case loop.State == "off" || loop.State == "stopped":
		return workNewRefused("The parent loop is disabled. Nothing was started.", false)
	}
	repo := strings.TrimSpace(req.Repo)
	if !filepath.IsAbs(repo) {
		return workNewRefused("The chosen repository must be one tracked by the parent loop. Cross-project launches are refused.", false)
	}
	base := strings.TrimSpace(req.Base)
	if base == "" {
		base = "origin/main"
	}
	if !validWorkRef(base) {
		return workNewRefused("The base ref is invalid. Nothing was started.", false)
	}
	branch := strings.TrimSpace(req.Branch)
	if !validWorkRef(branch) {
		return workNewRefused("A valid new branch name is required. Nothing was started.", false)
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = deriveLaneID(branch)
	}
	if !workNewLaneIDPattern.MatchString(id) {
		return workNewRefused("Lane ID must be 1-40 lowercase letters, digits or dashes.", false)
	}
	if len(req.Brief) > workNewMaxBrief || strings.TrimSpace(req.Brief) == "" {
		return workNewRefused(fmt.Sprintf("A non-empty brief of at most %d bytes is required.", workNewMaxBrief), false)
	}
	for _, existing := range c.lanes[loop.Key] {
		if existing.lane.ID == id {
			return workNewRefused(fmt.Sprintf("Lane %q already exists on this loop. Choose another ID.", id), false)
		}
	}
	routeID, routeSource, model, effort, stronger, strongerWarning, errText := fixtureResolveRoute(loop, req.Route)
	if errText != "" {
		return workNewRefused(errText, false)
	}
	running := 0
	for _, existing := range c.lanes[loop.Key] {
		if existing.lane.State == "running" || existing.lane.State == "unknown" {
			running++
		}
	}
	today := len(c.lanes[loop.Key])
	caps := studio.WorkCaps{Running: running, MaxActive: 3, Today: today, MaxPerDay: 12}
	sum := sha256.Sum256([]byte(req.Brief))
	briefDigest := "sha256:" + hex.EncodeToString(sum[:])
	now := c.now().UTC().Truncate(time.Second)
	expires := now.Add(2 * time.Minute)
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = pending{
		key:      loop.Key,
		action:   workNewAction,
		revision: c.revisions[loop.Key],
		expires:  expires,
		workNew: &pendingWorkNew{
			parent:        loop.Key,
			parentName:    loop.Name,
			id:            id,
			repo:          filepath.Clean(repo),
			base:          base,
			branch:        branch,
			route:         routeID,
			routeModel:    model,
			routeEffort:   effort,
			routeSource:   routeSource,
			brief:         req.Brief,
			briefDigest:   briefDigest,
			strongerRoute: stronger,
		},
	}
	lines := [][]studio.TextPart{
		{{T: fmt.Sprintf("Creates a git worktree on new branch %s from %s and starts one bounded headless Claude Code lane (%s) under %s.", branch, base, id, loop.Name)}},
		{{T: fmt.Sprintf("Route: %s (%s (%s), from %s). Caps: %d of %d running · %d of %d today.", routeID, model, effort, routeSource, caps.Running, caps.MaxActive, caps.Today, caps.MaxPerDay)}},
		{{T: "Brief digest: " + briefDigest + ". The lane receives no Looptender authority and cannot spawn lanes or widen permissions."}},
	}
	var warnings []string
	confirmLabel := "Confirm on this device"
	if stronger {
		lines = append(lines, []studio.TextPart{{T: "Warning: " + strongerWarning}})
		warnings = append(warnings, strongerWarning)
		confirmLabel = "Confirm stronger route on this device"
	}
	return workNewReply(studio.WorkNewReply{
		Preview: &studio.WorkNewPreview{
			Action:               workNewAction,
			Key:                  loop.Key,
			Title:                fmt.Sprintf("Start lane %s under %s?", id, loop.Name),
			Lines:                lines,
			Confirm:              confirmLabel,
			Form:                 token,
			ExpiresAt:            expires,
			Kind:                 "lane",
			Parent:               loop.Key,
			ParentName:           loop.Name,
			ID:                   id,
			Route:                routeID,
			RouteModel:           model,
			RouteEffort:          effort,
			RouteSource:          routeSource,
			Branch:               branch,
			Base:                 base,
			BriefDigest:          briefDigest,
			Caps:                 caps,
			StrongerRoute:        stronger,
			StrongerRouteWarning: strongerWarning,
			Warnings:             warnings,
		},
	})
}

func (c *Core) ConfirmWorkNew(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	if !c.person || c.changes == "off" || c.changes == "remote" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: workNewRefusal}
	}
	var req studio.WorkNewConfirmRequest
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil || d.Decode(new(any)) != io.EOF || (req.Action != "" && req.Action != workNewAction) {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "The body is not a lane launch confirmation."}
	}
	p, ok := c.pending[form]
	delete(c.pending, form)
	if !ok || p.action != workNewAction || p.workNew == nil || c.now().After(p.expires) {
		c.mu.Unlock()
		return workNewReviewAgain("This review expired, was already used, or belongs to another page. Review again; nothing was started.")
	}
	wn := p.workNew
	if wn.strongerRoute && !req.ConfirmStrongerRoute {
		c.mu.Unlock()
		return workNewRefused("This lane uses a stronger route than its parent loop and requires explicit confirmation (confirmStrongerRoute: true). Review again; nothing was started.", true)
	}
	if c.revisions[wn.parent] != p.revision {
		c.mu.Unlock()
		return workNewReviewAgain("The parent loop changed since this review. Review again; nothing was started.")
	}
	now := c.now().UTC().Truncate(time.Second)
	lane := studio.WorkLane{
		ID:        wn.id,
		Kind:      "native",
		Name:      wn.id,
		Harness:   "claude-code",
		State:     "running",
		Phrase:    "Running",
		StartedAt: at(now),
	}
	c.lanes[wn.parent] = append([]fixtureLane{{lane: lane, brief: wn.brief}}, c.lanes[wn.parent]...)
	c.revisions[wn.parent]++
	c.mu.Unlock()
	c.broadcast()
	return workNewReply(studio.WorkNewReply{
		Result: &studio.WorkNewResult{
			Outcome: "done",
			Text:    fmt.Sprintf("Started lane %s under %s.", wn.id, wn.parentName),
			Lane:    &lane,
		},
	})
}
