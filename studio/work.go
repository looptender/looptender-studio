package studio

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	workOrganizeKey = regexp.MustCompile(`^bb-[0-9a-f]{24}$`)
	workLoopKey     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	workLaneID      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
)

var workFilters = []struct{ key, label string }{
	{"", "All"},
	{"needs", "Needs you"},
	{"running", "Running"},
	{"settled", "Settled"},
	{"earlier", "Earlier lanes"},
	{"retired", "Retired"},
}

var harnessNames = map[string]string{
	"claude-code": "Claude Code",
	"codex":       "Codex",
	"bb":          "BB",
	"antigravity": "Antigravity",
	"cursor":      "Grok Build",
	"grok-build":  "Grok Build",
}

var outcomeChips = map[string]string{
	"complete":   "info",
	"waiting":    "attn",
	"unfinished": "",
	"superseded": "",
}

type workQuery struct {
	loop   string
	lane   string
	filter string
	report bool
}

type WorkView struct {
	All         bool
	Supported   bool
	Error       string
	Partial     *Note
	Counts      string
	Filters     []FilterView
	Groups      []WorkGroup
	QuietAfter  string
	Rows        []WorkCoordinatorRow
	Empty       string
	Unlisted    int
	Coordinator *WorkCoordinatorDetail
	Lane        *WorkLaneDetail
}

type WorkGroup struct {
	Group string
	Label string
	Count int
	Rows  []WorkCoordinatorRow
}

type FilterView struct {
	Label   string
	Count   int
	Href    string
	Current bool
}

type WorkCoordinatorRow struct {
	OrderKey  string
	Needs     bool
	Approvals int
	Key       string
	Name      string
	Tip       string
	Href      string
	Sub       string
	State     Cell
	Route     []string
	Usage     Cell
	Last      Cell
	Quiet     bool
	Selected  bool
	HoldNote  *HoldNote
	Lanes     []WorkLaneRow
	Omitted   int
}

type WorkLaneRow struct {
	OrderKey string
	HideKey  string
	Cleanup  string
	ID       string
	Name     string
	Sub      string
	Href     string
	State    Cell
	Report   Cell
	Last     Cell
	Detail   string
	Quiet    bool
	Selected bool
}

type WorkCoordinatorDetail struct {
	Key          string
	Name         string
	InternalName string
	Sub          string
	State        Cell
	Reason       string
	NoteAge      string
	HoldNote     *HoldNote
	UnknownError *UnknownErrorView
	CarryOn      *CarryOnView
	Reviews      int
	Route        []string
	Facts        []Cell
	Close        string
	Actions      []ActionView
	IgnoreAction *ActionView
	Session      *SessionView
}

type WorkLaneDetail struct {
	LoopKey      string
	LoopName     string
	LaneID       string
	Name         string
	Native       bool
	Harness      string
	HarnessName  string
	State        Cell
	Reason       string
	Facts        []Cell
	Brief        *BriefView
	BriefError   string
	ReportFailed bool
	Turns        []TurnLine
	ReportHref   string
	ReportOpen   bool
	Report       *ReportView
	PullText     string
	Transcript   string
	NoTranscript bool
	LogUnread    bool
	Session      *LaneSessionView
	Checkpoint   *LaneCheckpointView
	Close        string
	LoopHref     string
}

type LaneSessionView struct {
	ID      string
	Where   string
	Command string
	Note    string
}

var sessionHomeWords = map[string]string{
	"default":     "Saved in the provider's default folder.",
	"route":       "Saved in the folder the lane's route sets.",
	"environment": "Saved in the folder set when the lane was started.",
}

func laneSession(ln WorkLane) *LaneSessionView {
	if ln.SessionID == "" {
		return nil
	}
	v := &LaneSessionView{ID: ln.SessionID, Where: sessionHomeWords[ln.SessionHome]}
	if r := ln.Resume; r != nil && r.Command != "" {
		v.Command, v.Note = r.Command, r.Note
		if r.Note != "" {
			v.Where = ""
		}
	}
	return v
}

type LaneCheckpointView struct {
	AtTurnBoundary    bool
	BoundaryReason    string
	BoundaryLabel     string
	BoundaryText      string
	SuggestCheckpoint bool
	SuggestReason     string
	ReserveStatus     string
	ReservePercent    int
	LastCheckpointID  string
	LastCheckpointAge string
}

type BriefView struct {
	File string
	Meta string
}

type TurnLine struct {
	Text  string
	Chip  *Cell
	After string
	Age   string
}

type ReportView struct {
	Text   string
	Meta   string
	Failed *FailedRead
	Close  string
}

func parseWorkQuery(values url.Values) workQuery {
	q := workQuery{}
	if k := values.Get("loop"); workLoopKey.MatchString(k) {
		q.loop = k
	}
	if id := values.Get("lane"); q.loop != "" && workLaneID.MatchString(id) {
		q.lane = id
	}
	for _, f := range workFilters {
		if values.Get("filter") == f.key {
			q.filter = f.key
		}
	}
	q.report = q.lane != "" && values.Get("report") == "1"
	return q
}

func workHref(filter, loop, lane string, report bool) string {
	v := url.Values{}
	if filter != "" {
		v.Set("filter", filter)
	}
	if loop != "" {
		v.Set("loop", loop)
	}
	if lane != "" {
		v.Set("lane", lane)
	}
	if report {
		v.Set("report", "1")
	}
	if len(v) == 0 {
		return "work"
	}
	return "work?" + v.Encode()
}

func harnessName(h string) string {
	if n, ok := harnessNames[h]; ok {
		return n
	}
	return h
}

func laneHarness(l WorkLane) string {
	if l.Kind == "bb" {
		return "BB thread"
	}
	return harnessName(l.Harness) + " headless"
}

func workLaneClass(l WorkLane) string {
	switch l.State {
	case "running", "working":
		return "work"
	case "settled":
		return "done"
	case "error", "unknown", "failed":
		return "warn"
	}
	return "calm"
}

func workLanePhrase(l WorkLane) string {
	if l.State == "error" && l.ErrorClass != "" {
		return l.Phrase + " · " + words(l.ErrorClass)
	}
	return firstNonEmpty(l.Phrase, words(l.State))
}

func laneNeedsYou(l WorkLane) bool {
	switch l.State {
	case "error", "unknown", "no_handoff", "failed":
		return true
	}
	return false
}

func laneRunning(l WorkLane) bool {
	return l.State == "running" || l.State == "working"
}

func laneSettled(l WorkLane) bool {
	return l.State == "settled"
}

func staleLane(loop Loop, l WorkLane) bool {
	return l.Kind == "bb" && (l.Stale || loop.Lanes.Availability == "stale")
}

func laneMatches(filter string, loop Loop, l WorkLane) bool {
	if filter == "earlier" {
		return staleLane(loop, l)
	}
	if filter != "settled" && staleLane(loop, l) {
		return false
	}
	switch filter {
	case "retired":
		retired, _ := loopRetired(loop)
		return retired
	case "running":
		return laneRunning(l)
	case "needs":
		return laneNeedsYou(l)
	case "settled":
		return laneSettled(l)
	}
	return true
}

func loopMatches(filter string, l Loop, needs needsYou) bool {
	switch filter {
	case "running":
		return l.State == "supervising"
	case "needs":
		return needs.loop(l)
	case "settled", "earlier":
		return false
	case "retired":
		retired, _ := loopRetired(l)
		return retired
	}
	return true
}

func retiredQuiet(l Loop, it WorkItem) bool {
	if retired, _ := loopRetired(l); !retired {
		return false
	}
	for _, ln := range it.Lanes {
		if !staleLane(l, ln) && (laneRunning(ln) || laneNeedsYou(ln)) {
			return false
		}
	}
	return true
}

func reportCell(l WorkLane) Cell {
	switch {
	case l.State == "settled" && l.Outcome != "":
		return Cell{Value: l.Outcome, Class: "chip " + outcomeChips[l.Outcome]}
	case l.State == "no_handoff":
		return Cell{Value: "missing", Class: "chip"}
	}
	return muted
}

func laneLast(l WorkLane, now time.Time) Cell {
	switch {
	case l.LastAt != nil && l.LastBasis == "listed":
		return Cell{Value: "seen " + age(now, *l.LastAt)}
	case l.LastAt != nil:
		return Cell{Value: age(now, *l.LastAt)}
	case l.SettledAt != nil:
		return Cell{Value: age(now, *l.SettledAt)}
	case l.StartedAt != nil:
		return Cell{Value: age(now, *l.StartedAt)}
	}
	return muted
}

func buildWork(ctx context.Context, b Backend, snap Snapshot, readErr error, q workQuery, read keptReader) *WorkView {
	now := read.now
	v := &WorkView{}
	if readErr != nil {
		v.Error = readErr.Error()
		return v
	}
	if snap.Work == nil {
		v.Empty = "This Looptender does not list work yet."
		return v
	}
	v.Supported = true
	v.All = q.filter == ""
	if snap.Work.QuietAfterSeconds > 0 {
		v.QuietAfter = duration(time.Duration(snap.Work.QuietAfterSeconds) * time.Second)
	}
	notes := &noteSet{next: 1000}
	if snap.Work.Availability != "available" {
		v.Partial = notes.note("Some lane records could not be read; lanes may be missing.")
	}
	needs := needsOf(snap)
	loops := needs.loops
	order := make([]WorkItem, 0, len(snap.Work.Items))
	for _, it := range snap.Work.Items {
		if _, ok := loops[it.Loop]; ok {
			order = append(order, it)
		}
	}
	counts := map[string]int{}
	coordinators, lanes := 0, 0
	for _, it := range order {
		l := loops[it.Loop]
		quiet := retiredQuiet(l, it)
		if !quiet {
			coordinators++
			counts[""]++
		}
		for _, f := range workFilters[1:] {
			if loopMatches(f.key, l, needs) {
				counts[f.key]++
			}
		}
		for _, ln := range it.Lanes {
			if staleLane(l, ln) {
				counts["earlier"]++
				lanes++
				continue
			}
			if !quiet {
				lanes++
				counts[""]++
			}
			for _, f := range workFilters[1:] {
				if laneMatches(f.key, l, ln) {
					counts[f.key]++
				}
			}
		}
	}
	v.Unlisted = needs.unlisted()
	counts["needs"] += v.Unlisted
	v.Counts = joinNonEmpty(" · ", plural(coordinators, "coordinator"), lanesText(lanes, counts["earlier"]), needsText(counts["needs"]))
	for _, f := range workFilters {
		if (f.key == "earlier" || f.key == "retired") && counts[f.key] == 0 && q.filter != f.key {
			continue
		}
		v.Filters = append(v.Filters, FilterView{Label: f.label, Count: counts[f.key], Href: workHref(f.key, "", "", false), Current: f.key == q.filter})
	}
	holdNotes := needHoldNotes(snap.NeedsYou)
	for _, it := range order {
		l := loops[it.Loop]
		if q.filter == "" && q.loop != l.Key && retiredQuiet(l, it) {
			continue
		}
		row := coordinatorRow(l, it, q, now)
		row.HoldNote = holdNotes[l.Key]
		row.Needs = needs.loop(l)
		row.Approvals = needs.approvals[l.Key]
		subs := laneSubs(it.Lanes, now)
		keys := make(map[string]int)
		for _, ln := range it.Lanes {
			if ln.Kind == "bb" {
				keys[ln.OrganizeKey]++
			}
		}
		for _, ln := range it.Lanes {
			if !laneMatches(q.filter, l, ln) {
				continue
			}
			lr := laneRow(l.Key, ln, q, now)
			if ln.Kind == "bb" && keys[ln.OrganizeKey] > 1 {
				lr.OrderKey = ""
			}
			lr.Sub = subs[ln.ID]
			row.Lanes = append(row.Lanes, lr)
		}
		row.Omitted = it.Omitted
		if len(row.Lanes) == 0 && !loopMatches(q.filter, l, needs) {
			continue
		}
		v.Rows = append(v.Rows, row)
		if n := len(v.Groups); n == 0 || v.Groups[n-1].Group != it.Group || v.Groups[n-1].Label != it.GroupLabel {
			v.Groups = append(v.Groups, WorkGroup{Group: it.Group, Label: it.GroupLabel})
		}
		g := &v.Groups[len(v.Groups)-1]
		g.Rows = append(g.Rows, row)
		g.Count++
		if q.loop != l.Key {
			continue
		}
		if q.lane == "" {
			v.Coordinator = coordinatorDetail(l, needNoteAges(snap.NeedsYou, now)[l.Key], q, now)
			v.Coordinator.HoldNote = holdNotes[l.Key]
			v.Coordinator.Reviews = needs.approvals[l.Key]
			v.Coordinator.Session = loopSession(ctx, b, l)
			continue
		}
		for _, ln := range it.Lanes {
			if ln.ID == q.lane {
				v.Lane = laneDetail(ctx, b, l, ln, q, read)
			}
		}
	}
	if wb, ok := b.(WorkBackend); ok && q.lane != "" && v.Lane == nil {
		if _, kept := read.kept.get("report " + q.loop + " " + q.lane); kept {
			if _, err := wb.WorkLane(ctx, q.loop, q.lane); answers(err, noSuchLane) {
				read.kept.drop("report", q.loop+" "+q.lane)
			}
		}
	}
	if len(v.Rows) == 0 {
		v.Empty = "Nothing here."
		if q.filter == "" {
			v.Empty = "No coordinators yet."
		}
	}
	return v
}

func lanesText(n, earlier int) string {
	if earlier == 0 {
		return plural(n, "lane")
	}
	return plural(n, "lane") + " (" + strconv.Itoa(earlier) + " earlier)"
}

func needsText(n int) string {
	if n == 0 {
		return ""
	}
	if n == 1 {
		return "1 needs you"
	}
	return strconv.Itoa(n) + " need you"
}

func distinctSub(harness, distinct string) string {
	if distinct == "" || distinct == harness {
		return harness
	}
	return strings.Join(nonEmpty(harness, distinct), " · ")
}

func twinTip(l Loop) string {
	if !l.Twin {
		return ""
	}
	return "Loop name: " + l.InternalName
}

func coordinatorRoute(l Loop) []string {
	return nonEmpty(l.Account, firstNonEmpty(l.Model, l.ProviderName, harnessName(l.Provider)))
}

func coordinatorRow(l Loop, it WorkItem, q workQuery, now time.Time) WorkCoordinatorRow {
	row := WorkCoordinatorRow{
		OrderKey: workToken("group", it.Group, it.GroupLabel, l.Key),
		Key:      l.Key,
		Name:     l.Name,
		Href:     workHref(q.filter, l.Key, "", false),
		Sub:      distinctSub(firstNonEmpty(l.ProviderName, harnessName(l.Provider)), l.Distinct),
		Tip:      twinTip(l),
		State:    Cell{Value: firstNonEmpty(l.Phrase, words(l.State)), Class: stateClass(stateGroups, l.State)},
		Route:    coordinatorRoute(l),
		Usage:    muted,
		Last:     muted,
		Selected: q.loop == l.Key && q.lane == "",
	}
	if l.Sends != nil {
		row.Usage = Cell{Value: "wakes " + strconv.Itoa(l.Sends.Used) + "/" + strconv.Itoa(l.Sends.Max)}
	}
	switch {
	case it.LastActiveAt != nil:
		row.Last = Cell{Value: age(now, *it.LastActiveAt)}
	case it.Group == "" && l.CheckedAt != nil:
		row.Last = Cell{Value: age(now, *l.CheckedAt)}
	}
	row.Quiet = it.Quiet
	return row
}

func workToken(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

func lanePreference(loop string, l WorkLane) string {
	if l.Kind == "bb" && workOrganizeKey.MatchString(l.OrganizeKey) {
		return workToken("bb", loop, l.OrganizeKey)
	}
	if l.Kind == "native" && workLaneID.MatchString(l.ID) {
		return workToken("native", loop, l.ID, workMoment(l.StartedAt))
	}
	return ""
}

func workMoment(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func laneCleanup(l WorkLane) string {
	if l.Outcome == "waiting" {
		return ""
	}
	switch l.State {
	case "failed", "error":
		return "failed"
	case "settled":
		return "settled"
	}
	return ""
}

func laneRow(loop string, l WorkLane, q workQuery, now time.Time) WorkLaneRow {
	return WorkLaneRow{
		OrderKey: lanePreference(loop, l),
		Cleanup:  laneCleanup(l),
		HideKey:  workToken("state", l.State, l.Outcome, l.ErrorClass, workMoment(l.SettledAt)),
		ID:       l.ID,
		Name:     l.Name,
		Href:     workHref(q.filter, loop, l.ID, false),
		State:    Cell{Value: workLaneLabel(l), Class: workLaneClass(l)},
		Report:   reportCell(l),
		Last:     laneLast(l, now),
		Detail:   l.Reason,
		Quiet:    l.Quiet && (l.Stale || !laneNeedsYou(l)),
		Selected: q.loop == loop && q.lane == l.ID,
	}
}

func workLaneLabel(l WorkLane) string {
	if l.Kind == "bb" && l.State == "failed" {
		return "Failed"
	}
	return workLanePhrase(l)
}

func coordinatorDetail(l Loop, noteAge string, q workQuery, now time.Time) *WorkCoordinatorDetail {
	d := &WorkCoordinatorDetail{
		Key:          l.Key,
		Name:         l.Name,
		InternalName: l.InternalName,
		Sub:          firstNonEmpty(l.ProviderName, harnessName(l.Provider)),
		State:        Cell{Value: firstNonEmpty(l.Phrase, words(l.State)), Class: stateClass(stateGroups, l.State)},
		Reason:       l.Reason,
		NoteAge:      noteAge,
		UnknownError: buildUnknownError(l),
		CarryOn:      buildCarryOn(l),
		Route:        coordinatorRoute(l),
		Close:        workHref(q.filter, "", "", false),
		Actions:      actionsBesideTheQuestion(l),
		IgnoreAction: loopIgnoreAction(l),
	}
	checked := dash
	if l.CheckedAt != nil {
		checked = age(now, *l.CheckedAt) + " ago"
	}
	wakes := dash
	if l.Sends != nil {
		wakes = strconv.Itoa(l.Sends.Used) + " of " + strconv.Itoa(l.Sends.Max)
	}
	d.Facts = []Cell{{Label: "Checked", Value: checked}, {Label: "Wakes", Value: wakes}}
	return d
}

func laneDetail(ctx context.Context, b Backend, l Loop, ln WorkLane, q workQuery, read keptReader) *WorkLaneDetail {
	now := read.now
	d := &WorkLaneDetail{
		LoopKey:     l.Key,
		LoopName:    l.Name,
		LaneID:      ln.ID,
		Name:        ln.Name,
		Native:      ln.Kind == "native",
		Harness:     laneHarness(ln),
		HarnessName: harnessName(ln.Harness),
		State:       Cell{Value: workLaneLabel(ln), Class: workLaneClass(ln)},
		Reason:      ln.Reason,
		Close:       workHref(q.filter, "", "", false),
		LoopHref:    workHref(q.filter, l.Key, "", false),
	}
	started := dash
	if ln.StartedAt != nil {
		started = age(now, *ln.StartedAt) + " ago"
	}
	d.Facts = []Cell{
		{Label: "Harness", Value: d.Harness},
		{Label: "Started", Value: started},
		{Label: "Usage", Value: dash},
	}
	if ln.LastBasis == "listed" && ln.LastAt != nil {
		d.Facts[1] = Cell{Label: "Listed", Value: age(now, *ln.LastAt) + " ago"}
	}
	if !d.Native {
		d.Transcript = "Its brief, reports and transcript stay in BB."
		return d
	}
	d.Transcript = "Supervision only · open in " + d.HarnessName + " (native IDE / CLI) for code editing or terminal."
	d.PullText = "Not looked up yet."
	if ln.StartedAt != nil {
		d.Turns = append(d.Turns, TurnLine{Text: "Started in its own worktree", Age: age(now, *ln.StartedAt)})
	}
	if ln.SettledAt != nil {
		d.Turns = append([]TurnLine{settledLine(ln, now)}, d.Turns...)
	}
	wb, ok := b.(WorkBackend)
	if !ok {
		d.BriefError = "This Looptender does not serve lane documents."
		return d
	}
	var doc LaneDoc
	if err := decodeInto(&doc)(wb.WorkLane(ctx, l.Key, ln.ID)); answers(err, noSuchLane) {
		return d.withoutLane(read.kept)
	} else if err != nil {
		d.BriefError = "The lane record could not be read."
		return d
	}
	d.Brief = briefView(doc.Brief)
	d.NoTranscript = doc.Transcript.State == "missing"
	d.LogUnread = doc.Transcript.State == "unreadable"
	d.Session = laneSession(doc.Lane)
	if d.LogUnread {
		doc.Checkpoint = withoutTurnBoundary(doc.Checkpoint)
	}
	if doc.Checkpoint != nil {
		d.Checkpoint = checkpointView(doc.Checkpoint, now)
	}
	d.ReportFailed = doc.Report.State == "unreadable"
	if doc.Report.State == "available" {
		d.ReportHref = workHref(q.filter, l.Key, ln.ID, true)
	}
	if doc.Report.State == "missing" {
		read.kept.drop("report", l.Key+" "+ln.ID)
	} else if q.report {
		raw, err := wb.WorkReport(ctx, l.Key, ln.ID)
		if answers(err, noSuchLane) {
			return d.withoutLane(read.kept)
		}
		if answers(err, noReportYet) && !d.ReportFailed {
			read.kept.drop("report", l.Key+" "+ln.ID)
			d.ReportHref = ""
			return d
		}
		d.ReportOpen = true
		d.Report = reportView(read, raw, err, l.Key+" "+ln.ID, workHref(q.filter, l.Key, ln.ID, false))
	}
	return d
}

func (d *WorkLaneDetail) withoutLane(kept *keptReads) *WorkLaneDetail {
	kept.drop("report", d.LoopKey+" "+d.LaneID)
	d.Brief, d.Session, d.Checkpoint = nil, nil, nil
	d.NoTranscript, d.ReportHref, d.ReportFailed = true, "", false
	d.BriefError = "Looptender has no record of this lane now."
	return d
}

func settledLine(ln WorkLane, now time.Time) TurnLine {
	t := TurnLine{Text: "Turn 1 ended", Age: age(now, *ln.SettledAt)}
	switch {
	case ln.State == "settled" && ln.Outcome != "":
		c := reportCell(ln)
		t.Text += " · handoff"
		t.Chip = &c
	case ln.State == "no_handoff":
		t.Text += " · no handoff"
	case ln.State == "error":
		t.Text += " · error"
		if ln.ErrorClass != "" {
			t.Text += " (" + words(ln.ErrorClass) + ")"
		}
	}
	return t
}

func withoutTurnBoundary(meta *LaneCheckpointMeta) *LaneCheckpointMeta {
	var out LaneCheckpointMeta
	if meta != nil {
		out = *meta
	}
	out.AtTurnBoundary, out.BoundaryReason = false, "event_log_unreadable"
	return &out
}

func checkpointView(meta *LaneCheckpointMeta, now time.Time) *LaneCheckpointView {
	v := &LaneCheckpointView{
		AtTurnBoundary:    meta.AtTurnBoundary,
		BoundaryReason:    meta.BoundaryReason,
		BoundaryLabel:     checkpointBoundaryLabel(meta.AtTurnBoundary, meta.BoundaryReason),
		BoundaryText:      checkpointBoundaryText(meta.AtTurnBoundary, meta.BoundaryReason),
		SuggestCheckpoint: meta.SuggestCheckpoint,
		SuggestReason:     meta.SuggestReason,
		ReserveStatus:     meta.ReserveStatus,
		ReservePercent:    meta.ReservePercent,
		LastCheckpointID:  meta.LastCheckpointID,
	}
	if meta.LastCheckpointAt != nil {
		v.LastCheckpointAge = age(now, *meta.LastCheckpointAt)
	}
	return v
}

func checkpointBoundaryLabel(clean bool, reason string) string {
	if clean {
		return "Turn boundary ready"
	}
	switch reason {
	case "mid_turn", "mid_tool_call":
		return "Turn in flight"
	case "pending_request":
		return "Request waiting"
	case "declined_lane":
		return "Handoff unavailable"
	case "unknown_state":
		return "State unknown"
	case "event_log_unreadable":
		return "Turn boundary unknown"
	default:
		return "Not at turn boundary"
	}
}

func checkpointBoundaryText(clean bool, reason string) string {
	if clean {
		return "At a clean turn boundary."
	}
	switch reason {
	case "mid_turn":
		return "A turn is in flight. Wait for the current turn to finish before checkpointing."
	case "mid_tool_call":
		return "A tool call is in progress. Wait for the current turn to finish before checkpointing."
	case "pending_request":
		return "A permission or question request is waiting. Resolve it before checkpointing."
	case "unknown_state":
		return "Lane state is unknown. Checkpoint is unavailable until the lane state is known."
	case "declined_lane":
		return "This lane ended with a provider refusal or account restriction and cannot be handed off."
	case "event_log_unreadable":
		return "The lane event log could not be read."
	default:
		return "Checkpoint is available only at a clean turn boundary."
	}
}

func briefView(f LaneFile) *BriefView {
	switch f.State {
	case "available":
		meta := "copied at start"
		if f.Digest != "" {
			meta += " · " + shortDigest(f.Digest)
		}
		return &BriefView{File: f.File, Meta: meta}
	case "missing":
		return &BriefView{File: f.File, Meta: "not found"}
	}
	if f.Bytes > 0 {
		return &BriefView{File: f.File, Meta: "too large to read"}
	}
	return &BriefView{File: f.File, Meta: "could not be read"}
}

func shortDigest(d string) string {
	algo, hex, ok := strings.Cut(d, ":")
	if !ok || len(hex) < 8 {
		return d
	}
	return algo + " " + hex[:8] + "…"
}

func reportView(read keptReader, raw json.RawMessage, err error, lane, close string) *ReportView {
	r := &ReportView{Close: close}
	rep, failed := readKept(read, "report", lane, raw, err,
		func(d LaneReport) bool { return d.File != "" },
		func(d LaneReport) bool { return d.Text != "" })
	r.Failed = failed.withoutDetail()
	if failed != nil && failed.LastRead == "" {
		return r
	}
	r.Text = rep.Text
	r.Meta = rep.File + " · " + plural(int(rep.Bytes), "byte") + " · read-only"
	if rep.Truncated {
		r.Meta += " · first " + strconv.Itoa(len(rep.Text)) + " bytes shown"
	}
	return r
}

func laneNameKey(name string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.NewReplacer("-", " ", "_", " ").Replace(name))), " ")
}

func laneSubs(lanes []WorkLane, now time.Time) map[string]string {
	byName := map[string][]WorkLane{}
	for _, l := range lanes {
		byName[laneNameKey(l.Name)] = append(byName[laneNameKey(l.Name)], l)
	}
	out := map[string]string{}
	for _, same := range byName {
		if len(same) < 2 {
			continue
		}
		harnesses := map[string]int{}
		for _, l := range same {
			harnesses[laneHarness(l)]++
		}
		for _, l := range same {
			sub := laneHarness(l)
			if harnesses[sub] > 1 {
				sub += " · " + laneTellApart(l, now)
			}
			out[l.ID] = sub
		}
	}
	return out
}

func laneTellApart(l WorkLane, now time.Time) string {
	if n, ok := strings.CutPrefix(l.ID, "bb-"); ok && l.Kind == "bb" {
		return "number " + n
	}
	if l.StartedAt != nil {
		return "started " + age(now, *l.StartedAt) + " ago"
	}
	return l.ID
}
