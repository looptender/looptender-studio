package fixturecore

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const session = "fixture-session"

func (c *Core) API() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if !sameOrigin(r) {
			http.Error(w, "Cross-site requests are refused.", http.StatusForbidden)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "activity" {
			c.activity(w, r)
			return
		}
		if r.Method == http.MethodPost && path == "schedules/add/options" {
			http.Error(w, "The choices for a new schedule are read-only.", http.StatusMethodNotAllowed)
			return
		}
		if r.Method == http.MethodPost {
			c.change(w, r, path)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed.", http.StatusForbidden)
			return
		}
		switch path {
		case "":
			respond(w)(c.Info(r.Context(), session))
		case "snapshot":
			respond(w)(c.snapshotRead(r))
		case "events":
			c.events(w, r)
		case "memory/index":
			respond(w)(c.MemoryIndex(r.Context()))
		case "memory/recall":
			respond(w)(c.MemoryRecall(r.Context(), r.URL.Query().Get("q")))
		case "memory/due":
			respond(w)(c.MemoryDue(r.Context()))
		case "memory/decisions":
			respond(w)(c.MemoryDecisions(r.Context()))
		case "memory/shared":
			respond(w)(c.MemoryShared(r.Context()))
		case "memory/imports":
			respond(w)(c.MemoryImports(r.Context(), r.URL.Query().Get("project")))
		case "skills":
			respond(w)(c.sessionSkills(r.URL.Query().Get("identifiers") == "1"))
		case "schedules":
			respond(w)(c.Schedules(r.Context(), r.URL.Query().Get("identifiers") == "1"))
		case "schedules/add/options":
			respond(w)(c.ScheduleAddOptions(r.Context()))
		case "settings":
			respond(w)(c.Settings(r.Context(), r.URL.Query().Get("identifiers") == "1"))
		case "routes":
			respond(w)(c.Routes(r.Context(), r.URL.Query().Get("identifiers") == "1"))
		case "limits/setup":
			respond(w)(c.limitsSetupDoc(r.URL.Query().Get("identifiers") == "1"))
		case "limits/plan":
			respond(w)(c.limitsPlanDoc(r.URL.Query().Get("identifiers") == "1"))
		case "routes/preview":
			q := r.URL.Query()
			respond(w)(c.RoutesPreview(r.Context(), q.Get("scope"), q.Get("loop"), q.Get("limited"), q.Get("host"), q.Get("identifiers") == "1"))
		case "approvals":
			respond(w)(c.Approvals(r.Context(), r.URL.Query().Get("identifiers") == "1"))
		case "away":
			respond(w)(c.Away(r.Context(), r.URL.Query().Get("identifiers") == "1"))
		case "work/new/coordinator/options":
			respond(w)(c.WorkNewCoordinatorOptions(r.Context()))
		case "work/new/options":
			respond(w)(c.WorkNewOptions(r.Context(), r.URL.Query().Get("parent")))
		default:
			if parts := strings.Split(path, "/"); len(parts) >= 4 && parts[0] == "work" && parts[2] == "lanes" {
				switch {
				case len(parts) == 4:
					respond(w)(c.WorkLane(r.Context(), parts[1], parts[3]))
				case len(parts) == 5 && parts[4] == "report":
					respond(w)(c.WorkReport(r.Context(), parts[1], parts[3]))
				case len(parts) == 5 && parts[4] == "diff":
					respond(w)(c.WorkDiff(r.Context(), parts[1], parts[3]))
				case len(parts) == 5 && parts[4] == "events":
					after, _ := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("after")), 10, 64)
					limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
					respond(w)(c.WorkEvents(r.Context(), parts[1], parts[3], after, limit))
				case len(parts) == 6 && parts[4] == "events" && parts[5] == "stream":
					c.workEventsStream(w, r, parts[1], parts[3])
				default:
					http.NotFound(w, r)
				}
				return
			}
			if id, ok := strings.CutPrefix(path, "memory/record/"); ok && id != "" {
				respond(w)(c.MemoryRecord(r.Context(), id))
				return
			}
			http.NotFound(w, r)
		}
	})
}

func (c *Core) activity(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	remote := c.changes == "remote"
	registered := len(c.loops)
	c.mu.Unlock()

	if remote {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet {
		http.Error(w, "activity_get_required", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		http.Error(w, "activity_query_refused", http.StatusBadRequest)
		return
	}
	if registered > 128 {
		http.Error(w, "activity_unavailable", http.StatusServiceUnavailable)
		return
	}

	now := c.now().UTC().Truncate(time.Second)
	doc := map[string]any{
		"schemaVersion": studio.SchemaVersion,
		"readAt":        now,
		"from":          now.Truncate(24*time.Hour).AddDate(0, 0, -6),
		"registered":    registered,
		"counted":       registered,
	}
	if registered > 0 {
		doc["counts"] = map[string]any{
			"silent": 36, "withheld": 4, "sent": 7, "resets": 1,
			"activityPartial": false, "resetsPartial": false,
		}
	}
	respond(w)(json.Marshal(doc))
}

func sameOrigin(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
	default:
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+r.Host {
		return false
	}
	return true
}

func respond(w http.ResponseWriter) func(json.RawMessage, error) {
	return func(raw json.RawMessage, err error) { writeJSON(w, raw, err) }
}

func writeJSON(w http.ResponseWriter, raw json.RawMessage, err error) {
	if err != nil {
		var refusal *Refusal
		if errors.As(err, &refusal) {
			if refusal.JSON {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(refusal.Status)
				_, _ = w.Write([]byte(refusal.Text))
				return
			}
			http.Error(w, refusal.Text, refusal.Status)
			return
		}
		http.Error(w, "Fixture core error.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(raw)
}

func (c *Core) change(w http.ResponseWriter, r *http.Request, path string) {
	parts := strings.Split(path, "/")
	isLoop := len(parts) == 3 && parts[0] == "loops" && (parts[2] == "prepare" || parts[2] == "confirm")
	isAccounts := len(parts) == 2 && parts[0] == "accounts" && (parts[1] == "prepare" || parts[1] == "confirm")
	isAccountRefresh := len(parts) == 2 && parts[0] == "accounts" && parts[1] == "refresh"
	isAccountCheck := len(parts) == 2 && parts[0] == "accounts" && parts[1] == "check"
	isAccountReauth := len(parts) == 3 && parts[0] == "accounts" && parts[1] == "reauth" && (parts[2] == "status" || parts[2] == "cancel")
	isAccountConnect := len(parts) == 3 && parts[0] == "accounts" && parts[1] == "connect" && (parts[2] == "status" || parts[2] == "cancel")
	isWorkNewCoordinator := len(parts) == 4 && parts[0] == "work" && parts[1] == "new" && parts[2] == "coordinator" && (parts[3] == "prepare" || parts[3] == "confirm")
	isWorkNew := len(parts) == 3 && parts[0] == "work" && parts[1] == "new" && (parts[2] == "prepare" || parts[2] == "confirm")
	isWorkLane := len(parts) == 5 && parts[0] == "work" && parts[2] == "lanes" && (parts[4] == "prepare" || parts[4] == "confirm")
	isWorkCheckpoint := len(parts) == 6 && parts[0] == "work" && parts[2] == "lanes" && parts[4] == "checkpoint" && (parts[5] == "prepare" || parts[5] == "confirm")
	isSkills := path == "skills/read" || path == "skills/prepare" || path == "skills/confirm"
	isSchedules := len(parts) == 2 && parts[0] == "schedules" && (parts[1] == "prepare" || parts[1] == "confirm")
	isScheduleAdd := path == "schedules/add/prepare" || path == "schedules/add/confirm"
	isSettings := len(parts) == 2 && parts[0] == "settings" && (parts[1] == "prepare" || parts[1] == "confirm")
	isRoutes := len(parts) == 2 && parts[0] == "routes" && (parts[1] == "prepare" || parts[1] == "confirm")
	isApprovals := len(parts) == 2 && parts[0] == "approvals" && (parts[1] == "prepare" || parts[1] == "confirm")
	isImports := len(parts) == 2 && parts[0] == "memory-imports" && (parts[1] == "prepare" || parts[1] == "confirm")
	isAway := len(parts) == 2 && parts[0] == "away" && (parts[1] == "prepare" || parts[1] == "confirm")
	isLimits := path == "limits/prepare" || path == "limits/confirm" || path == "limits/check/prepare" || path == "limits/check/confirm"
	if !isLimits && !isScheduleAdd && !isSkills && !isWorkNewCoordinator && !isAway && !isLoop && !isAccounts && !isAccountRefresh && !isAccountCheck && !isAccountReauth && !isAccountConnect && !isWorkNew && !isWorkLane && !isWorkCheckpoint && !isSchedules && !isSettings && !isRoutes && !isApprovals && !isImports {
		http.Error(w, "Only prepare and confirm accept POST.", http.StatusForbidden)
		return
	}
	form := r.Header.Get("X-Keepgoing-Form")
	if form == "" && (isWorkLane || isWorkCheckpoint) {
		form = r.Header.Get("X-Looptender-Form")
	}
	if form == "" {
		http.Error(w, "Missing form value.", http.StatusForbidden)
		return
	}
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		http.Error(w, "The body must be JSON.", http.StatusBadRequest)
		return
	}
	limit := int64(4096)
	if isSkills {
		limit = 512 << 10
	} else if path == "schedules/add/prepare" {
		limit = 6*scheduleAddPromptBytes + 16<<10
	} else if isWorkNew && parts[2] == "prepare" {
		limit = 72 << 10
	} else if isWorkNewCoordinator && parts[3] == "prepare" {
		limit = 16 << 10
	} else if isWorkLane {
		limit = 36 << 10
	} else if isWorkCheckpoint {
		limit = 8 << 10
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, limit))
	if err != nil {
		http.Error(w, "Could not read the body.", http.StatusBadRequest)
		return
	}
	switch path {
	case "limits/prepare":
		respond(w)(c.prepareLimits(body, form))
		return
	case "limits/confirm":
		respond(w)(c.confirmLimits(body, form))
		return
	case "limits/check/prepare":
		respond(w)(c.prepareLimitsCheck(body, form))
		return
	case "limits/check/confirm":
		respond(w)(c.confirmLimitsCheck(body, form))
		return
	}
	if isSkills {
		respond(w)(c.skillChange(path, form, body))
		return
	}
	if isWorkCheckpoint {
		if parts[5] == "prepare" {
			respond(w)(c.PrepareWorkCheckpoint(r.Context(), session, parts[1], parts[3], body, form))
			return
		}
		respond(w)(c.ConfirmWorkCheckpoint(r.Context(), session, parts[1], parts[3], body, form))
		return
	}
	if isWorkLane {
		if parts[4] == "prepare" {
			respond(w)(c.PrepareWorkAction(r.Context(), session, parts[1], parts[3], body, form))
			return
		}
		respond(w)(c.ConfirmWorkAction(r.Context(), session, parts[1], parts[3], body, form))
		return
	}
	if isWorkNewCoordinator {
		if parts[3] == "prepare" {
			respond(w)(c.PrepareWorkNewCoordinator(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmWorkNewCoordinator(r.Context(), session, body, form))
		return
	}
	if isWorkNew {
		if parts[2] == "prepare" {
			respond(w)(c.PrepareWorkNew(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmWorkNew(r.Context(), session, body, form))
		return
	}
	if isAccountRefresh {
		respond(w)(c.RefreshAccount(r.Context(), session, body, form))
		return
	}
	if isAccountCheck {
		respond(w)(c.CheckAccount(r.Context(), session, body, form))
		return
	}
	if isAccountReauth {
		respond(w)(c.AccountReauthAttempt(r.Context(), session, body, form, parts[2] == "cancel"))
		return
	}
	if isAccountConnect {
		respond(w)(c.AccountConnectAttempt(r.Context(), session, body, form, parts[2] == "cancel"))
		return
	}
	if isAccounts {
		if parts[1] == "prepare" {
			respond(w)(c.PrepareAccount(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmAccount(r.Context(), session, body, form))
		return
	}
	if isImports {
		if parts[1] == "prepare" {
			respond(w)(c.PrepareMemoryImport(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmMemoryImport(r.Context(), session, body, form))
		return
	}
	if isAway {
		if parts[1] == "prepare" {
			respond(w)(c.PrepareAway(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmAway(r.Context(), session, body, form))
		return
	}
	if isScheduleAdd {
		if parts[2] == "prepare" {
			respond(w)(c.PrepareScheduleAdd(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmScheduleAdd(r.Context(), session, body, form))
		return
	}
	if isSchedules {
		if parts[1] == "prepare" {
			respond(w)(c.PrepareSchedule(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmSchedule(r.Context(), session, body, form))
		return
	}
	if isSettings {
		if parts[1] == "prepare" {
			respond(w)(c.PrepareSettings(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmSettings(r.Context(), session, body, form))
		return
	}
	if isRoutes {
		if parts[1] == "prepare" {
			respond(w)(c.PrepareRoutes(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmRoutes(r.Context(), session, body, form))
		return
	}
	if isApprovals {
		if parts[1] == "prepare" {
			respond(w)(c.PrepareApproval(r.Context(), session, body, form))
			return
		}
		respond(w)(c.ConfirmApproval(r.Context(), session, body, form))
		return
	}
	if parts[2] == "prepare" {
		respond(w)(c.Prepare(r.Context(), session, parts[1], body, form))
		return
	}
	respond(w)(c.Confirm(r.Context(), session, parts[1], body, form))
}

func (c *Core) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	updates, _ := c.Subscribe(r.Context())
	identifiers := r.URL.Query().Get("identifiers") == "1"
	first, _ := c.snapshotRead(r)
	_, _ = fmt.Fprintf(w, "retry: 5000\n\nevent: snapshot\ndata: %s\n\n", first)
	flusher.Flush()
	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case raw, open := <-updates:
			if !open {
				return
			}
			if !identifiers {
				raw, _ = withoutIdentifiers(raw)
			}
			_, _ = fmt.Fprintf(w, "event: snapshot\ndata: %s\n\n", raw)
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = fmt.Fprint(w, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}

func (c *Core) Controls() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST only.", http.StatusMethodNotAllowed)
			return
		}
		switch strings.TrimPrefix(r.URL.Path, "/") {
		case "reset":
			if raw := r.URL.Query().Get("at"); raw != "" {
				at, err := time.Parse(time.RFC3339, raw)
				if err != nil {
					http.Error(w, "at must be an RFC 3339 time", http.StatusBadRequest)
					return
				}
				c.ResetAt(at)
				break
			}
			c.Reset()
		case "advance":
			c.Advance()
		case "empty":
			c.Empty()
		case "routes-empty":
			c.EmptyStandardRoutes()
		case "default-routes-differ":
			c.DefaultRoutesDiffer()
		case "same-titles":
			c.SameTitles()
		case "long-names":
			c.LongNames()
		case "routes-written-empty":
			c.EmptyWrittenStandardRoutes()
		case "coordinator-hold":
			c.SetCoordinatorHold(r.URL.Query().Get("reason"))
		case "coordinator-runs-on":
			if !c.SetCoordinatorRunsOn(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "coordinator-outcome":
			c.SetCoordinatorOutcome(r.URL.Query().Get("value"))
		case "coordinator-changed":
			c.SetCoordinatorChanged(r.URL.Query().Get("value") != "false")
		case "coordinator-telegram":
			c.SetCoordinatorTelegram(r.URL.Query().Get("value") != "false")
		case "schedules-empty":
			c.EmptySchedules()
		case "schedule-executor":
			if !c.SetScheduleExecutor(r.URL.Query().Get("state")) {
				http.Error(w, "unknown state", http.StatusBadRequest)
				return
			}
		case "schedule-add":
			if !c.SetScheduleAdd(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "new-thread-cap":
			c.UseNewThreadCap()
		case "route-add-at-limit":
			if !c.SetRouteAddAtLimit(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "headless-routes":
			c.SetHeadlessRoutes()
		case "starts-lane":
			if !c.SetStartsLane(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "headless-coordinator":
			if !c.SetHeadlessCoordinator(r.URL.Query().Get("key")) {
				http.Error(w, "unknown loop", http.StatusBadRequest)
				return
			}
		case "lane-provider":
			if !c.SetLaneProvider(r.URL.Query().Get("key"), r.URL.Query().Get("value")) {
				http.Error(w, "unknown loop or value", http.StatusBadRequest)
				return
			}
		case "route-add-efforts":
			if !c.SetRouteAddEfforts(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "memory-unread":
			if !c.SetMemoryUnread(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "memory-imports-unread":
			if !c.SetMemoryImportsUnread(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "limits-plan":
			if !c.SetLimitsPlan(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "limits-setup":
			if !c.SetLimitsSetup(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "read-failed":
			if !c.SetReadFailed(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "device":
			if !c.SetDevice(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "route-billing":
			if !c.SetRouteBilling(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "lane-files":
			if !c.SetLaneFiles(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "memory-missing":
			if !c.SetMemoryMissing(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "memory-failed":
			if !c.SetMemoryFailed(r.URL.Query().Get("value")) {
				http.Error(w, "unknown value", http.StatusBadRequest)
				return
			}
		case "switching":
			c.SetSwitching(r.URL.Query().Get("value") != "false")
		case "person":
			c.SetPerson(r.URL.Query().Get("value") != "false")
		case "away":
			if err := c.SetAway(r.URL.Query().Get("state")); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
		case "changes":
			c.SetChanges(r.URL.Query().Get("value"))
		case "login-share":
			c.ShareLogin(strings.Split(r.URL.Query().Get("value"), ","))
		case "login-fail":
			c.FailLogin(r.URL.Query().Get("value"), r.URL.Query().Get("kind"))
		case "login-age":
			hours, err := strconv.Atoi(r.URL.Query().Get("hours"))
			if err != nil {
				http.Error(w, "hours must be a whole number", http.StatusBadRequest)
				return
			}
			c.AgeLogin(r.URL.Query().Get("value"), time.Duration(hours)*time.Hour)
		case "build":
			c.SetBuild(r.URL.Query().Get("value"), r.URL.Query().Get("installed"))
		case "default-login-mark":
			c.SetDefaultLoginMarked(r.URL.Query().Get("value"))
		case "account-holds":
			c.SetAccountHolds(r.URL.Query().Get("value"))
		case "default-login-readings-disagree":
			c.SetDefaultLoginReadingsDisagree(r.URL.Query().Get("value") == "true")
		case "default-login":
			c.SetDefaultLoginMissing(r.URL.Query().Get("value") == "missing")
			c.SetDefaultLoginOutsideSet(r.URL.Query().Get("value") == "outside-set")
		case "move-check":
			if err := c.SettleMove(r.URL.Query().Get("key"), r.URL.Query().Get("outcome")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "turn-end":
			if err := c.EndTurn(r.URL.Query().Get("key")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "await-user":
			if err := c.AwaitUser(r.URL.Query().Get("key"), r.URL.Query().Get("note")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "move-block":
			if err := c.BlockMove(r.URL.Query().Get("key"), r.URL.Query().Get("reason")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "person-moves":
			used, _ := strconv.Atoi(r.URL.Query().Get("used"))
			if err := c.SetPersonMoves(r.URL.Query().Get("key"), used, r.URL.Query().Get("unreadable") == "true"); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "move-to-unreadable":
			c.SetMoveToUnreadable(r.URL.Query().Get("provider"), r.URL.Query().Get("value") != "false")
		case "move-drop":
			if err := c.DropMove(r.URL.Query().Get("key"), r.URL.Query().Get("drop")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "touch":
			if err := c.Touch(r.URL.Query().Get("key")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "carry-on":
			if !c.SetCarryOn(r.URL.Query().Get("value")) {
				http.Error(w, "Unknown step.", http.StatusBadRequest)
				return
			}
		case "telegram":
			c.SetTelegramUnreachable(r.URL.Query().Get("value") == "unreachable")
		case "lanes-unread":
			if err := c.UnreadLanes(r.URL.Query().Get("key")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "parent-model":
			if err := c.SetParentModel(r.URL.Query().Get("key"), r.URL.Query().Get("value")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "work-event":
			loop := r.URL.Query().Get("loop")
			lane := r.URL.Query().Get("lane")
			var ev studio.WorkEvent
			body, _ := io.ReadAll(io.LimitReader(r.Body, 36<<10))
			if len(bytes.TrimSpace(body)) > 0 {
				if err := json.Unmarshal(body, &ev); err != nil {
					http.Error(w, "Invalid event JSON.", http.StatusBadRequest)
					return
				}
			}
			if _, err := c.AppendWorkEvent(loop, lane, ev); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "work-diff":
			loop := r.URL.Query().Get("loop")
			lane := r.URL.Query().Get("lane")
			var doc studio.LaneDiffDoc
			body, _ := io.ReadAll(io.LimitReader(r.Body, 512<<10))
			if err := json.Unmarshal(body, &doc); err != nil {
				http.Error(w, "Invalid diff JSON.", http.StatusBadRequest)
				return
			}
			if err := c.SetWorkDiff(loop, lane, doc); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "reauth-fail":
			if err := c.FailReauth(r.URL.Query().Get("attempt"), r.URL.Query().Get("reason")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "reauth-complete":
			if err := c.CompleteReauth(r.URL.Query().Get("attempt")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "connect-fail":
			if err := c.FailConnect(r.URL.Query().Get("attempt"), r.URL.Query().Get("reason")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "connect-complete":
			if err := c.CompleteConnect(r.URL.Query().Get("attempt")); err != nil {
				http.Error(w, err.Error(), http.StatusNotFound)
				return
			}
		case "connect-providers":
			raw := strings.TrimSpace(r.URL.Query().Get("value"))
			if raw == "" {
				c.SetConnectProviders(nil)
			} else {
				c.SetConnectProviders(strings.Split(raw, ","))
			}
		case "accounts-empty":
			c.SetEmptyAccounts()
		case "host":
			c.SetHostLevel(r.URL.Query().Get("level"))
		case "notices":
			q := r.URL.Query()
			if !c.SetNotices(q.Get("value"), q.Get("complete") != "false") {
				http.Error(w, "Unknown notice.", http.StatusBadRequest)
				return
			}
		case "menu":
			c.SetMenuNotifying(r.URL.Query().Get("notifying") != "false")
		case "menu-login":
			if !c.SetMenuLogin(r.URL.Query().Get("value")) {
				http.Error(w, "Unknown Start at login state.", http.StatusBadRequest)
				return
			}
		case "approvals":
			c.SetApprovalsState(r.URL.Query().Get("state"))
		case "unknown-error":
			c.SetUnknownError(r.URL.Query().Get("value"))
		case "loop-history":
			c.SetLoopHistory(r.URL.Query().Get("value"))
		case "presence":
			c.SetPresence(r.URL.Query().Get("value") != "false", r.URL.Query().Get("reason"))
		default:
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
