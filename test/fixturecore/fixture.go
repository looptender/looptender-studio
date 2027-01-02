package fixturecore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const Build = "v0.5.0-fixture"

type Refusal struct {
	Status int
	Text   string
	JSON   bool
}

func (r *Refusal) Error() string { return r.Text }

type pending struct {
	key           string
	action        string
	revision      int
	expires       time.Time
	enabled       bool
	ids           []string
	accountID     string
	attemptID     string
	reserveBefore int
	reserveAfter  int
	defaultBefore bool
	label         string
	asLimit       string
	provider      string
	account       string
	workNew       *pendingWorkNew
	route         string
	replaces      string
	moveTo        *studio.ActionRequest
	hold          studio.AccountHold
}

type connectAttempt struct {
	connect *studio.AccountConnect
	label   string
}

type Core struct {
	skillFiles               map[string]skillFile
	skillForm                string
	skillPending             skillFile
	mu                       sync.Mutex
	build                    string
	moveRoutes               map[string]string
	moveBlocked              map[string]string
	opened                   []string
	sessions                 map[string]*fixtureOpen
	moveToUnreadable         map[string]struct{}
	now                      func() time.Time
	person                   bool
	changes                  string
	defaultRouteOrder        bool
	standardMissing          bool
	standardEmpty            bool
	newThreadCapUsed         bool
	routeAddAtLimit          string
	routeAddEfforts          string
	startsLaneOlder          bool
	laneProviders            map[string]string
	switching                bool
	routerService            bool
	defaultLoginMissing      bool
	holds                    []studio.AccountHold
	holdsUnread              bool
	defaultLoginOutside      bool
	removeRegistryIncomplete bool
	removeGuardReason        string
	accountsRevision         int
	form                     string
	nextForm                 int
	loops                    []studio.Loop
	laneDiskOlder            bool
	needs                    []studio.Need
	accounts                 []studio.Account
	lanes                    map[string][]fixtureLane
	workEvents               map[string][]studio.WorkEvent
	workDiffs                map[string]studio.LaneDiffDoc
	workActionForms          map[string]pendingWorkAction
	workCheckpointForms      map[string]pendingWorkCheckpoint
	workCheckpoints          map[string][]recordedWorkCheckpoint
	workSubscribers          map[string]map[chan struct{}]struct{}
	reauthAttempts           map[string]*studio.AccountConnect
	connectAttempts          map[string]*connectAttempt
	connectProviders         []string
	nextAccountID            int
	host                     studio.HostNotice
	telegramProblem          string
	carryOn                  string
	carryOnResets            time.Time
	schedules                []studio.ScheduleItem
	scheduleForms            map[string]pendingSchedule
	scheduleAdd              scheduleAddState
	imports                  []studio.MemoryImportItem
	importForms              map[string]pendingImport
	importRequested          bool
	memoryUnread             string
	importsUnread            []string
	unknownErrorUnsaved      bool
	memoryFailed             string
	memoryMissing            string
	readFailed               string
	limitsPlan               string
	limitsSetup              string
	limitsBack               map[string]string
	limitsSeq                int
	limitsPendings           map[string]limitsPending
	limitsSaved              map[string]*limitsSavedList
	limitsDefault            []limitsStep
	device                   string
	routeBilling             string
	notices                  []studio.Notice
	noticesIncomplete        bool
	menuQuiet                bool
	menuLogin                *studio.MenuLoginSettings
	laneFiles                string
	notifyBrowser            bool
	notifyKinds              map[string]bool
	settingsRevision         int
	settingsForms            map[string]pendingSettings
	timingOff                bool
	timingHistory            []studio.RouteTimingChange
	standardRoutes           []fixtureStandardRoute
	routesRevision           int
	loopRoutes               map[string]*fixtureLoopRouteConfig
	routeForms               map[string]pendingRoute
	nextRouteID              int
	presence                 bool
	presenceReason           string
	approvals                []studio.ApprovalItem
	away                     *studio.AwayState
	awaySummary              *AwaySummary
	awayDigests              []AwayDigest
	awayForms                map[string]pendingAway
	clockShift               atomic.Int64
	logins                   map[string]fixtureLogin
	loginAnswers             map[string]string
	loginFails               map[string]string
	loginAttempts            map[string]fixtureAttempt
	awayEndClear             bool
	awayNoSummary            bool
	awayQuietOnly            bool
	approvalForms            map[string]pendingApproval
	revisions                map[string]int
	pending                  map[string]pending
	coordinatorForms         map[string]pendingCoordinatorForm
	coordinatorHold          string
	coordinatorRunsOn        string
	coordinatorToday         int
	coordinatorOutcome       string
	coordinatorTelegram      bool
	coordinatorChanged       bool
	coordinatorHomes         map[string]bool
	subscribers              map[chan json.RawMessage]struct{}
}

func New(now func() time.Time) *Core {
	if now == nil {
		now = time.Now
	}
	c := &Core{subscribers: map[chan json.RawMessage]struct{}{}, workSubscribers: map[string]map[chan struct{}]struct{}{}}
	c.now = func() time.Time { return now().Add(time.Duration(c.clockShift.Load())) }
	c.Reset()
	return c
}

func at(t time.Time) *time.Time { return &t }

func pct(p float64) *float64 { return &p }

func yes(b bool) *bool { return &b }

func projected(perHour float64, exhausts time.Time, beforeReset bool) *studio.Burn {
	return &studio.Burn{State: "projected", PercentPerHour: pct(perHour), ExhaustsAt: at(exhausts), BeforeReset: yes(beforeReset)}
}

func i64(v int64) *int64 { return &v }

const fixtureHoldNote = "Which pricing table should the launch page use: <b>the March draft</b> or the one at https://example.com/pricing?\nThe March draft drops the team tier; the newer one keeps it but needs copy for the annual discount.\nResume once you pick one, or stop if the launch moved."

func (c *Core) Now() time.Time { return c.now() }

func (c *Core) ResetAt(at time.Time) {
	c.clockShift.Add(int64(at.Sub(c.now())))
	c.seed()
}

func (c *Core) Reset() {
	c.clockShift.Store(0)
	c.seed()
	c.mu.Lock()
	c.seedLogins()
	c.mu.Unlock()
}

func (c *Core) seed() {
	c.mu.Lock()
	now := c.now().UTC().Truncate(time.Second)
	c.person = true
	c.build = Build
	c.changes = "all"
	c.away, c.awaySummary, c.awayDigests, c.awayEndClear, c.awayNoSummary, c.awayQuietOnly = nil, nil, nil, false, false, false
	c.awayForms = map[string]pendingAway{}
	c.defaultRouteOrder = false
	c.standardMissing = false
	c.standardEmpty = false
	c.newThreadCapUsed = false
	c.routeAddAtLimit = ""
	c.routeAddEfforts = ""
	c.startsLaneOlder = false
	c.laneProviders = map[string]string{}
	c.memoryUnread = ""
	c.importsUnread = nil
	c.unknownErrorUnsaved = false
	c.memoryFailed = ""
	c.memoryMissing = ""
	c.readFailed = ""
	c.limitsPlan, c.limitsSetup, c.limitsDefault = "", "", nil
	c.limitsBack = map[string]string{}
	c.limitsPendings, c.limitsSaved = map[string]limitsPending{}, map[string]*limitsSavedList{}
	c.device = ""
	c.routeBilling = ""
	c.notices = nil
	c.noticesIncomplete = false
	c.menuQuiet = false
	c.menuLogin = nil
	c.laneFiles = ""
	c.switching = false
	c.routerService = false
	c.defaultLoginMissing = false
	c.holds, c.holdsUnread = nil, false
	c.defaultLoginOutside = false
	c.removeRegistryIncomplete = false
	c.removeGuardReason = ""
	c.accountsRevision = 0
	c.form = "form-session-1"
	c.coordinatorForms = map[string]pendingCoordinatorForm{}
	c.coordinatorRunsOn = ""
	c.coordinatorHomes = map[string]bool{}
	c.coordinatorHold, c.coordinatorToday, c.coordinatorOutcome, c.coordinatorTelegram, c.coordinatorChanged = "", 2, "", false, false
	c.revisions = map[string]int{}
	c.moveRoutes = map[string]string{}
	c.moveBlocked = map[string]string{}
	c.opened = nil
	c.sessions = map[string]*fixtureOpen{
		"k-held":   fixtureSession("k-held", "claude-own-folder", "not_running", "awaiting user", false),
		"k-batch":  fixtureSession("k-batch", "codex", "running", "", false),
		"k-paused": fixtureSession("k-paused", "antigravity", "not_running", "", true),
	}
	c.moveToUnreadable = map[string]struct{}{}
	c.pending = map[string]pending{}
	c.accounts = []studio.Account{
		{
			ID: "acct-1", Label: "claude-a", Provider: "claude-code", ProviderName: "Claude Code", State: "reported", Freshness: "fresh", Use: "in_use",
			ObservedAt:     at(now.Add(-time.Minute)),
			Loops:          []string{"example-api", "example-docs"},
			Warning:        "2 loops share this account and its weekly window runs out before it resets.",
			ReservePercent: 15,
			CanReauth:      true,
			Updates:        &studio.AccountUpdates{State: "running"},
			Windows: []studio.Window{
				{Name: "5h", Kind: "five_hour", UsedPercent: pct(64), ResetsAt: at(now.Add(2 * time.Hour)), Burn: projected(9, now.Add(4*time.Hour), false)},
				{Name: "Week", Kind: "weekly", UsedPercent: pct(38), ResetsAt: at(now.Add(72 * time.Hour)), Burn: projected(1.2, now.Add(52*time.Hour), true)},
			},
		},
		{
			ID: "acct-2", Label: "claude-b", Provider: "claude-code", ProviderName: "Claude Code", State: "reported", Freshness: "fresh", Use: "next",
			ObservedAt: at(now.Add(-time.Minute)),
			Loops:      []string{"example-site", "example-held"},
			CanReauth:  true,
			Updates:    &studio.AccountUpdates{State: "running"},
			Windows: []studio.Window{
				{Name: "5h", Kind: "five_hour", UsedPercent: pct(3), ResetsAt: at(now.Add(4 * time.Hour)), Burn: &studio.Burn{State: "stable"}},
				{Name: "Week", Kind: "weekly", UsedPercent: pct(10), ResetsAt: at(now.Add(120 * time.Hour)), Burn: &studio.Burn{State: "stable"}},
			},
		},
		{
			ID: "acct-3", Label: "codex-a", Provider: "codex", ProviderName: "Codex", State: "reported", Freshness: "fresh",
			ObservedAt:        at(now.Add(-2 * time.Minute)),
			FailedRefreshAt:   at(now.Add(-45 * time.Minute)),
			FailedRefreshText: "Login expired.",
			Loops:             []string{"example-batch"},
			CanReauth:         true,
			Updates:           &studio.AccountUpdates{State: "retrying", Reason: "read_failed", Label: "last read failed"},
			Windows: []studio.Window{
				{Name: "5h", Kind: "five_hour", UsedPercent: pct(12), ResetsAt: at(now.Add(3 * time.Hour)), Burn: projected(2.5, now.Add(35*time.Hour), false)},
				{Name: "Week", Kind: "weekly", UsedPercent: pct(51), ResetsAt: at(now.Add(96 * time.Hour)), Burn: &studio.Burn{State: "not_enough_readings"}},
			},
		},
		{
			ID: "acct-5", Label: "antigravity-a", Provider: "antigravity", ProviderName: "Antigravity", State: "unavailable",
			Text:              "Antigravity runs only as a standalone first route; no usage reader yet.",
			FailedRefreshAt:   at(now.Add(-20 * time.Minute)),
			FailedRefreshText: "Inherited session cannot re-auth.",
			CanReauth:         false,
			Windows:           []studio.Window{}, Loops: []string{},
		},
		{
			ID: "acct-6", Label: "claude-c", Provider: "claude-code", ProviderName: "Claude Code", State: "reported",
			ObservedAt: at(now.Add(-70 * time.Minute)),
			Loops:      []string{},
			Stale:      true,
			Updates: &studio.AccountUpdates{State: "not_running", Reason: "program_missing", Label: "program missing", Action: "use_current_program",
				Text: "Usage updates not running: the selected program no longer exists. Select the current one with looptender accounts update; updates then start on their own"},
			Windows: []studio.Window{
				{Name: "Week", Kind: "weekly", UsedPercent: pct(100), ResetsAt: at(now.Add(42 * time.Hour)), Burn: &studio.Burn{State: "exhausted"}},
			},
		},
		{
			ID: "acct-7", Label: "claude-d", Provider: "claude-code", ProviderName: "Claude Code", State: "reported",
			ObservedAt:        at(now.Add(-8 * 24 * time.Hour)),
			FailedRefreshAt:   at(now.Add(-time.Hour)),
			FailedRefreshText: "The selected CLI context does not expose subscription quota.",
			Loops:             []string{},
			Stale:             true,
			Updates: &studio.AccountUpdates{State: "not_running", Reason: "needs_review", Label: "review needed", Action: "review_selection",
				Text: "Usage updates not running: this selection needs review"},
			Windows: []studio.Window{
				{Name: "5h", Kind: "five_hour", UsedPercent: pct(100), ResetsAt: at(now.Add(-8 * 24 * time.Hour)), Ended: true},
				{Name: "Week", Kind: "weekly", UsedPercent: pct(27), ResetsAt: at(now.Add(-5 * 24 * time.Hour)), Ended: true},
			},
		},
		{
			ID: "acct-4", Label: "Grok Build", Provider: "cursor", ProviderName: "Grok Build", State: "unavailable",
			Text:      "No usage reader for this provider yet.",
			CanReauth: false,
			Updates:   &studio.AccountUpdates{State: "none", Reason: "no_usage_reader", Label: "no usage reading"},
			Windows:   []studio.Window{}, Loops: []string{},
		},
	}
	noLanes := studio.LanesPart{Availability: "none", Items: []studio.Lane{}, Usage: "not_reported"}
	c.loops = []studio.Loop{
		{
			Key: "k-api", Name: "Example API · Coordinator", InternalName: "example-api", Project: "example-api", NameSource: "display_name", State: "supervising", Phrase: "Supervising", Reason: "Checked and working.",
			Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-opus-5-5", CheckedAt: at(now.Add(-time.Minute)), Supervisor: "answering",
			Can: []string{"pause", "stop"}, RouteMode: "standard", RouteCan: []string{"own"}, Sends: &studio.Sends{Used: 59, Max: 200}, Account: "claude-a",
			MoveTo:      []studio.MoveTarget{{ID: "claude-in-place", Mode: "in_place"}, {ID: "codex-headless", Mode: "own_session"}},
			PersonMoves: &studio.PersonMoves{Used: 3, Max: 3},
			Limits: []studio.LoopLimit{
				{Label: "Send allowance", Phrase: "59 of 200 used", Used: i64(59), Max: i64(200), Effect: "Stops sending when reached."},
				{Label: "Context handoff threshold", Phrase: "110k of 160k tokens", Used: i64(110000), Max: i64(160000)},
			},
			BuildFreshness: &studio.BuildFreshness{
				State:     "fresh",
				Text:      "Current build",
				Running:   Build,
				Installed: Build,
			},
			Assignments: &studio.LoopAssignments{
				Availability: "available",
				Coverage:     "complete",
				Revision:     4,
				ObservedAt:   at(now.Add(-2 * time.Minute)),
				Text:         "2 direct lanes acknowledged.",
			},
			Repository: &studio.LoopRepository{
				Path: "~/work/example-app",
				URL:  "https://github.com/example-org/example-app",
			},
			UsageBurn: "At this rate the weekly window is used up in about 2 d, before it resets.",
			Lanes: studio.LanesPart{Availability: "available", Usage: "not_reported", Items: []studio.Lane{
				{Number: 1, State: "working", Phrase: "Working", Title: "changelog draft"},
				{Number: 2, State: "waiting", Phrase: "Waiting", Title: "release notes check", Reason: "Its conversation is waiting for an answer."},
				{Number: 3, State: "failed", Phrase: "Failed", Title: "review", Reason: "Its conversation reported an error at the loop's last check."},
			}},
		},
		{
			Key: "k-docs", Name: "example-docs", InternalName: "example-docs", NameSource: "slug", State: "supervising", Phrase: "Supervising", Reason: "Checked and working.",
			Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-sonnet-5-5", CheckedAt: at(now.Add(-4 * time.Minute)), Supervisor: "answering",
			Can: []string{"pause", "stop"}, RouteMode: "own", RouteCan: []string{"follow_standard"}, Sends: &studio.Sends{Used: 186, Max: 200}, Account: "claude-a",
			MoveTo:         []studio.MoveTarget{{ID: "codex-headless", Mode: "own_session"}},
			MoveToProvider: true,
			PersonMoves:    &studio.PersonMoves{Used: 1, Max: 3},
			MoveOutcome:    &studio.MoveOutcome{Route: "codex-headless", Outcome: "refused", Reason: "network_down", Text: "The network was down, so the move was dropped.", At: now.Add(-12 * time.Minute)},
			Lanes:          noLanes,
		},
		{
			Key: "k-site", Name: "example-site COORDINATOR", InternalName: "example-site-coordinator-2", Project: "example-site", NameSource: "display_name", State: "waiting_for_you", Phrase: "Waiting for you", Reason: "Its own thread asked for a person.",
			NeedsYou: true, Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-opus-5-5", CheckedAt: at(now.Add(-2 * time.Minute)), Supervisor: "not_asked",
			Can: []string{"resume", "stop"}, RouteMode: "standard", RouteCan: []string{"own"}, Sends: &studio.Sends{Used: 141, Max: 200}, Account: "claude-b",
			Lanes: noLanes,
		},
		{
			Key: "k-held", Name: "Example held", InternalName: "example-held", NameSource: "display_name", State: "waiting_for_you", Phrase: "Waiting for you", Reason: "Held by a person.",
			NeedsYou: true, Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-sonnet-5-5", CheckedAt: at(now.Add(-3 * time.Minute)), Supervisor: "not_asked",
			Can: []string{"resume", "stop"}, RouteMode: "own", RouteCan: []string{"follow_standard"}, Account: "claude-b",
			Lanes: noLanes,
		},
		{
			Key: "k-batch", Name: "Nightly report", InternalName: "example-batch", NameSource: "display_name", State: "waiting_on_limit", Phrase: "Waiting on a limit", Reason: "The provider reported a rate limit; the next try is scheduled.",
			Provider: "codex", ProviderName: "Codex", CheckedAt: at(now.Add(-6 * time.Minute)), Supervisor: "answering",
			Can: []string{"pause", "stop"}, RouteMode: "standard", RouteCan: []string{"own"}, Sends: &studio.Sends{Used: 12, Max: 100}, Account: "codex-a",
			Lanes: studio.LanesPart{Availability: "partial", Usage: "not_reported", Omitted: 2, Items: []studio.Lane{
				{Number: 1, State: "working", Phrase: "Working", Title: "nightly report"},
			}},
		},
		{
			Key: "k-paused", Name: "Nightly report", InternalName: "example-paused", NameSource: "display_name", State: "paused", Phrase: "Paused", Reason: "Paused by a person.",
			Provider: "antigravity", ProviderName: "Antigravity", CheckedAt: at(now.Add(-26 * time.Hour)), Supervisor: "answering",
			Can: []string{"resume", "stop"}, RouteMode: "none",
			Lanes: studio.LanesPart{Availability: "stale", Usage: "not_reported", Items: []studio.Lane{
				{Number: 1, State: "failed", Phrase: "Had failed", Title: "migrate the settings page", Reason: "Reported an error at the last check before this loop was held. It may have finished since."},
				{Number: 2, State: "failed", Phrase: "Had failed", Title: "flaky test triage", Reason: "Reported an error at the last check before this loop was held. It may have finished since."},
				{Number: 3, State: "working", Phrase: "Was working", Reason: "Recorded at the last check before this loop was held. It may have finished since."},
			}},
		},
		{
			Key: "k-old", Name: "example-old", InternalName: "example-old", NameSource: "slug", State: "off", Phrase: "Off", Reason: "Turned off by a person.",
			Provider: "claude-code", ProviderName: "Claude Code", CheckedAt: at(now.Add(-9 * 24 * time.Hour)), Supervisor: "none_recorded",
			Can: []string{}, Inactive: true, Lanes: noLanes,
		},
		{
			Key: "k-2025", Name: "example-archive", State: "archived", Phrase: "Archived", Reason: "Archived after its goal finished.",
			Supervisor: "none_recorded", Can: []string{}, Archived: true, Ignored: true, Lanes: noLanes,
		},
	}
	c.needs = []studio.Need{
		{Key: "k-site", Loop: "example-site", Kind: "waiting", Waiting: "asked", By: "agent", Reason: "Its own thread asked for a person.", Since: at(now.Add(-41 * time.Hour)), Actions: []string{"resume", "stop"}, Note: fixtureHoldNote},
		{Key: "k-held", Loop: "example-held", Kind: "waiting", Waiting: "held", By: "person", Reason: "Held by a person.", Since: at(now.Add(-10 * time.Minute)), Actions: []string{"resume", "stop"}, NoteWithheld: true},
	}
	c.lanes = fixtureLanes(now)
	c.workEvents = initialWorkEvents(now)
	c.workDiffs = initialWorkDiffs(now, c.accounts)
	c.workActionForms = map[string]pendingWorkAction{}
	c.workCheckpointForms = map[string]pendingWorkCheckpoint{}
	c.workCheckpoints = map[string][]recordedWorkCheckpoint{}
	c.reauthAttempts = map[string]*studio.AccountConnect{}
	c.connectAttempts = map[string]*connectAttempt{}
	c.connectProviders = []string{"claude-code", "codex"}
	c.nextAccountID = len(c.accounts)
	c.host = fixtureHostForLevel("ok")
	c.telegramProblem = ""
	c.carryOn = ""
	c.schedules = initialSchedules(now)
	c.skillFiles = map[string]skillFile{}
	c.skillForm = ""
	c.skillPending = skillFile{}
	c.scheduleForms = map[string]pendingSchedule{}
	c.scheduleAdd = initialScheduleAdd()
	c.imports = initialImports()
	c.importForms = map[string]pendingImport{}
	c.importRequested = false
	c.notifyBrowser = false
	c.notifyKinds = initialNotifyKinds()
	c.settingsRevision = 0
	c.settingsForms = map[string]pendingSettings{}
	c.timingOff = false
	c.timingHistory = []studio.RouteTimingChange{}
	c.standardRoutes = initialStandardRoutes()
	c.routesRevision = 0
	c.loopRoutes = initialLoopRouteConfigs()
	c.routeForms = map[string]pendingRoute{}
	c.presence = true
	c.presenceReason = ""
	c.approvals = nil
	c.approvalForms = map[string]pendingApproval{}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) snapshotLocked() studio.Snapshot {
	c.attachLogins()
	hostCopy := c.snapshotHostLocked()
	needs := slices.Clone(c.needs)
	needs = append(needs, c.approvalNeedsLocked()...)
	s := studio.Snapshot{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        c.now().UTC().Truncate(time.Second),
		Complete:      !c.noticesIncomplete,
		Build:         c.build,
		Device:        c.deviceLocked(),
		Host:          &hostCopy,
		LaneDisk:      c.laneDiskLocked(),
		NeedsYou:      needs,
		Loops:         slices.Clone(c.loops),
		Accounts:      studio.AccountsPart{State: "available", Complete: true, ConnectProviders: slices.Clone(c.connectProviders), DefaultRouteOrder: c.defaultRouteOrder, RouteOrderLoops: c.routeOrderLoopsLocked(), Switching: c.switchingPart(), Providers: fixtureProviderUse(), DefaultRoutes: c.defaultRoutesLocked(), DefaultRoutesDiffer: c.defaultRoutesDifferLocked(), Holds: c.holdsLocked(), HoldsUnread: c.holdsUnread, Items: slices.Clone(c.accounts)},
		Work:          c.workLocked(),
		Away:          c.awaySnapshotLocked(),
		Notices:       c.noticesLocked(),
	}
	for i, l := range s.Loops {
		c.carryOnLocked(&s.Loops[i])
		if s.Loops[i].CarryOn == nil {
			s.Loops[i].AtLimit = c.atLimitLocked(l)
		}
		c.billLocked(&s.Loops[i])
	}
	s.ToReview = loopsToReview(s.Loops)
	for _, l := range c.loops {
		switch {
		case l.Archived:
			s.Summary.Archived++
		case l.Inactive:
			s.Summary.Inactive++
		default:
			s.Summary.Loops++
			s.Summary.Lanes += len(l.Lanes.Items)
			if l.State == "supervising" {
				s.Summary.Working++
			}
			if l.State == "waiting_on_limit" {
				s.Summary.AtLimit++
			}
		}
	}
	s.Summary.NeedsYou = len(needs)
	return s
}

const wakeLimitPercent = 90

func loopsToReview(loops []studio.Loop) []studio.Review {
	var out []studio.Review
	for _, l := range loops {
		if l.Archived || l.Inactive || l.Sends == nil || l.Sends.Max <= 0 || l.Sends.Used*100 < l.Sends.Max*wakeLimitPercent {
			continue
		}
		out = append(out, studio.Review{
			Key: l.Key, Loop: l.InternalName, Kind: "wake_limit", ThresholdPercent: wakeLimitPercent,
			Reason: fmt.Sprintf("It is close to its wake limit (%d/%d).", l.Sends.Used, l.Sends.Max),
		})
	}
	return out
}

const nonPersonReason = "this Studio session was opened from a BB thread environment, not a person's terminal; open Studio from a plain terminal or relaunch LooptenderMenu from Finder"

func (c *Core) Info(_ context.Context, _ string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	reason := ""
	if !c.person && c.changes != "off" && c.changes != "remote" {
		reason = nonPersonReason
	}
	return json.Marshal(studio.Info{SchemaVersion: studio.SchemaVersion, Build: c.build, Changes: c.changes, Person: c.person, Presence: c.person && c.presence, Form: c.form, NonPersonReason: reason})
}

func (c *Core) Snapshot(_ context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return json.Marshal(c.snapshotLocked())
}

func (c *Core) Subscribe(ctx context.Context) (<-chan json.RawMessage, error) {
	ch := make(chan json.RawMessage, 1)
	c.mu.Lock()
	c.subscribers[ch] = struct{}{}
	c.mu.Unlock()
	go func() {
		<-ctx.Done()
		c.mu.Lock()
		delete(c.subscribers, ch)
		c.mu.Unlock()
		close(ch)
	}()
	return ch, nil
}

func (c *Core) broadcast() {
	c.mu.Lock()
	defer c.mu.Unlock()
	raw, err := json.Marshal(c.snapshotLocked())
	if err != nil {
		return
	}
	for ch := range c.subscribers {
		select {
		case <-ch:
		default:
		}
		select {
		case ch <- raw:
		default:
		}
	}
}

func (c *Core) loopIndex(key string) int {
	return slices.IndexFunc(c.loops, func(l studio.Loop) bool { return l.Key == key })
}

var openActions = map[string]bool{"open_session": true, "open_pause": true, "open_hand_back": true}

func parseAction(body json.RawMessage) (string, string, error) {
	var req studio.ActionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return "", "", &Refusal{Status: http.StatusBadRequest, Text: "The body is not an action."}
	}
	switch req.Action {
	case "move":
		if req.Route == "" || req.Route == "primary" || len(req.Route) > 128 {
			return "", "", &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
		return req.Action, req.Route, nil
	case "open_session":
		if !slices.Contains(openWayIDs, req.Way) || req.Route != "" {
			return "", "", &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
		return req.Action, req.Way, nil
	case "open_pause", "open_hand_back":
		if req.Route != "" || req.Way != "" {
			return "", "", &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
		return req.Action, "", nil
	case "pause", "stop", "resume", "own", "follow_standard", "archive", "unarchive", "ignore", "unignore":
		if req.Route != "" {
			return "", "", &Refusal{Status: http.StatusBadRequest, Text: "Only move takes a route."}
		}
		return req.Action, "", nil
	}
	return "", "", &Refusal{Status: http.StatusBadRequest, Text: "Unknown action."}
}

func reply(r studio.ChangeReply) (json.RawMessage, error) {
	r.SchemaVersion = studio.SchemaVersion
	return json.Marshal(r)
}

func refused(outcome, text string, retry bool) (json.RawMessage, error) {
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: outcome, Text: text, Retry: retry}})
}

var verbs = map[string]string{
	"pause":           "Pause",
	"stop":            "Stop",
	"resume":          "Resume",
	"own":             "Use own list",
	"follow_standard": "Follow default",
	"archive":         "Archive",
	"unarchive":       "Unarchive",
	"ignore":          "Archive",
	"unignore":        "Unarchive",
}

var pastTense = map[string]string{"pause": "paused", "stop": "stopped"}

func leftOut(action string) string {
	return "2 loops are left out, not " + pastTense[action] + " (1 mid-check, 1 unreadable). "
}

func holdReview(action string, all bool, expires time.Time) (lines, details [][]studio.TextPart) {
	first, second := "Nothing is sent until you resume it.", "The session is not stopped: a running turn, a running check and its lanes keep going."
	changed := "If the loop's control record changes before you confirm, nothing is changed and you are asked to review again."
	switch {
	case action == "stop" && all:
		first, second = leftOut(action)+"Running turns are cut off where the agent allows: 1 loop on confirming, 2 at the next check. This review cannot confirm that the sessions stopped.", "Nothing is sent to a stopped loop until you resume it. Lanes keep running, and 4 queued messages may run."
	case action == "stop":
		first, second = "The loop's next check cuts off a running turn. This review cannot confirm that the session stopped.", "Nothing is sent until you resume it. 3 of its lanes will keep running, and 4 queued messages may run."
	case all:
		first, second = leftOut(action)+"Nothing is sent to a paused loop until you resume it.", "Sessions are not stopped: running turns, running checks and lanes keep going."
	}
	if all {
		changed = "If a loop's control record changes before you confirm, that loop is not changed and you are asked to review it again."
	}
	return [][]studio.TextPart{{{T: first}}, {{T: second}}},
		[][]studio.TextPart{{{T: changed}}, {{T: "This review expires at "}, {At: at(expires), F: "clock"}, {T: "."}}}
}

func (c *Core) Prepare(_ context.Context, _ string, key string, body json.RawMessage, form string) (json.RawMessage, error) {
	if req, ok, err := isMoveTo(body); ok {
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if form != c.form {
			return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
		}
		if req.Action == "renew_person_moves" {
			return c.prepareRenew(key)
		}
		return c.prepareMoveTo(key, req)
	}
	action, route, err := parseAction(body)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	if action == "move" {
		return c.prepareMove(key, route)
	}
	if action == "open_session" || action == "open_pause" || action == "open_hand_back" {
		return c.prepareOpen(key, action, route)
	}
	if key == "all" {
		if action != "pause" && action != "stop" {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: "Bulk action must be pause or stop."}
		}
		var names []string
		for _, l := range c.loops {
			if !l.Inactive && !l.Archived && slices.Contains(l.Can, action) {
				names = append(names, l.Name)
			}
		}
		if len(names) == 0 {
			return refused("unchanged", "No loops can be "+action+"d right now.", false)
		}
		now := c.now().UTC()
		c.nextForm++
		token := "review-" + strconv.Itoa(c.nextForm)
		c.pending[token] = pending{key: "all", action: action, revision: c.revisions["all"], expires: now.Add(2 * time.Minute)}
		lines, details := holdReview(action, true, now.Add(2*time.Minute))
		details = append([][]studio.TextPart{{{T: fmt.Sprintf("%s %d loops: %s.", verbs[action], len(names), joinNames(names))}}, {{T: "example-notes will not be " + pastTense[action] + ": looptender is in the middle of a check on it."}}, {{T: "example-docs will not be " + pastTense[action] + ": its control record could not be read."}}}, details...)
		return reply(studio.ChangeReply{Preview: &studio.Preview{
			Action:    action,
			Key:       "all",
			Title:     verbs[action] + " all loops",
			Lines:     lines,
			Details:   details,
			Confirm:   verbs[action] + " all",
			Form:      token,
			ExpiresAt: now.Add(2 * time.Minute),
		}})
	}
	i := c.loopIndex(key)
	if i < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	loop := c.loops[i]
	if action == "archive" || action == "unarchive" || action == "ignore" || action == "unignore" {
		if !c.person || c.changes != "all" {
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with --allow-changes can archive or unarchive a loop."}
		}
		wantIgnore := action == "archive" || action == "ignore"
		if wantIgnore && (loop.Archived || loop.Ignored) {
			return refused("unchanged", loop.InternalName+" is already archived. Nothing was changed.", false)
		}
		if !wantIgnore && !loop.Archived && !loop.Ignored {
			return refused("unchanged", loop.InternalName+" is not archived. Nothing was changed.", false)
		}
		now := c.now().UTC()
		c.nextForm++
		token := "review-" + strconv.Itoa(c.nextForm)
		c.pending[token] = pending{key: key, action: action, revision: c.revisions[key], expires: now.Add(2 * time.Minute)}
		title := "Archive " + loop.InternalName + "?"
		lines := [][]studio.TextPart{{{T: "Moves " + loop.InternalName + " to the archived list."}}}
		if !wantIgnore {
			title = "Unarchive " + loop.InternalName + "?"
			lines = [][]studio.TextPart{{{T: "Returns " + loop.InternalName + " to the active loops list."}}}
		}
		return reply(studio.ChangeReply{Preview: &studio.Preview{
			Action:    action,
			Key:       key,
			Title:     title,
			Lines:     lines,
			Confirm:   verbs[action],
			Form:      token,
			ExpiresAt: now.Add(2 * time.Minute),
		}})
	}
	if action == "own" || action == "follow_standard" {
		if c.changes != "all" {
			return refused("refused", "Changing a loop's route mode needs --allow-changes.", false)
		}
		if !c.person {
			return refused("refused", "Only a person can change whether a loop follows the default route list: open the panel from an ordinary terminal outside BB. Nothing was changed.", false)
		}
		if !slices.Contains(loop.RouteCan, action) {
			return refused("unchanged", "This loop already uses that route mode. Nothing was changed.", false)
		}
		now := c.now().UTC()
		c.nextForm++
		token := "review-" + strconv.Itoa(c.nextForm)
		c.pending[token] = pending{key: key, action: action, revision: c.revisions[key], expires: now.Add(2 * time.Minute)}
		title := "Follow the Accounts default route order for " + loop.InternalName + "?"
		lines := [][]studio.TextPart{
			{{T: "Switches this loop to loop.routes: standard so it follows the default route order on its next check."}},
			{{T: "Holds, budgets, handoff settings, and conversation-creation limits stay unchanged."}},
		}
		if action == "own" {
			title = "Pin " + loop.InternalName + " to its own route list?"
			lines = [][]studio.TextPart{
				{{T: "Copies the resolved routes into fallbacks.yaml beside this loop's configuration."}},
				{{T: "Future Accounts page reorders will not affect this loop."}},
			}
		}
		return reply(studio.ChangeReply{Preview: &studio.Preview{
			Action:    action,
			Key:       key,
			Title:     title,
			Lines:     lines,
			Confirm:   verbs[action],
			Form:      token,
			ExpiresAt: now.Add(2 * time.Minute),
		}})
	}
	if !slices.Contains(loop.Can, action) {
		return refused("refused", "That change is not available for "+loop.InternalName+" now.", false)
	}
	if action == "resume" && !c.person {
		return refused("refused", "Resume needs a person's session on a panel a person started.", false)
	}
	asLimit := asLimitOf(body)
	if asLimit != "" {
		if c.changes == "remote" || action != "resume" {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
		if r := asLimitRefusal(loop, asLimit, c.now()); r != nil {
			return reply(studio.ChangeReply{Result: r})
		}
	}
	now := c.now().UTC()
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = pending{key: key, action: action, revision: c.revisions[key], expires: now.Add(2 * time.Minute), asLimit: asLimit}
	lines := [][]studio.TextPart{{{T: "Loop: " + loop.InternalName}}}
	title, confirm := verbs[action]+" "+loop.InternalName, verbs[action]
	if asLimit != "" {
		lines = asLimitLines(*loop.UnknownError)
		title, confirm = "Treat the error of "+loop.InternalName+" as a limit?", "Treat it as a limit"
	} else if action == "resume" && loop.UnknownError != nil {
		title, confirm = "Let "+loop.InternalName+" try again?", "Try again"
	}
	var details [][]studio.TextPart
	if action == "resume" {
		ends := "Clears: " + loop.Reason
		if loop.UnknownError != nil {
			ends = "Ends the wait for your answer."
		}
		if asLimit == "" {
			lines = append(lines, []studio.TextPart{{T: ends}})
		}
		lines = append(lines,
			[]studio.TextPart{{T: "Next check by "}, {At: at(now.Add(time.Minute)), F: "clock"}},
		)
	}
	if action == "pause" || action == "stop" {
		lines, details = holdReview(action, false, now.Add(2*time.Minute))
		details = append([][]studio.TextPart{{{T: "Now: " + loop.Phrase + "."}}}, details...)
	} else if loop.Sends != nil {
		lines = append(lines, []studio.TextPart{{T: fmt.Sprintf("Sends used: %d of %d", loop.Sends.Used, loop.Sends.Max)}})
	}
	return reply(studio.ChangeReply{Preview: &studio.Preview{
		Action:    action,
		Key:       key,
		Title:     title,
		Lines:     lines,
		Details:   details,
		Confirm:   confirm,
		Form:      token,
		ExpiresAt: now.Add(2 * time.Minute),
	}})
}

func (c *Core) Confirm(_ context.Context, _ string, key string, body json.RawMessage, form string) (json.RawMessage, error) {
	if req, ok, err := isMoveTo(body); ok {
		if err != nil {
			return nil, err
		}
		if req.Action == "move_to_options" {
			return nil, &Refusal{Status: http.StatusBadRequest, Text: "Choices are read with prepare only."}
		}
		c.mu.Lock()
		p, found := c.pending[form]
		delete(c.pending, form)
		if !found {
			c.mu.Unlock()
			return refused("review_again", "This review was already used or has expired.", true)
		}
		var out json.RawMessage
		if req.Action == "renew_person_moves" {
			out, err = c.confirmRenew(key, p)
		} else {
			out, err = c.confirmMoveTo(key, req, p)
		}
		c.mu.Unlock()
		if err == nil {
			c.broadcast()
		}
		return out, err
	}
	action, route, err := parseAction(body)
	if err != nil {
		return nil, err
	}
	if asLimitOf(body) != "" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	c.mu.Lock()
	p, ok := c.pending[form]
	delete(c.pending, form)
	if !ok {
		c.mu.Unlock()
		return refused("review_again", "This review was already used or has expired.", true)
	}
	if openActions[action] || openActions[p.action] {
		out, err := c.confirmOpen(key, route, action, p)
		c.mu.Unlock()
		if err == nil {
			c.broadcast()
		}
		return out, err
	}
	if action == "move" || p.action == "move" {
		out, err := c.confirmMove(key, route, action, p)
		c.mu.Unlock()
		if err == nil {
			c.broadcast()
		}
		return out, err
	}
	if p.key != key || p.action != action {
		c.mu.Unlock()
		return refused("refused", "This review was for a different change.", false)
	}
	if c.now().After(p.expires) {
		c.mu.Unlock()
		return refused("review_again", "This review has expired.", true)
	}
	if c.revisions[key] != p.revision {
		c.mu.Unlock()
		return refused("review_again", "The loop changed since this review.", true)
	}
	if (action == "resume" || action == "own" || action == "follow_standard" || action == "archive" || action == "unarchive" || action == "ignore" || action == "unignore") && !c.person {
		c.mu.Unlock()
		return refused("refused", "Only a person can carry out this change on a panel a person started.", false)
	}
	if key == "all" {
		c.revisions["all"]++
		changed := 0
		for idx := range c.loops {
			l := &c.loops[idx]
			if l.Inactive || l.Archived || !slices.Contains(l.Can, action) {
				continue
			}
			c.revisions[l.Key]++
			switch action {
			case "pause":
				l.State, l.Phrase, l.Reason = "paused", "Paused", "Paused by a person."
				l.Can = []string{"resume", "stop"}
			case "stop":
				l.State, l.Phrase, l.Reason, l.NeedsYou = "stopped", "Stopped", "Stopped by a person.", false
				l.Can = []string{"resume"}
				c.needs = slices.DeleteFunc(c.needs, func(n studio.Need) bool { return n.Key == l.Key })
			}
			changed++
		}
		verbPast := "Paused"
		if action == "stop" {
			verbPast = "Stopped"
		}
		text := fmt.Sprintf("%s %d loops. 2 loops were left out and not %s (1 mid-check, 1 unreadable).", verbPast, changed, pastTense[action])
		c.mu.Unlock()
		c.broadcast()
		return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "partial", Text: text}})
	}
	i := c.loopIndex(key)
	loop := &c.loops[i]
	if p.asLimit != "" {
		r := asLimitRefusal(*loop, p.asLimit, c.now())
		if r == nil && c.unknownErrorUnsaved {
			r = &studio.Result{Outcome: "refused", Code: "as_limit_unsaved", Text: "The answer could not be saved, so the loop is still waiting for you. Nothing was changed."}
		}
		if r != nil {
			c.mu.Unlock()
			return reply(studio.ChangeReply{Result: r})
		}
	}
	c.revisions[key]++
	text := ""
	switch action {
	case "resume":
		loop.State, loop.Phrase, loop.Reason, loop.NeedsYou = "supervising", "Supervising", "Resumed by a person.", false
		loop.Can = []string{"pause", "stop"}
		loop.UnknownError = nil
		text = "Resumed " + loop.InternalName + "."
		if p.asLimit != "" {
			text = asLimitDone(text)
		}
	case "pause":
		loop.State, loop.Phrase, loop.Reason = "paused", "Paused", "Paused by a person."
		loop.Can = []string{"resume", "stop"}
		text = "Paused " + loop.InternalName + "."
	case "stop":
		loop.State, loop.Phrase, loop.Reason, loop.NeedsYou = "stopped", "Stopped", "Stopped by a person.", false
		loop.Can = []string{"resume"}
		text = "Stopped " + loop.InternalName + "."
	case "own":
		loop.RouteMode = "own"
		loop.RouteCan = []string{"follow_standard"}
		text = loop.InternalName + " is now pinned to its own fallbacks.yaml."
	case "follow_standard":
		loop.RouteMode = "standard"
		loop.RouteCan = []string{"own"}
		text = loop.InternalName + " now follows the default route list."
	case "archive", "ignore":
		if c.changes != "all" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with --allow-changes can archive a loop."}
		}
		loop.Archived = true
		loop.Ignored = true
		loop.State, loop.Phrase, loop.Reason, loop.NeedsYou = "archived", "Archived", "Archived by a person.", false
		loop.Can = []string{}
		text = "Archived " + loop.InternalName + "."
	case "unarchive", "unignore":
		if c.changes != "all" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with --allow-changes can unarchive a loop."}
		}
		loop.Archived = false
		loop.Ignored = false
		loop.State, loop.Phrase, loop.Reason = "paused", "Paused", "Unarchived by a person."
		loop.Can = []string{"resume", "stop"}
		text = "Unarchived " + loop.InternalName + "."
	}
	if !loop.NeedsYou {
		c.needs = slices.DeleteFunc(c.needs, func(n studio.Need) bool { return n.Key == key })
	}
	c.mu.Unlock()
	c.broadcast()
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: text}})
}

func parseAccountAction(body json.RawMessage, isPrepare bool) (studio.AccountActionRequest, error) {
	var req studio.AccountActionRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "The body is not an account action."}
	}
	if req.Label != "" && !(isPrepare && (req.Action == "add_default_login" || req.Action == "connect_another_account")) {
		return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Only add_default_login and connect_another_account take a label."}
	}
	if !holdAction(req.Action) && req.Provider != "" && !(isPrepare && req.Action == "connect_another_account") {
		return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Only connect_another_account takes a provider."}
	}
	switch req.Action {
	case "add_to_router_set":
		if req.Enabled != nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid add_to_router_set request."}
		}
		return req, nil
	case "add_default_login":
		if req.Enabled != nil || len(req.IDs) > 0 || req.ReservePercent != nil || (isPrepare && (req.Label == "") == (req.Account == "")) || (!isPrepare && req.Account != "") {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid add_default_login request."}
		}
		return req, nil
	case "set_default_login", "clear_default_login":
		if req.Enabled != nil || len(req.IDs) > 0 || req.ReservePercent != nil || (!isPrepare && req.Account != "") || (isPrepare && req.Action == "clear_default_login" && req.Account == "") {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid " + req.Action + " request."}
		}
		return req, nil
	case "set_default_route_order", "set_subscription_switching":
		if isPrepare {
			if req.Enabled == nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil {
				return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid " + req.Action + " request."}
			}
		} else if req.Enabled != nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Confirm takes only action."}
		}
		return req, nil
	case "set_account_order":
		if isPrepare {
			if len(req.IDs) == 0 || req.Enabled != nil || req.Account != "" || req.ReservePercent != nil {
				return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid set_account_order request."}
			}
		} else if req.Enabled != nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Confirm takes only action."}
		}
		return req, nil
	case "set_account_reserve":
		if isPrepare {
			if req.Account == "" || req.ReservePercent == nil || *req.ReservePercent < 0 || *req.ReservePercent > 50 || *req.ReservePercent%5 != 0 || req.Enabled != nil || len(req.IDs) > 0 {
				return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid set_account_reserve request."}
			}
		} else if req.Enabled != nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Confirm takes only action."}
		}
		return req, nil
	case "connect_another_account":
		if isPrepare {
			if req.Enabled != nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil {
				return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid connect_another_account request."}
			}
		} else if req.Enabled != nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil || req.Provider != "" || req.Label != "" {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Confirm takes only action."}
		}
		return req, nil
	case "clear_account_hold", "clear_provider_restriction", "narrow_provider_restriction":
		if !validHoldRequest(req, isPrepare) {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid " + req.Action + " request."}
		}
		return req, nil
	case "refresh_quota", "reauth", "review_selection", "use_current_program", "keep_usage_updated", "check_sign_in", "pause_usage_updates", "remove":
		if isPrepare {
			if req.Account == "" || req.Enabled != nil || len(req.IDs) > 0 || req.ReservePercent != nil {
				return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Invalid account CLI action request."}
			}
		} else if req.Enabled != nil || len(req.IDs) > 0 || req.Account != "" || req.ReservePercent != nil {
			return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Confirm takes only action."}
		}
		return req, nil
	default:
		return studio.AccountActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "Unknown account action."}
	}
}

func (c *Core) PrepareAccount(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	req, err := parseAccountAction(body, true)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	if holdAction(req.Action) {
		if !c.person || c.changes != "all" {
			return nil, &Refusal{Status: http.StatusForbidden, Text: holdPersonOnly}
		}
	} else if req.Action == "remove" {
		if !c.person || c.changes != "all" {
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can remove an account."}
		}
	} else if req.Action == "pause_usage_updates" {
		if !c.person || c.changes != "all" {
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can pause automatic usage updates."}
		}
	} else if req.Action == "connect_another_account" {
		if !c.person || c.changes != "all" {
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can connect an account."}
		}
	} else if personOnlyAccountAction(req.Action) {
		if !c.person || c.changes == "remote" || c.changes == "off" {
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session can refresh account quota, review a selection or re-authenticate an account."}
		}
	} else if c.changes != "all" {
		return refused("refused", "Accounts routing and reserve changes need --allow-changes.", false)
	}
	now := c.now().UTC()
	var title, summary, confirm, previewKey, attemptID string
	previewKey = "accounts"
	var lines, details [][]studio.TextPart
	var caveats []int
	p := pending{key: "accounts", action: req.Action, revision: c.accountsRevision, expires: now.Add(2 * time.Minute), defaultBefore: c.defaultRouteOrder}
	switch req.Action {
	case "clear_account_hold", "clear_provider_restriction", "narrow_provider_restriction":
		h, ok := c.holdFor(req)
		if !ok {
			return refused("review_again", "That hold is no longer recorded. Nothing was changed.", true)
		}
		p.hold = h
		if previewKey = h.Account; previewKey == "" {
			previewKey = h.Provider
		}
		title, confirm, summary, lines = accountHoldReview(req.Action, h)
		caveats = []int{len(lines) - 1}
	case "set_default_route_order":
		if !c.person {
			return refused("refused", "Only a person can change whether Accounts order drives the default route order: open the panel from an ordinary terminal outside BB. Nothing was changed.", false)
		}
		want := *req.Enabled
		if c.defaultRouteOrder == want {
			return refused("unchanged", "Accounts default route order is already in that state. Nothing was changed.", false)
		}
		p.enabled = want
		if want {
			title, confirm = "Use Accounts order as the default route order?", "Enable default route order"
			lines = [][]studio.TextPart{
				{{T: "Reordering accounts on the Accounts page will update routes.yaml for every loop following the standard route list."}},
				{{T: "Loops with their own fallbacks.yaml or pinned routes are unaffected. Changes apply at the next check, never mid-turn."}},
			}
		} else {
			title, confirm = "Stop linking Accounts order to the default route order?", "Disable default route order"
			lines = [][]studio.TextPart{
				{{T: "Accounts order returns to display-only. Existing routes.yaml and all loops stay as they are."}},
			}
		}
	case "set_subscription_switching":
		if !c.person {
			return refused("refused", "Only a person can turn subscription switching on or off: open the panel from an ordinary terminal outside BB. Nothing was changed.", false)
		}
		want := *req.Enabled
		if c.switching == want {
			return refused("unchanged", "Subscription switching is already in that state. Nothing was changed.", false)
		}
		if want && c.defaultLoginOutside {
			return refused("needs_router_set", "Not turned on yet: example-default holds the login the claude command uses by default on this computer, but it is not in the router's set. Nothing was changed.", false)
		}
		if want && c.defaultLoginMissing {
			var choices []studio.Choice
			for _, a := range c.accounts {
				if a.Provider == "claude-code" && a.ID != "" {
					choices = append(choices, studio.Choice{ID: a.ID, Label: a.Label})
				}
			}
			return reply(studio.ChangeReply{Result: &studio.Result{
				Outcome: "needs_default_login",
				Text:    "Which account is the default claude login?",
				Lines: []string{
					"Login folder: /home/example/.claude",
					"Not checked: no sign-in runs. Pick the account that login is signed in to; a new name lists it as a separate subscription.",
				},
				Choices: choices,
			}})
		}
		p.enabled = want
		if want {
			title, confirm = "Turn on subscription switching?", "Turn on"
			lines = [][]studio.TextPart{}
			if !c.routerService {
				lines = append(lines, []studio.TextPart{{T: "First installs the router service: two launchd jobs that run the fictional looptender, start at login and keep running when BB or Studio quits."}})
			}
			lines = append(lines, [][]studio.TextPart{
				{{T: "Claude Code sessions in the fictional example directory continue on the next subscription with room when theirs is at a limit."}},
				{{T: "Using several subscriptions through one router may be governed by your plan's terms. Check them for each subscription you add."}},
			}...)
			caveats = []int{len(lines) - 1}
		} else {
			title, confirm = "Turn off subscription switching?", "Turn off"
			lines = [][]studio.TextPart{
				{{T: "Sessions go back to their own subscription at once."}},
				{{T: "The router service stays installed and idle, so turning switching on again needs no setup."}},
			}
		}
	case "add_default_login":
		if !c.person {
			return refused("refused", "Only a person can add an account for subscription switching. Nothing was changed.", false)
		}
		if !c.defaultLoginMissing {
			return refused("refused", "Switching no longer needs this. Turn the switch on again to see what it needs. Nothing was changed.", false)
		}
		if req.Account != "" {
			var chosen *studio.Account
			for i := range c.accounts {
				if c.accounts[i].ID == req.Account && c.accounts[i].Provider == "claude-code" {
					chosen = &c.accounts[i]
				}
			}
			if chosen == nil {
				return refused("refused", "That account cannot be the default login: it is not a Claude Code account with a login folder of its own. Nothing was changed.", false)
			}
			p.label, p.account = chosen.Label, chosen.ID
			title, confirm = "Use this account for the default login?", "Use it"
			lines = [][]studio.TextPart{
				{{T: "Marks " + chosen.Label + " as this computer's default Claude Code login (/home/example/.claude). Adds no account."}},
				{{T: "Switching treats the two as one subscription: a session on the default login is on " + chosen.Label + ", and is never moved to " + chosen.Label + "."}},
				{{T: "Not checked: it is your statement. If it is wrong, sessions on the default login only miss switching; they are never charged to " + chosen.Label + "."}},
				{{T: "Reads no credential and signs nothing in. Change or clear it later from " + chosen.Label + " in Accounts."}},
				{{T: "Older looptender builds refuse the accounts file until the mark is cleared."}},
				{{T: "Switching stays off. Next, the review for turning it on opens."}},
			}
			break
		}
		if strings.TrimSpace(req.Label) != req.Label || len(req.Label) > 120 {
			return refused("name_refused", "Give the account a name: plain text of at most 120 bytes (a letter outside English can take two to four), with no space at either end. Nothing was changed.", false)
		}
		for _, a := range c.accounts {
			if a.Label == req.Label {
				return refused("name_refused", "Another account is already named "+req.Label+". Choose another name. Nothing was changed.", false)
			}
		}
		p.label = req.Label
		title, confirm = "Add the default login as an account?", "Add account"
		lines = [][]studio.TextPart{
			{{T: "Adds a Claude Code account named " + req.Label + " for this computer's default login, with CLAUDE_CONFIG_DIR unset (selection inherited)."}},
			{{T: "Reads no credential and signs nothing in."}},
			{{T: "Switching stays off. Next, the review for turning it on opens."}},
		}
	case "set_default_login", "clear_default_login":
		if !c.person {
			return refused("refused", "Only a person can change which account is the default login. Nothing was changed.", false)
		}
		marked := -1
		for i := range c.accounts {
			if c.accounts[i].DefaultLogin {
				marked = i
			}
		}
		if marked < 0 {
			return refused("review_again", "No account is marked as the default login now. Read Accounts again; nothing was changed.", true)
		}
		from := c.accounts[marked]
		if req.Action == "clear_default_login" {
			if req.Account != from.ID {
				return refused("review_again", "The default login mark changed. Read Accounts again; nothing was changed.", true)
			}
			p.account, p.label = from.ID, from.Label
			title, confirm = "Clear the default login mark?", "Clear it"
			lines = [][]studio.TextPart{
				{{T: "Stops treating " + from.Label + " as this computer's default Claude Code login (/home/example/.claude)."}},
				{{T: "If switching is on, sessions on the default login stop switching until the default login is named again."}},
				{{T: "Writes the lowest accounts-file schema the remaining accounts need. Reads no credential and signs nothing in."}},
				{{T: "A provider refusal the router holds on the default login stays recorded, and applies again if an account is marked, until a person lifts it with `looptender router retry --default-login --lift-restriction`."}},
			}
			break
		}
		var choices []studio.Choice
		for _, a := range c.accounts {
			if a.Provider == "claude-code" && a.ID != "" && a.ID != from.ID {
				choices = append(choices, studio.Choice{ID: a.ID, Label: a.Label})
			}
		}
		if req.Account == "" {
			return reply(studio.ChangeReply{Result: &studio.Result{
				Outcome: "choose_default_login",
				Text:    "Which account is the default claude login?",
				Lines:   []string{"Login folder: /home/example/.claude", "Not checked: no sign-in runs."},
				Choices: choices,
			}})
		}
		var to *studio.Choice
		for i := range choices {
			if choices[i].ID == req.Account {
				to = &choices[i]
			}
		}
		if to == nil {
			return refused("review_again", "That account cannot be the default login now. Read Accounts again; nothing was changed.", true)
		}
		p.account, p.label = to.ID, to.Label
		title, confirm = "Use this account for the default login?", "Use it"
		lines = [][]studio.TextPart{
			{{T: "Marks " + to.Label + " instead of " + from.Label + " as this computer's default Claude Code login (/home/example/.claude). Adds no account."}},
			{{T: "Not checked: it is your statement. If it is wrong, sessions on the default login only miss switching; they are never charged to " + to.Label + "."}},
			{{T: "Reads no credential and signs nothing in."}},
			{{T: "Older looptender builds refuse the accounts file until the mark is cleared."}},
		}
	case "add_to_router_set":
		if !c.person {
			return refused("refused", "Only a person can add an account for subscription switching. Nothing was changed.", false)
		}
		if !c.defaultLoginOutside {
			return refused("refused", "Switching no longer needs this. Turn the switch on again to see what it needs. Nothing was changed.", false)
		}
		title, confirm = "Add this account to the router's set?", "Add to the set"
		lines = [][]studio.TextPart{
			{{T: "Adds example-default to the router's set, so switching can bring this computer's default Claude Code sessions back to it."}},
			{{T: "Switching stays off. Next, the review for turning it on opens."}},
		}
	case "set_account_order":
		if !c.person {
			return refused("refused", "Only a person can reorder accounts: open the panel from an ordinary terminal outside BB. Nothing was changed.", false)
		}
		byID := map[string]studio.Account{}
		for _, a := range c.accounts {
			byID[a.ID] = a
		}
		seen := map[string]bool{}
		resolved := make([]string, 0, len(c.accounts))
		for _, id := range req.IDs {
			if _, ok := byID[id]; !ok || seen[id] {
				return refused("review_again", "The account list changed. Read it again, then reorder again.", true)
			}
			seen[id] = true
			resolved = append(resolved, id)
		}
		for _, a := range c.accounts {
			if !seen[a.ID] {
				resolved = append(resolved, a.ID)
			}
		}
		p.ids = resolved
		title, confirm = "Save new account priority order?", "Save order"
		if c.defaultRouteOrder {
			lines = [][]studio.TextPart{
				{{T: "Saves the new account order and projects it onto the standard route list (routes.yaml)."}},
			}
		} else {
			lines = [][]studio.TextPart{
				{{T: "Display order only: routes.yaml and loops are not changed until default route order is enabled."}},
			}
		}
	case "set_account_reserve":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
		if idx < 0 {
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		acc := c.accounts[idx]
		before := acc.ReservePercent
		after := *req.ReservePercent
		if before == after {
			return refused("unchanged", fmt.Sprintf("Personal reserve for %s is already %d%%. Nothing was changed.", acc.Label, after), false)
		}
		if after < before && !c.person {
			return refused("refused", "Only a person can lower a personal usage reserve: open the panel from an ordinary terminal outside BB. Raising it works here. Nothing was changed.", false)
		}
		p.accountID = acc.ID
		p.reserveBefore = before
		p.reserveAfter = after
		title = fmt.Sprintf("Change personal usage reserve for %s?", acc.Label)
		confirm = "Save personal reserve"
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("Personal reserve: %d%% → %d%% across all reported windows on %s.", before, after, acc.Label)}},
			{{T: "Evaluated against fresh structured window readings only; missing or stale readings never trigger a move."}},
		}
	case "refresh_quota":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
		if idx < 0 {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
		}
		acc := c.accounts[idx]
		p.accountID = acc.ID
		previewKey = acc.ID
		title = "Retrieve usage for " + acc.Label + "?"
		confirm = "Retrieve usage"
		cmd := acc.Provider + " usage"
		switch acc.Provider {
		case "codex":
			cmd = "codex app-server (account/rateLimits/read)"
		case "claude-code":
			cmd = "claude usage exchange (read-only, no model request)"
		case "antigravity":
			cmd = "antigravity /usage (read-only plan mode)"
		}
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("Reviewed CLI context: %s · %s (%s, isolated) — command: %s.", acc.ProviderName, acc.Label, acc.Provider, cmd)}},
		}
		summary = fmt.Sprintf("Refresh read-only quota for %s (%s · %s, isolated).", acc.Label, acc.ProviderName, cmd)
		details = [][]studio.TextPart{
			{{T: "Reads subscription usage windows once without starting a model request or login."}},
		}
	case "connect_another_account":
		provider := strings.TrimSpace(req.Provider)
		if !slices.Contains(c.connectProviders, provider) {
			return refused("refused", "Connecting another account is not available for that provider.", false)
		}
		label := strings.TrimSpace(req.Label)
		if label == "" || len(label) > 120 {
			return refused("refused", "Enter an account label between 1 and 120 UTF-8 bytes.", false)
		}
		for _, a := range c.accounts {
			if strings.EqualFold(strings.TrimSpace(a.Label), label) {
				return refused("refused", "An account named "+label+" already exists. Choose a different label.", false)
			}
		}
		hasProviderAccount := slices.ContainsFunc(c.accounts, func(a studio.Account) bool { return a.Provider == provider })
		pName := connectProviderDisplayName(provider)
		cmd := provider + " login"
		if provider == "claude-code" {
			cmd = "claude auth login"
		}
		c.nextForm++
		attemptID = fmt.Sprintf("%032x", c.nextForm)
		p.provider = provider
		p.label = label
		p.attemptID = attemptID
		previewKey = provider
		title = "Connect " + label + "?"
		confirm = "Start sign-in"
		summary = fmt.Sprintf("Start isolated sign-in for %s (%s · %s, isolated).", label, pName, cmd)
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("Adds %s (%s) to accounts.json after sign-in completes.", label, pName)}},
			{{T: fmt.Sprintf("Reviewed CLI context: %s · %s (%s, isolated) — command: %s.", pName, label, provider, cmd)}},
		}
		if hasProviderAccount {
			caveats = append(caveats, len(lines))
			lines = append(lines, []studio.TextPart{{T: fmt.Sprintf("You already have a %s account in this catalog. Using multiple accounts may be governed by your plan's terms; check them before connecting another.", pName)}})
		}
		details = [][]studio.TextPart{
			{{T: "Starts an isolated provider sign-in flow on this device. Complete sign-in personally in your browser."}},
			{{T: "Credentials stay inside the isolated provider home and are never logged or written to audit files."}},
		}
	case "reauth":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
		if idx < 0 {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
		}
		acc := c.accounts[idx]
		if !acc.CanReauth {
			return refused("refused", acc.Label+" cannot be re-authenticated from Studio.", false)
		}
		p.accountID = acc.ID
		c.nextForm++
		attemptID = fmt.Sprintf("%032x", c.nextForm)
		p.attemptID = attemptID
		previewKey = acc.ID
		title = "Re-authenticate " + acc.Label + "?"
		confirm = "Start sign-in"
		cmd := acc.Provider + " login"
		if acc.Provider == "claude-code" {
			cmd = "claude auth login"
		}
		summary = fmt.Sprintf("Start isolated sign-in for %s (%s · %s, isolated).", acc.Label, acc.ProviderName, cmd)
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("Reviewed CLI context: %s · %s (%s, isolated) — command: %s.", acc.ProviderName, acc.Label, acc.Provider, cmd)}},
		}
		details = [][]studio.TextPart{
			{{T: "Starts the isolated provider sign-in flow on this device. Complete sign-in personally in your browser."}},
			{{T: "Credentials stay inside the isolated provider home and are never logged or written to audit files."}},
		}
	case "use_current_program", "keep_usage_updated", "check_sign_in":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
		if idx < 0 {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
		}
		acc := c.accounts[idx]
		if acc.Updates == nil || acc.Updates.Action != req.Action {
			return refused("refused", "This fix is not offered for "+acc.Label+". Nothing was changed.", false)
		}
		p.accountID = acc.ID
		previewKey = acc.ID
		switch req.Action {
		case "use_current_program":
			title = "Use current Claude Code for " + acc.Label + "?"
			confirm = "Use current Claude Code"
			summary = "Point " + acc.Label + " at the Claude Code launcher, now 2.1.341, and check its sign-in once."
			lines = [][]studio.TextPart{{{T: "Program: Claude Code 2.1.326, no longer installed → the Claude Code launcher, now 2.1.341."}}}
			details = [][]studio.TextPart{
				{{T: "Claude Code 2.1.341 carries Anthropic's code signature and is a version the usage reader supports. Each read checks the signature again before it runs."}},
				{{T: "No login, credential read or model request. Quota is not refreshed here."}},
			}
		case "keep_usage_updated":
			title = "Poll usage for " + acc.Label + "?"
			confirm = "Poll usage"
			summary = "Poll usage for " + acc.Label + ": free reads at least five minutes apart."
			lines = [][]studio.TextPart{{{T: "Turns automatic usage reads on again for " + acc.Label + "."}}}
		default:
			title = "Check sign-in for " + acc.Label + "?"
			confirm = "Check sign-in"
			summary = "Ask " + acc.ProviderName + " whether " + acc.Label + " is signed in."
			lines = [][]studio.TextPart{{{T: "Runs the provider's own status command once, in this Studio's environment."}}}
		}
	case "review_selection":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
		if idx < 0 {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
		}
		acc := c.accounts[idx]
		if acc.Updates == nil || acc.Updates.Action != "review_selection" {
			return refused("refused", "This selection or one of its existing paths is unavailable. Nothing was updated.", false)
		}
		p.accountID = acc.ID
		previewKey = acc.ID
		title = "Review " + acc.Label + " for this panel?"
		confirm = "Use this unchanged selection"
		summary = fmt.Sprintf("Review the selection for %s (%s, explicit_directory) in this Studio's environment.", acc.Label, acc.ProviderName)
		lines = [][]studio.TextPart{
			{{T: fmt.Sprintf("Reviewed CLI context: %s · %s (%s, explicit_directory) — command: none; the provider is not queried.", acc.ProviderName, acc.Label, acc.Provider)}},
		}
		details = [][]studio.TextPart{
			{{T: "Rebinds this unchanged selection to this Studio's startup environment. That environment may authenticate differently from another terminal; account identity is not verified."}},
			{{T: fmt.Sprintf("Provider and label stay: %s · %s (explicit_directory).", acc.ProviderName, acc.Label)}},
			{{T: "Program, working directory and account directory stay as selected: claude."}},
			{{T: "Creates a new selection revision and clears previous login and plan observations. No provider is queried and quota is not refreshed; review that read separately afterward."}},
		}
	case "remove":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
		if idx < 0 {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
		}
		acc := c.accounts[idx]
		if c.removeGuardReason != "" {
			return refused("refused", c.removeGuardReason, true)
		}
		if c.hasActiveReauthLocked(acc.ID) {
			return refused("refused", "A sign-in attempt is in progress for "+acc.Label+". Finish or cancel it before removing the account.", true)
		}
		p.accountID = acc.ID
		p.label = acc.Label
		previewKey = acc.ID
		title = "Remove " + acc.Label + " from the catalog?"
		confirm = "Remove account"
		summary = fmt.Sprintf("Remove %s (%s) from accounts.json on this device.", acc.Label, acc.ProviderName)
		lines = [][]studio.TextPart{
			{{T: "Removes only the catalog entry for " + acc.Label + " from accounts.json."}},
			{{T: "Provider credentials, sign-ins, config directories, and loop configs stay untouched."}},
		}
		if len(acc.Loops) > 0 {
			caveats = append(caveats, len(lines))
			lines = append(lines, []studio.TextPart{{T: "Referenced by registered loops: " + strings.Join(acc.Loops, ", ") + ". Their route configs stay untouched until updated."}})
		}
		if c.removeRegistryIncomplete {
			caveats = append(caveats, len(lines))
			lines = append(lines, []studio.TextPart{{T: "Could not read the full loop registry; some registered loop references may not be listed."}})
		}
	case "pause_usage_updates":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
		if idx < 0 {
			return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
		}
		acc := c.accounts[idx]
		if acc.Updates == nil || (acc.Updates.State != "running" && acc.Updates.State != "starting" && acc.Updates.State != "retrying") {
			return refused("refused", "Automatic usage updates are already paused or unavailable for "+acc.Label+". Nothing was changed.", false)
		}
		p.accountID = acc.ID
		p.label = acc.Label
		previewKey = acc.ID
		title = "Pause automatic usage updates?"
		confirm = "Pause usage updates"
		summary = "Pause automatic usage updates for " + acc.Label + "."
		lines = [][]studio.TextPart{
			{{T: "Automatic usage updates turn off for " + acc.Label + ", including default-on updates."}},
			{{T: "Updates stay off across selection changes and updates until you turn them back on."}},
			{{T: "Saved usage evidence keeps its original timestamps."}},
		}
	}
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = p
	return reply(studio.ChangeReply{Preview: &studio.Preview{
		Action:    req.Action,
		Key:       previewKey,
		Title:     title,
		Summary:   summary,
		Lines:     lines,
		Details:   details,
		Caveats:   caveats,
		Confirm:   confirm,
		Form:      token,
		ExpiresAt: now.Add(2 * time.Minute),
		AttemptID: attemptID,
	}})
}

func (c *Core) ConfirmAccount(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	req, err := parseAccountAction(body, false)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	p, ok := c.pending[form]
	delete(c.pending, form)
	if holdAction(req.Action) {
		if !c.person || c.changes != "all" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: holdPersonOnly}
		}
	} else if req.Action == "remove" {
		if !c.person || c.changes != "all" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can remove an account."}
		}
	} else if req.Action == "pause_usage_updates" {
		if !c.person || c.changes != "all" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can pause automatic usage updates."}
		}
	} else if req.Action == "connect_another_account" {
		if !c.person || c.changes != "all" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can connect an account."}
		}
	} else if personOnlyAccountAction(req.Action) {
		if !c.person || c.changes == "remote" || c.changes == "off" {
			c.mu.Unlock()
			return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session can refresh account quota, review a selection or re-authenticate an account."}
		}
	}
	if !ok || p.key != "accounts" || p.action != req.Action || c.now().After(p.expires) {
		c.mu.Unlock()
		return refused("review_again", "This review expired, was already used, or belongs to another page. Review again; nothing was changed.", true)
	}
	if !personOnlyAccountAction(req.Action) && c.accountsRevision != p.revision {
		c.mu.Unlock()
		return refused("review_again", "Accounts changed since this review. Review again; nothing was changed.", true)
	}
	text := ""
	var connect *studio.AccountConnect
	switch req.Action {
	case "add_default_login":
		if !c.person {
			c.mu.Unlock()
			return refused("refused", "Only a person can add an account for subscription switching. Nothing was changed.", false)
		}
		c.defaultLoginMissing = false
		c.accountsRevision++
		text = "Added " + p.label + " as this computer's default Claude Code login."
		if p.account != "" {
			c.markDefaultLogin(p.account)
			text = p.label + " is now this computer's default Claude Code login."
		}
	case "set_default_login", "clear_default_login":
		if !c.person {
			c.mu.Unlock()
			return refused("refused", "Only a person can change which account is the default login. Nothing was changed.", false)
		}
		c.accountsRevision++
		if req.Action == "clear_default_login" {
			c.markDefaultLogin("")
			c.defaultLoginMissing = true
			text = p.label + " is no longer treated as the default login. If switching is on, sessions on the default login stop switching until it is named again."
		} else {
			c.markDefaultLogin(p.account)
			text = p.label + " is now this computer's default Claude Code login, as you stated; not checked."
		}
	case "add_to_router_set":
		if !c.person {
			c.mu.Unlock()
			return refused("refused", "Only a person can add an account for subscription switching. Nothing was changed.", false)
		}
		c.defaultLoginOutside = false
		c.accountsRevision++
		text = "Added example-default to the router's set."
	case "set_subscription_switching":
		if !c.person {
			c.mu.Unlock()
			return refused("refused", "Only a person can turn subscription switching on or off. Nothing was changed.", false)
		}
		c.switching = p.enabled
		c.accountsRevision++
		if p.enabled && !c.routerService {
			c.routerService = true
			text = "Subscription switching is on. The router service is set up and keeps running when BB or Studio quits."
		} else if p.enabled {
			text = "Subscription switching is on."
		} else {
			text = "Subscription switching is off."
		}
	case "set_default_route_order":
		if !c.person {
			c.mu.Unlock()
			return refused("refused", "Only a person can change whether Accounts order drives the default route order. Nothing was changed.", false)
		}
		c.defaultRouteOrder = p.enabled
		if p.enabled {
			c.projectRoutesLocked()
		}
		c.accountsRevision++
		if p.enabled {
			text = "Accounts order now drives the default route order."
		} else {
			text = "Accounts order is now display-only."
		}
	case "set_account_order":
		if !c.person {
			c.mu.Unlock()
			return refused("refused", "Only a person can reorder accounts. Nothing was changed.", false)
		}
		byID := map[string]studio.Account{}
		for _, a := range c.accounts {
			byID[a.ID] = a
		}
		reordered := make([]studio.Account, 0, len(p.ids))
		for _, id := range p.ids {
			a, ok := byID[id]
			if !ok {
				c.mu.Unlock()
				return refused("review_again", "The account list changed since this review. Read it again, then reorder again.", true)
			}
			reordered = append(reordered, a)
		}
		c.accounts = reordered
		c.accountsRevision++
		if p.defaultBefore {
			c.projectRoutesLocked()
			text = "Account priority order saved and projected to the standard route list."
		} else {
			text = "Order saved."
		}
	case "set_account_reserve":
		if p.reserveAfter < p.reserveBefore && !c.person {
			c.mu.Unlock()
			return refused("refused", "Only a person can lower a personal usage reserve. Nothing was changed.", false)
		}
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == p.accountID })
		if idx < 0 {
			c.mu.Unlock()
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		c.accounts[idx].ReservePercent = p.reserveAfter
		c.accountsRevision++
		text = fmt.Sprintf("Personal reserve for %s set to %d%%.", c.accounts[idx].Label, p.reserveAfter)
	case "refresh_quota":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == p.accountID })
		if idx < 0 {
			c.mu.Unlock()
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		now := c.now().UTC().Truncate(time.Second)
		c.accounts[idx].ObservedAt = at(now)
		c.accounts[idx].Freshness = "fresh"
		c.accounts[idx].FailedRefreshAt = nil
		c.accounts[idx].FailedRefreshText = ""
		c.accounts[idx].Stale = false
		text = fmt.Sprintf("Refreshed usage reading for %s.", c.accounts[idx].Label)
	case "review_selection":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == p.accountID })
		if idx < 0 {
			c.mu.Unlock()
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		c.accounts[idx].Updates = &studio.AccountUpdates{State: "starting"}
		text = "This unchanged selection is now bound to this panel's environment. Earlier quota no longer applies. Review a quota refresh separately."
	case "use_current_program", "keep_usage_updated", "check_sign_in":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == p.accountID })
		if idx < 0 {
			c.mu.Unlock()
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		nextState := "starting"
		if req.Action == "keep_usage_updated" {
			nextState = "running"
		}
		c.accounts[idx].Updates = &studio.AccountUpdates{State: nextState}
		c.accountsRevision++
		text = map[string]string{
			"use_current_program": c.accounts[idx].Label + " now follows the Claude Code launcher (2.1.341). Sign-in checked; usage updates start on their own while the menu or a panel is running.",
			"keep_usage_updated":  "Usage polling is on for this selection.",
			"check_sign_in":       "Account login check completed.",
		}[req.Action]
	case "pause_usage_updates":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == p.accountID })
		if idx < 0 {
			c.mu.Unlock()
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		acc := c.accounts[idx]
		if acc.Updates == nil || (acc.Updates.State != "running" && acc.Updates.State != "starting" && acc.Updates.State != "retrying") {
			c.mu.Unlock()
			return refused("refused", "Automatic usage updates are already paused or unavailable for "+acc.Label+". Nothing was changed.", false)
		}
		c.accounts[idx].Updates = &studio.AccountUpdates{
			State:  "off",
			Reason: "account_off",
			Label:  "paused",
			Text:   "Automatic usage updates are paused. Saved evidence retains its time.",
			Action: "keep_usage_updated",
		}
		c.accountsRevision++
		text = "Automatic usage updates paused. Saved evidence retains its time."
	case "connect_another_account":
		if !slices.Contains(c.connectProviders, p.provider) {
			c.mu.Unlock()
			return refused("refused", "Connecting another account is no longer available for that provider.", false)
		}
		for _, a := range c.accounts {
			if strings.EqualFold(strings.TrimSpace(a.Label), p.label) {
				c.mu.Unlock()
				return refused("review_again", "An account named "+p.label+" already exists. Review again with a different label.", true)
			}
		}
		now := c.now().UTC().Truncate(time.Second)
		att := &studio.AccountConnect{
			ID:               p.attemptID,
			AccountID:        "",
			Provider:         p.provider,
			State:            "waiting",
			ExpiresAt:        now.Add(10 * time.Minute),
			AuthorizationURL: "https://auth.example.com/connect/" + p.attemptID[:8],
			SignInURL:        "https://auth.example.com/connect/" + p.attemptID[:8],
		}
		c.connectAttempts[p.attemptID] = &connectAttempt{connect: att, label: p.label}
		cp := *att
		connect = &cp
		text = "Provider sign-in started for " + p.label + ". Complete sign-in personally in your browser."
	case "reauth":
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == p.accountID })
		if idx < 0 {
			c.mu.Unlock()
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		acc := c.accounts[idx]
		now := c.now().UTC().Truncate(time.Second)
		att := &studio.AccountConnect{
			ID:               p.attemptID,
			AccountID:        acc.ID,
			Provider:         acc.Provider,
			State:            "waiting",
			ExpiresAt:        now.Add(10 * time.Minute),
			AuthorizationURL: "https://auth.example.com/sign-in/" + p.attemptID[:8],
			SignInURL:        "https://auth.example.com/sign-in/" + p.attemptID[:8],
		}
		c.reauthAttempts[p.attemptID] = att
		cp := *att
		connect = &cp
		text = "Provider sign-in started for " + acc.Label + ". Complete sign-in personally in your browser."
	case "clear_account_hold", "clear_provider_restriction", "narrow_provider_restriction":
		if !c.applyHold(req.Action, p.hold) {
			c.mu.Unlock()
			return refused("review_again", "The hold changed since this review. Review again; nothing was changed.", true)
		}
		c.accountsRevision++
		text = holdDone(req.Action, p.hold)
	case "remove":
		if c.removeGuardReason != "" {
			c.mu.Unlock()
			return refused("refused", c.removeGuardReason, true)
		}
		if c.hasActiveReauthLocked(p.accountID) {
			c.mu.Unlock()
			return refused("refused", "A sign-in attempt is in progress for "+p.label+". Finish or cancel it before removing the account.", true)
		}
		idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == p.accountID })
		if idx < 0 {
			c.mu.Unlock()
			return refused("review_again", "That account is no longer in the catalog. Read Accounts again.", true)
		}
		c.accounts = slices.Delete(c.accounts, idx, idx+1)
		delete(c.logins, p.accountID)
		delete(c.loginAttempts, p.accountID)
		c.attachLogins()
		c.accountsRevision++
		text = fmt.Sprintf("Removed %s from the account catalog.", p.label)
	}
	c.mu.Unlock()
	c.broadcast()
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: text}, Connect: connect})
}

func (c *Core) AccountConnectAttempt(_ context.Context, _ string, body json.RawMessage, form string, cancel bool) (json.RawMessage, error) {
	var req studio.AccountConnectAttemptRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Provider == "" || req.AttemptID == "" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "Invalid connect attempt request."}
	}
	c.mu.Lock()
	if form != c.form {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	if !c.person || c.changes != "all" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session with changes enabled can inspect or cancel account connect."}
	}
	att, ok := c.connectAttempts[req.AttemptID]
	if !ok || att.connect.Provider != req.Provider {
		c.mu.Unlock()
		return refused("refused", "No such sign-in attempt.", false)
	}
	var res *studio.Result
	if cancel && (att.connect.State == "waiting" || att.connect.State == "running") {
		att.connect.State = "cancelled"
		att.connect.Reason = "cancelled"
		att.connect.AuthorizationURL = ""
		att.connect.SignInURL = ""
		res = &studio.Result{Outcome: "done", Text: "Cancelled provider sign-in for " + att.label + "."}
	} else if att.connect.State == "connected" {
		res = &studio.Result{Outcome: "done", Text: "Connected " + att.label + "."}
	}
	cp := *att.connect
	c.mu.Unlock()
	return reply(studio.ChangeReply{Connect: &cp, Result: res})
}

func (c *Core) SetConnectProviders(providers []string) {
	c.mu.Lock()
	c.connectProviders = slices.Clone(providers)
	c.accountsRevision++
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) SetEmptyAccounts() {
	c.mu.Lock()
	c.accounts = nil
	c.accountsRevision++
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) FailConnect(attemptID, reason string) error {
	c.mu.Lock()
	att, ok := c.connectAttempts[attemptID]
	if !ok {
		c.mu.Unlock()
		return errors.New("no such connect attempt")
	}
	att.connect.State = "failed"
	att.connect.Reason = reason
	att.connect.AuthorizationURL = ""
	att.connect.SignInURL = ""
	c.mu.Unlock()
	c.broadcast()
	return nil
}

func (c *Core) CompleteConnect(attemptID string) error {
	c.mu.Lock()
	att, ok := c.connectAttempts[attemptID]
	if !ok {
		c.mu.Unlock()
		return errors.New("no such connect attempt")
	}
	now := c.now().UTC().Truncate(time.Second)
	c.nextAccountID++
	newID := "acct-" + strconv.Itoa(c.nextAccountID)
	att.connect.State = "connected"
	att.connect.AccountID = newID
	att.connect.ConnectedAccountID = newID
	att.connect.AuthorizationURL = ""
	att.connect.SignInURL = ""
	c.accounts = append(c.accounts, studio.Account{
		ID:           newID,
		Label:        att.label,
		Provider:     att.connect.Provider,
		ProviderName: connectProviderDisplayName(att.connect.Provider),
		State:        "not_reported",
		Freshness:    "fresh",
		ObservedAt:   at(now),
		Windows:      []studio.Window{},
		Loops:        []string{},
		CanReauth:    true,
	})
	c.accountsRevision++
	c.mu.Unlock()
	c.broadcast()
	return nil
}

func connectProviderDisplayName(provider string) string {
	switch provider {
	case "claude-code":
		return "Claude Code"
	case "codex":
		return "Codex"
	default:
		return provider
	}
}

func (c *Core) AccountReauthAttempt(_ context.Context, _ string, body json.RawMessage, form string, cancel bool) (json.RawMessage, error) {
	var req studio.AccountReauthAttemptRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Account == "" || req.AttemptID == "" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "Invalid re-auth attempt request."}
	}
	c.mu.Lock()
	if form != c.form {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	if !c.person || c.changes == "remote" || c.changes == "off" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session can inspect or cancel account sign-in."}
	}
	idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
	if idx < 0 {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
	}
	att, ok := c.reauthAttempts[req.AttemptID]
	if !ok || att.AccountID != req.Account {
		c.mu.Unlock()
		return refused("refused", "No such sign-in attempt.", false)
	}
	var res *studio.Result
	if cancel && (att.State == "waiting" || att.State == "running") {
		att.State = "cancelled"
		att.Reason = "Cancelled by a person."
		att.AuthorizationURL = ""
		att.SignInURL = ""
		res = &studio.Result{Outcome: "done", Text: "Cancelled provider sign-in for " + c.accounts[idx].Label + "."}
	} else if att.State == "completed" {
		res = &studio.Result{Outcome: "done", Text: "Signed in to " + c.accounts[idx].Label + "."}
	}
	cp := *att
	c.mu.Unlock()
	return reply(studio.ChangeReply{Connect: &cp, Result: res})
}

func (c *Core) RefreshAccount(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	var req studio.AccountRefreshRequest
	if err := json.Unmarshal(body, &req); err != nil || req.Account == "" {
		return nil, &Refusal{Status: http.StatusBadRequest, Text: "Invalid account refresh request."}
	}
	c.mu.Lock()
	if form != c.form {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "The form value does not belong to this session."}
	}
	if !c.person || c.changes != "all" {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session can refresh account quota."}
	}
	idx := slices.IndexFunc(c.accounts, func(a studio.Account) bool { return a.ID == req.Account })
	if idx < 0 {
		c.mu.Unlock()
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such account."}
	}
	now := c.now().UTC().Truncate(time.Second)
	c.accounts[idx].ObservedAt = at(now)
	c.accounts[idx].Freshness = "fresh"
	c.accounts[idx].FailedRefreshAt = nil
	c.accounts[idx].FailedRefreshText = ""
	label := c.accounts[idx].Label
	c.mu.Unlock()
	c.broadcast()
	return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: "Refreshed usage reading for " + label + "."}})
}

func joinNames(names []string) string {
	out := ""
	for i, n := range names {
		if i > 0 {
			out += ", "
		}
		out += n
	}
	return out
}

func (c *Core) FailReauth(attemptID, reason string) error {
	c.mu.Lock()
	att, ok := c.reauthAttempts[attemptID]
	if !ok {
		c.mu.Unlock()
		return errors.New("no such reauth attempt")
	}
	att.State = "failed"
	att.Reason = reason
	att.AuthorizationURL = ""
	att.SignInURL = ""
	c.mu.Unlock()
	c.broadcast()
	return nil
}

func (c *Core) CompleteReauth(attemptID string) error {
	c.mu.Lock()
	att, ok := c.reauthAttempts[attemptID]
	if !ok {
		c.mu.Unlock()
		return errors.New("no such reauth attempt")
	}
	att.State = "completed"
	att.ConnectedAccountID = att.AccountID
	att.AuthorizationURL = ""
	att.SignInURL = ""
	now := c.now().UTC().Truncate(time.Second)
	for i := range c.accounts {
		if c.accounts[i].ID == att.AccountID {
			c.accounts[i].FailedRefreshAt = nil
			c.accounts[i].FailedRefreshText = ""
			c.accounts[i].Freshness = "fresh"
			c.accounts[i].ObservedAt = at(now)
		}
	}
	c.mu.Unlock()
	c.broadcast()
	return nil
}

func (c *Core) SetChanges(mode string) {
	c.mu.Lock()
	c.changes = mode
	c.mu.Unlock()
}

func (c *Core) SetPerson(person bool) {
	c.mu.Lock()
	c.person = person
	c.mu.Unlock()
}

func (c *Core) UnreadLanes(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.loopIndex(key)
	if i < 0 {
		return errors.New("no such loop")
	}
	c.loops[i].Lanes = studio.LanesPart{Availability: "unavailable", Usage: "not_reported", Items: []studio.Lane{}}
	return nil
}

func (c *Core) Touch(key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.loopIndex(key) < 0 {
		return errors.New("no such loop")
	}
	c.revisions[key]++
	return nil
}

func (c *Core) SetParentModel(key, model string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := c.loopIndex(key)
	if i < 0 {
		return errors.New("no such loop")
	}
	c.loops[i].Model = model
	return nil
}

func (c *Core) Advance() {
	c.mu.Lock()
	for i := range c.accounts {
		for j := range c.accounts[i].Windows {
			w := &c.accounts[i].Windows[j]
			if w.UsedPercent != nil && w.Burn != nil && w.Burn.State == "projected" {
				next := min(100, *w.UsedPercent+*w.Burn.PercentPerHour/2)
				w.UsedPercent = &next
			}
		}
		if c.accounts[i].ObservedAt != nil {
			c.accounts[i].ObservedAt = at(c.now().UTC().Truncate(time.Second))
		}
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) markDefaultLogin(id string) {
	for i := range c.accounts {
		c.accounts[i].DefaultLogin = id != "" && c.accounts[i].ID == id
		c.accounts[i].DefaultLoginReadingsDisagree = false
	}
}

func (c *Core) SetDefaultLoginHeld(at *time.Time) {
	c.mu.Lock()
	for i := range c.accounts {
		if c.accounts[i].DefaultLogin {
			c.accounts[i].DefaultLoginHeldAt = at
		}
	}
	c.mu.Unlock()
}

func (c *Core) SetDefaultLoginReadingsDisagree(disagree bool) {
	c.mu.Lock()
	for i := range c.accounts {
		c.accounts[i].DefaultLoginReadingsDisagree = disagree && c.accounts[i].DefaultLogin
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) SetBuild(build, installed string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.build = build
	for i := range c.loops {
		if c.loops[i].BuildFreshness == nil {
			continue
		}
		f := &studio.BuildFreshness{State: "fresh", Text: "Current build", Running: build, Installed: build}
		if installed != "" && installed != build {
			f = &studio.BuildFreshness{State: "stale", Text: "Restart needed", Detail: "The installed build differs from the running one.", Running: build, Installed: installed}
		}
		c.loops[i].BuildFreshness = f
	}
}

func (c *Core) SetDefaultLoginMarked(id string) {
	c.mu.Lock()
	c.markDefaultLogin(id)
	c.mu.Unlock()
}

func (c *Core) SameTitles() {
	c.mu.Lock()
	for i := range c.loops {
		if c.loops[i].Key == "k-api" {
			c.loops[i].Lanes.Items = append(c.loops[i].Lanes.Items,
				studio.Lane{Number: 7, State: "failed", Phrase: "Failed", Title: "docs page", Reason: "Its conversation reported an error at the loop's last check."},
				studio.Lane{Number: 8, State: "working", Phrase: "Working", Title: "docs page"})
		}
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) LongNames() {
	c.mu.Lock()
	now := c.now()
	c.loops = append(c.loops, studio.Loop{
		Key: "k-onboarding", Name: "Customer onboarding documentation refresh", InternalName: "example-onboarding-refresh", Project: "example-onboarding", NameSource: "display_name",
		State: "supervising", Phrase: "Supervising", Reason: "Checked and working.",
		Provider: "claude-code", ProviderName: "Claude Code", Model: "claude-sonnet-5-5", CheckedAt: at(now.Add(-5 * time.Minute)), Supervisor: "answering",
		Can: []string{"pause", "stop"}, RouteMode: "standard", RouteCan: []string{"own"}, Sends: &studio.Sends{Used: 18, Max: 200}, Account: "claude-a",
		Lanes: studio.LanesPart{Availability: "available", Usage: "not_reported", Items: []studio.Lane{
			{Number: 1, State: "working", Phrase: "Working", Title: "rewrite the account settings walkthrough"},
		}},
	})
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) Empty() {
	c.mu.Lock()
	c.accounts = []studio.Account{}
	c.loops = []studio.Loop{}
	c.needs = []studio.Need{}
	c.approvals = nil
	c.lanes = map[string][]fixtureLane{}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) SetDefaultLoginMissing(missing bool) {
	c.mu.Lock()
	c.defaultLoginMissing = missing
	c.mu.Unlock()
}

func (c *Core) SetDefaultLoginOutsideSet(outside bool) {
	c.mu.Lock()
	c.defaultLoginOutside = outside
	c.mu.Unlock()
}

func (c *Core) switchingPart() *studio.Switching {
	if c.defaultLoginOutside && !c.switching {
		return &studio.Switching{Provider: "claude-code", ProviderName: "Claude Code", Accounts: intPtr(2), Text: "Off · 1 step left: add example-default to the router's set"}
	}
	if c.defaultLoginMissing && !c.switching {
		return &studio.Switching{Provider: "claude-code", ProviderName: "Claude Code", Accounts: intPtr(2), Text: "Off · 1 step left: name the default login"}
	}
	if c.switching {
		return &studio.Switching{Provider: "claude-code", ProviderName: "Claude Code", Accounts: intPtr(2), On: true, Available: true, Text: "On for Claude Code sessions in the example directory. Order: claude-a, claude-b."}
	}
	if !c.routerService {
		return &studio.Switching{Provider: "claude-code", ProviderName: "Claude Code", Accounts: intPtr(2), Text: "Off. Ready to turn on for the example directory, order claude-a, claude-b. Turning it on also installs the router service."}
	}
	return &studio.Switching{Provider: "claude-code", ProviderName: "Claude Code", Accounts: intPtr(2), Available: true, Text: "Off. Ready to turn on for the example directory, order claude-a, claude-b."}
}

func personOnlyAccountAction(action string) bool {
	switch action {
	case "refresh_quota", "reauth", "review_selection", "use_current_program", "keep_usage_updated", "check_sign_in":
		return true
	}
	return false
}

func (c *Core) hasActiveReauthLocked(accountID string) bool {
	for _, att := range c.reauthAttempts {
		if att.AccountID == accountID && (att.State == "waiting" || att.State == "pending" || att.State == "running") {
			return true
		}
	}
	return false
}

func (c *Core) SetRemoveRegistryIncomplete(incomplete bool) {
	c.mu.Lock()
	c.removeRegistryIncomplete = incomplete
	c.mu.Unlock()
}

func (c *Core) SetRemoveGuard(reason string) {
	c.mu.Lock()
	c.removeGuardReason = reason
	c.mu.Unlock()
}

func fixtureProviderUse() []studio.ProviderUse {
	return []studio.ProviderUse{
		{Provider: "claude-code", Switch: "studio", ProviderName: "Claude Code", InUse: []string{"acct-1"}, InUseBasis: "loops", Next: "acct-2", NextState: "account", NextBasis: "order", Text: "In use: claude-a. Next in order: claude-b."},
		{Provider: "codex", Switch: "cli_only", ProviderName: "Codex", InUse: []string{}, InUseBasis: "unknown", NextState: "unknown", Unknown: []studio.UnknownLoop{
			{Loop: "nightly-report", Reason: "no_entry", Label: "no saved account", Detail: "What was observed matches no saved account."},
			{Loop: "usage-reader", Reason: "no_entry", Label: "no saved account", Detail: "What was observed matches no saved account."},
			{Loop: "docs-page", Reason: "bb_unreachable", Label: "BB not read", Detail: "bb could not be run, or did not report exactly one machine, so BB's settings were not read."},
		}, Text: "In use: unknown (no saved account: 2 loops; BB not read: 1 loop). Next: unknown."},
		{Provider: "antigravity", Switch: "none", ProviderName: "Antigravity", InUse: []string{}, InUseBasis: "unknown", NextState: "unknown", NoLoops: true, Text: "In use: no loop runs on it. Next: unknown."},
		{Provider: "cursor", Switch: "none", ProviderName: "Grok Build", InUse: []string{}, InUseBasis: "unknown", NextState: "unknown", NoLoops: true, Text: "In use: no loop runs on it. Next: unknown."},
	}
}
