package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type Note struct {
	ID   string
	Text string
}

type noteSet struct{ next int }

func (n *noteSet) note(parts ...string) *Note {
	text := joinNonEmpty(" ", parts...)
	if text == "" {
		return nil
	}
	n.next++
	return &Note{ID: "note-" + strconv.Itoa(n.next), Text: text}
}

type Cell struct {
	Label string
	Name  string
	Tip   *Note
	Value string
	Class string
	Note  *Note
	Bar   *Bar
	Ended bool
	Age   string
}

type Bar struct {
	Width int
	Class string
}

type NeedView struct {
	Key              string
	Loop             string
	RawLoop          string
	Route            string
	Kind             string
	Label            string
	Class            string
	Age              string
	Reason           string
	ActionNote       string
	Approval         bool
	ToReview         bool
	ApprovalKind     string
	ApprovalSubkind  string
	ApprovalID       string
	Digest           string
	Principal        string
	Generation       uint64
	Grants           bool
	RequiresPresence bool
	Expires          string
	Actions          []ActionView
}

type ActionView struct {
	Action  string
	Label   string
	Loop    string
	Href    string
	Primary bool
}

type UsageCard struct {
	Label    string
	Provider string
	Age      string
	Windows  []UsageWindow
	Reading  bool
}

type UsageWindow struct {
	Label string
	Tip   *Note
	Value string
	Class string
	Ended bool
	Empty bool
	Bar   Bar
}

type AccountView struct {
	ID              string
	Label           string
	Provider        string
	RefreshWarning  string
	Use             string
	UseLabel        string
	Updating        string
	UpdatingNote    *Note
	Stale           bool
	NeedsReview     bool
	FixAction       string
	FixLabel        string
	FixTitle        string
	CanPauseUpdates bool
	CanReauth       bool
	NeedsReauth     bool
	DefaultLogin    bool
	DefaultHeld     string
	DefaultDisagree *Note
	Held            bool
	Login           string
	LoginState      string
	Shared          string
	Windows         []Cell
	Resets          Cell
	Burn            Cell
	RunsOut         Cell
	Loops           Cell
	Read            Cell
	ReservePercent  int
	RouteTag        string
	CanMoveUp       bool
	CanMoveDown     bool
	Selected        bool
}

type LaneView struct {
	Name     string
	Href     string
	WorkHref string
	Context  string
	State    Cell
	Burn     Cell
	Reason   string
}

type LoopLimitView struct {
	Label  string
	Phrase string
	Class  string
	Effect string
}

type BuildFreshnessView struct {
	Text      string
	Class     string
	Detail    string
	Running   string
	Installed string
	Switched  string
}

type AssignmentsView struct {
	Availability string
	Coverage     string
	Revision     uint64
	Observed     string
	Text         string
}

type RepositoryView struct {
	Path      string
	Paths     []string
	URL       string
	LinkLabel string
}

type LoopView struct {
	Key            string
	Name           string
	Distinct       string
	Tip            string
	InternalName   string
	Reason         string
	NoteAge        string
	HoldNote       *HoldNote
	UnknownError   *UnknownErrorView
	CarryOn        *CarryOnView
	Route          []string
	RouteMode      string
	RouteModeLabel string
	RouteActions   []ActionView
	Billing        *BillingView
	AtLimit        *AtLimitView
	MoveTargets    []MoveTargetView
	MoveToProvider bool
	PersonMoves    *PersonMovesView
	MoveWaiting    *MoveWaitingView
	MoveOutcome    *MoveOutcomeView
	Session        *SessionView
	Account        Cell
	State          Cell
	Cadence        []string
	Burn           Cell
	Lanes          Cell
	Checked        Cell
	Wakes          *Wakes
	Limits         []LoopLimitView
	BuildFreshness *BuildFreshnessView
	Assignments    *AssignmentsView
	Repository     *RepositoryView
	History        []HistoryRow
	Migration      *MigrationView
	Signals        []SignalView
	Ignored        bool
	IgnoreAction   *ActionView
	Items          []LaneView
	Folded         []LaneView
	Omitted        int
	Actions        []ActionView
	Selected       bool
}

type MoveTargetView struct {
	ID        string
	ModeLabel string
	Loop      string
}

type PersonMovesView struct {
	Text  string
	Renew bool
	Class string
}

type MoveWaitingView struct {
	Route    string
	Text     string
	Dropping bool
	Age      string
}

type MoveOutcomeView struct {
	Route   string
	Outcome string
	Label   string
	Class   string
	Text    string
	Age     string
}

var moveModeLabels = map[string]string{
	"new_thread":  "Starts a new BB thread",
	"in_place":    "Switches this thread in place",
	"own_session": "Briefs its own session",
}

var moveOutcomeLabels = map[string][2]string{
	"moved":     {"Moved", "good"},
	"not_moved": {"Not moved", "calm"},
	"held":      {"Held for you", "attn"},
	"failed":    {"Failed", "warn"},
	"refused":   {"Dropped", "calm"},
}

func buildMove(v *LoopView, l Loop, now time.Time) {
	v.MoveToProvider = l.MoveToProvider
	if p := l.PersonMoves; p != nil && p.Max > 0 {
		switch {
		case p.Unreadable:
			v.PersonMoves = &PersonMovesView{Text: "The count of threads started by a person's move can't be read, so moves that start a new BB thread are refused until you renew it.", Renew: true, Class: "warn"}
		case p.Used >= p.Max:
			v.PersonMoves = &PersonMovesView{Text: fmt.Sprintf("%d of %d threads a person's move may start are used. Moves that start a new BB thread wait until you renew them.", p.Used, p.Max), Renew: true, Class: "attn"}
		case p.Used > 0:
			v.PersonMoves = &PersonMovesView{Text: fmt.Sprintf("%d of %d threads a person's move may start are used.", p.Used, p.Max), Class: "calm"}
		}
	}
	for _, t := range l.MoveTo {
		label, ok := moveModeLabels[t.Mode]
		if !ok || t.ID == "" {
			continue
		}
		v.MoveTargets = append(v.MoveTargets, MoveTargetView{ID: t.ID, ModeLabel: label, Loop: l.Name})
	}
	if w := l.MoveWaiting; w != nil {
		v.MoveWaiting = &MoveWaitingView{Route: w.Route, Text: strings.TrimSpace(w.Text), Dropping: w.Drop != "", Age: age(now, w.RequestedAt)}
	}
	if o := l.MoveOutcome; o != nil {
		if label, ok := moveOutcomeLabels[o.Outcome]; ok {
			v.MoveOutcome = &MoveOutcomeView{Route: o.Route, Outcome: o.Outcome, Label: label[0], Class: label[1], Text: strings.TrimSpace(o.Text), Age: age(now, o.At)}
		}
	}
}

type SessionView struct {
	Key           string
	Loop          string
	ID            string
	StateLabel    string
	TurnLabel     string
	TurnClass     string
	HoldLabel     string
	HoldChip      string
	PersonOpen    bool
	OfferPause    bool
	OfferHandBack bool
	Unsupported   string
	Unreadable    bool
	Rule          string
	Ways          []OpenWayView
}

type OpenWayView struct {
	Key              string
	Loop             string
	ID               string
	Label            string
	KindLabel        string
	Command          string
	DefaultLoginOnly bool
	Tried            bool
	Evidence         string
	Launch           bool
	Copy             bool
	Withheld         bool
	Note             string
	Setup            string
	Doc              string
}

var sessionTurnLabels = map[string][2]string{
	"running":     {"Turn running", "work"},
	"not_running": {"No turn running", "calm"},
	"never_run":   {"No turn yet", "calm"},
	"unknown":     {"Turn unknown", "warn"},
}

var sessionStateLabels = map[string]string{
	"saved":       "",
	"missing":     "No session saved yet",
	"unavailable": "Saved session unreadable",
}

func readLoopSession(ctx context.Context, b Backend, key string) (*Session, bool) {
	sb, ok := b.(LoopSessionBackend)
	if !ok {
		return nil, true
	}
	raw, err := sb.LoopSession(ctx, key)
	if err != nil {
		return nil, false
	}
	var s *Session
	if json.Unmarshal(raw, &s) != nil || (s != nil && s.Key != key) {
		return nil, false
	}
	return s, true
}

func attachSession(ctx context.Context, b Backend, v *LoopView, l Loop) {
	if v != nil {
		v.Session = loopSession(ctx, b, l)
	}
}

func loopSession(ctx context.Context, b Backend, l Loop) *SessionView {
	if l.Archived {
		return nil
	}
	s, ok := readLoopSession(ctx, b, l.Key)
	if !ok {
		return &SessionView{Key: l.Key, Loop: l.Name, Unreadable: true}
	}
	if s == nil {
		return nil
	}
	return buildSession(*s, l)
}

func buildSession(s Session, l Loop) *SessionView {
	turn, ok := sessionTurnLabels[s.Turn]
	if !ok {
		turn = sessionTurnLabels["unknown"]
	}
	out := &SessionView{Key: l.Key, Loop: l.Name, ID: s.ID, StateLabel: sessionStateLabels[s.State], TurnLabel: turn[0], TurnClass: turn[1], PersonOpen: s.PersonOpen, Unsupported: strings.TrimSpace(s.Unsupported), Rule: strings.TrimSpace(s.Rule)}
	if s.State == "saved" && s.ID == "" {
		out.StateLabel = "Session saved"
	}
	if hold := strings.TrimSpace(s.Hold); s.Held && (!s.PersonOpen || hold != "paused") {
		out.HoldChip, out.HoldLabel = sessionHoldWords(hold)
	}
	active := !l.Ignored && !l.Inactive
	for _, w := range s.Ways {
		if w.ID == "" || w.Label == "" {
			continue
		}
		kind := "Terminal"
		if w.Kind == "app" {
			kind = "App"
		}
		view := OpenWayView{Key: l.Key, Loop: l.Name, ID: w.ID, Label: w.Label, KindLabel: kind, DefaultLoginOnly: w.DefaultLoginOnly, Tried: w.Tried, Evidence: strings.TrimSpace(w.Evidence), Withheld: w.Withheld || !w.Allowed, Note: strings.TrimSpace(w.Note), Setup: strings.TrimSpace(w.Setup), Doc: w.Doc}
		if w.Allowed && !w.Withheld {
			view.Command = w.Command
		}
		view.Launch = w.Launch && w.Allowed && w.Kind == "app" && active
		view.Copy = view.Command != ""
		out.Ways = append(out.Ways, view)
	}
	out.OfferPause = len(out.Ways) > 0 && s.CanPause && active
	out.OfferHandBack = s.PersonOpen && active
	return out
}

type Wakes struct {
	Used  int
	Max   int
	Class string
	Note  *Note
}

type ConnectProviderView struct {
	ID   string
	Name string
}

type Board struct {
	Away             *AwayView
	Error            string
	Build            string
	BuildShort       string
	BuildPreview     bool
	ReadAge          string
	Partial          *Note
	HostNotice       *HostNoticeView
	LaneDisk         *LaneDiskView
	Counts           string
	Needs            []NeedView
	Usage            []UsageCard
	WindowNames      []string
	ConnectProviders []ConnectProviderView
	RouteOrder       RouteOrderView
	AccountGroups    []AccountGroupView
	Holds            []AccountHoldView
	HoldsUnread      bool
	Accounts         []AccountView
	NoSuchAccount    bool
	AccountsOmitted  int
	Updating         int
	NotUpdating      int
	CannotUpdate     int
	UpdatesUnknown   int
	NoReading        []string
	Loops            []LoopView
	Resting          []LoopView
	Inactive         int
	Archived         int
	CanPauseAll      bool
	CanStopAll       bool
	CanBulk          bool
	Selected         *LoopView
}

const dash = "—"

func (b *Board) selectAccount(id string) {
	if id == "" {
		return
	}
	for i := range b.Accounts {
		if b.Accounts[i].ID == id {
			b.Accounts[i].Selected = true
			return
		}
	}
	b.NoSuchAccount = true
}

var muted = Cell{Value: dash, Class: "muted"}

func buildBoard(snap Snapshot, now time.Time, selected string) Board {
	notes := &noteSet{}
	b := Board{
		Build:    snap.Build,
		ReadAge:  age(now, snap.ReadAt),
		Inactive: snap.Summary.Inactive,
		Archived: snap.Summary.Archived,
	}
	if !snap.Complete {
		b.Partial = notes.note("Part of this read did not complete; some rows may be missing or old.")
	}
	b.BuildShort, b.BuildPreview = shortBuild(snap.Build)
	b.HostNotice = buildHostNoticeView(snap.Host)
	b.LaneDisk = buildLaneDisk(snap.LaneDisk, now, notes)
	b.Away = buildAwayView(snap.Away, now)
	accounts := map[string]Account{}
	for _, a := range snap.Accounts.Items {
		accounts[a.Label] = a
	}
	b.Counts = countsLine(snap.Summary)
	loopsByKey := map[string]Loop{}
	for _, l := range snap.Loops {
		loopsByKey[l.Key] = l
	}
	for _, n := range snap.NeedsYou {
		v := buildNeed(n, now)
		if l, ok := loopsByKey[n.Key]; ok {
			v.Loop = l.Name
			if n.Loop != l.Name {
				v.RawLoop = n.Loop
			}
			v.Route = strings.Join(coordinatorRoute(l), " · ")
		}
		b.Needs = append(b.Needs, v)
	}
	noteAges := needNoteAges(snap.NeedsYou, now)
	holdNotes := needHoldNotes(snap.NeedsYou)
	nearWakeLimit := map[string]bool{}
	for _, r := range snap.ToReview {
		if r.Kind == reviewWakeLimit {
			nearWakeLimit[r.Key] = true
		}
		l, listed := loopsByKey[r.Key]
		b.Needs = append(b.Needs, buildReview(r, l, listed))
	}
	b.WindowNames = accountWindowColumns
	b.ConnectProviders = buildConnectProviders(snap.Accounts.ConnectProviders)
	b.AccountsOmitted = snap.Accounts.Omitted
	atLimitOf := loopsAtLimit(snap.Loops)
	for _, a := range snap.Accounts.Items {
		av := buildAccount(a, now, notes)
		if a.Warning == "" {
			if text := accountLoopsAtLimit(a, atLimitOf); text != "" {
				av.Loops.Note = notes.note(text)
			}
		}
		b.Accounts = append(b.Accounts, av)
		b.Usage = append(b.Usage, usageCard(a, now, notes))
		switch {
		case a.Updates != nil && (a.Updates.State == "running" || a.Updates.State == "starting" || a.Updates.State == "retrying"):
			b.Updating++
		case a.Updates != nil && (a.Updates.State == "not_running" || a.Updates.State == "off"):
			b.NotUpdating++
		case a.Updates != nil && a.Updates.State == "none":
			b.CannotUpdate++
		default:
			b.UpdatesUnknown++
		}
		if a.State != "reported" {
			b.NoReading = append(b.NoReading, a.Label)
		}
	}
	b.Holds, b.HoldsUnread = buildAccountHolds(snap.Accounts.Holds, now, notes), snap.Accounts.HoldsUnread
	markHeldAccounts(b.Accounts, b.Holds)
	b.RouteOrder = buildRouteOrder(snap, b.Accounts, notes)
	b.AccountGroups = buildAccountGroups(snap.Accounts, b.Accounts, notes)
	byID := map[string]Account{}
	for _, a := range snap.Accounts.Items {
		if a.ID != "" {
			byID[a.ID] = a
		}
	}
	for i := range b.AccountGroups {
		buildLoginLines(&b.AccountGroups[i], byID, now)
	}
	workByLoop := map[string][]WorkLane{}
	if snap.Work != nil {
		for _, item := range snap.Work.Items {
			workByLoop[item.Loop] = item.Lanes
		}
	}
	for _, l := range snap.Loops {
		v := buildLoop(l, accounts, workByLoop[l.Key], now, notes)
		v.NoteAge = noteAges[l.Key]
		v.HoldNote = holdNotes[l.Key]
		if v.Wakes != nil && nearWakeLimit[l.Key] {
			v.Wakes.Class = "attn"
		}
		if l.Key == selected && selected != "" {
			v.Selected = true
			detail := v
			detail.History = buildHistory(l, loopsByKey, now, notes)
			detail.Migration = buildMigration(l.MigrationReview, now, notes)
			detail.Signals = buildSignals(l, now, notes)
			b.Selected = &detail
		}
		if retired, _ := loopRetired(l); retired {
			b.Resting = append(b.Resting, v)
		} else {
			if slices.Contains(l.Can, "pause") {
				b.CanPauseAll = true
			}
			if slices.Contains(l.Can, "stop") {
				b.CanStopAll = true
			}
			b.Loops = append(b.Loops, v)
		}
	}
	b.CanBulk = b.CanPauseAll || b.CanStopAll
	return b
}

type HoldNote struct {
	Text     string
	Withheld bool
	Long     bool
}

const holdNoteShortRunes = 160

func needHoldNotes(needs []Need) map[string]*HoldNote {
	out := map[string]*HoldNote{}
	for _, n := range needs {
		if n.Kind == "handoff_approval" || n.Kind == "local_claim_approval" {
			continue
		}
		if _, seen := out[n.Key]; seen {
			continue
		}
		text := holdNoteText(n.Note)
		switch {
		case text != "":
			out[n.Key] = &HoldNote{Text: text, Long: utf8.RuneCountInString(text) > holdNoteShortRunes || strings.Count(text, "\n") >= 3}
		case n.NoteWithheld:
			out[n.Key] = &HoldNote{Withheld: true}
		}
	}
	return out
}

const holdNoteMaxRunes = 280

func holdNoteText(note string) string {
	var b strings.Builder
	for _, r := range strings.ToValidUTF8(note, "\uFFFD") {
		switch {
		case r == '\n' || r == '\t':
			b.WriteRune(r)
		case r == '\r':
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			b.WriteRune('\uFFFD')
		case (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x200e || r == 0x200f || r == 0x061c:
			b.WriteRune('\uFFFD')
		default:
			b.WriteRune(r)
		}
	}
	text := strings.TrimSpace(b.String())
	if runes := []rune(text); len(runes) > holdNoteMaxRunes {
		text = strings.TrimSpace(string(runes[:holdNoteMaxRunes-1])) + "…"
	}
	return text
}

func needNoteAges(needs []Need, now time.Time) map[string]string {
	out := map[string]string{}
	for _, n := range needs {
		if n.Since == nil || n.Kind == "handoff_approval" || n.Kind == "local_claim_approval" {
			continue
		}
		if _, seen := out[n.Key]; !seen {
			out[n.Key] = age(now, *n.Since)
		}
	}
	return out
}

func (b Board) Reviews() []NeedView {
	var out []NeedView
	for _, n := range b.Needs {
		if n.Approval || n.ToReview {
			out = append(out, n)
		}
	}
	return out
}

type UpdateGroup struct {
	ID    string
	Count int
	Label string
	Text  string
}

func (b Board) UpdateGroups() []UpdateGroup {
	var out []UpdateGroup
	for _, g := range []UpdateGroup{
		{"not-updating", b.NotUpdating, "not updating", "Usage is not being polled. The row says why and offers the fix."},
		{"cannot-update", b.CannotUpdate, "can't update", "No model-free usage read exists here."},
		{"unknown", b.UpdatesUnknown, "unknown", "Looptender has not said whether usage is polled."},
	} {
		if g.Count > 0 {
			out = append(out, g)
		}
	}
	return out
}

func (b Board) NoReadingText() string { return noReadingText(b.NoReading) }

func noReadingText(labels []string) string {
	n := len(labels)
	switch n {
	case 0:
		return ""
	case 1:
		return labels[0] + " reports no usage reading yet."
	}
	return strings.Join(labels[:n-1], ", ") + " and " + labels[n-1] + " report no usage reading yet."
}

func countsLine(s Summary) string {
	parts := []string{plural(s.Loops, "loop"), plural(s.Lanes, "lane")}
	if s.Inactive > 0 {
		parts = append(parts, strconv.Itoa(s.Inactive)+" inactive")
	}
	return strings.Join(parts, " · ")
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

const reviewWakeLimit = "wake_limit"

func buildReview(r Review, l Loop, listed bool) NeedView {
	v := NeedView{
		Key:      r.Key,
		Loop:     firstNonEmpty(r.Loop, r.Key),
		Kind:     r.Kind,
		Label:    firstNonEmpty(strings.TrimSpace(words(r.Kind)), "worth a look"),
		Class:    "review",
		Age:      dash,
		Reason:   r.Reason,
		ToReview: true,
	}
	if r.Kind == reviewWakeLimit {
		v.Label, v.Class = "near wake limit", "wake"
	}
	if !listed {
		return v
	}
	v.Loop = l.Name
	if r.Loop != l.Name {
		v.RawLoop = r.Loop
	}
	v.Route = strings.Join(coordinatorRoute(l), " · ")
	v.Actions = []ActionView{{
		Label: "Review…",
		Loop:  l.Name,
		Href:  "?loop=" + url.QueryEscape(l.Key),
	}}
	return v
}

func providerName(a Account) string {
	return firstNonEmpty(a.ProviderName, a.Provider)
}

const cardWindows = 2

func usageCard(a Account, now time.Time, notes *noteSet) UsageCard {
	c := UsageCard{Label: a.Label}
	if p := providerName(a); !strings.EqualFold(p, a.Label) {
		c.Provider = p
	}
	if a.State == "reported" {
		for _, w := range tightestFirst(a.Windows) {
			if len(c.Windows) == cardWindows {
				break
			}
			cell := windowCell(w)
			uw := UsageWindow{Label: windowLabel(w.Name), Tip: notes.note(windowPhrase(w.Name)), Value: cell.Value, Class: cell.Class, Ended: w.Ended}
			if b := windowBar(w); b != nil {
				uw.Bar = *b
			}
			if a.Warning != "" && len(c.Windows) == 0 && uw.Bar.Class == "good" {
				uw.Bar.Class = "attn"
			}
			if a.Stale {
				uw.Class = "stale"
				uw.Bar.Class = "stale"
				if a.ObservedAt != nil {
					c.Age = age(now, *a.ObservedAt) + " old"
				}
			}
			c.Windows = append(c.Windows, uw)
		}
	}
	c.Reading = len(c.Windows) > 0
	if !c.Reading {
		c.Windows = append(c.Windows, UsageWindow{Label: "No reading", Value: dash, Class: "muted", Empty: true})
	}
	for len(c.Windows) < cardWindows {
		c.Windows = append(c.Windows, UsageWindow{Empty: true})
	}
	return c
}

func tighter(a, b Window) bool {
	if a.Ended != b.Ended {
		return !a.Ended
	}
	ua, ub := -1.0, -1.0
	if a.UsedPercent != nil {
		ua = *a.UsedPercent
	}
	if b.UsedPercent != nil {
		ub = *b.UsedPercent
	}
	if ua != ub {
		return ua > ub
	}
	if (a.ResetsAt != nil) != (b.ResetsAt != nil) {
		return a.ResetsAt != nil
	}
	return a.ResetsAt != nil && a.ResetsAt.Before(*b.ResetsAt)
}

func tightestFirst(ws []Window) []Window {
	out := slices.Clone(ws)
	slices.SortStableFunc(out, func(a, b Window) int {
		switch {
		case tighter(a, b):
			return -1
		case tighter(b, a):
			return 1
		}
		return 0
	})
	return out
}

func windowLabel(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "_", " "))
	if name == "" {
		return "Window"
	}
	r, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[size:]
}

var windowKinds = map[string]string{"5h": "5-hour", "week": "weekly", "weekly": "weekly", "month": "monthly"}

func windowPhrase(name string) string {
	if strings.TrimSpace(strings.ReplaceAll(name, "_", " ")) == "" {
		return "Usage window"
	}
	label := windowLabel(name)
	parts := strings.Fields(label)
	kind, ok := windowKinds[strings.ToLower(parts[len(parts)-1])]
	if !ok {
		if strings.EqualFold(parts[len(parts)-1], "window") {
			return label
		}
		return label + " window"
	}
	phrase := windowLabel(kind) + " window"
	switch family := strings.Join(parts[:len(parts)-1], " "); family {
	case "":
		return phrase
	case "Other":
		return phrase + " for other models"
	case "Apps":
		return phrase + " for OAuth apps"
	default:
		return phrase + " for " + family + " models"
	}
}

func windowNoun(name string) string {
	p := windowPhrase(name)
	r, size := utf8.DecodeRuneInString(p)
	return string(unicode.ToLower(r)) + p[size:]
}

func barWidth(p float64) int {
	return int(math.Round(max(0, min(100, p))))
}

func windowBar(w Window) *Bar {
	if w.UsedPercent == nil {
		return &Bar{}
	}
	if w.Ended {
		return &Bar{Class: "ended"}
	}
	b := &Bar{Width: barWidth(*w.UsedPercent), Class: "good"}
	switch {
	case *w.UsedPercent >= 100:
		b.Class = "limit"
	case w.Burn != nil && w.Burn.BeforeReset != nil && *w.Burn.BeforeReset:
		b.Class = "attn"
	}
	return b
}

func projected(w Window) bool {
	return w.Burn != nil && w.Burn.State == "projected" && w.Burn.PercentPerHour != nil
}

func highestRate(a Account) (Window, bool) {
	var best Window
	found := false
	for _, w := range a.Windows {
		if !w.Ended && projected(w) && (!found || *w.Burn.PercentPerHour > *best.Burn.PercentPerHour) {
			best, found = w, true
		}
	}
	return best, found
}

func runsOutFirst(a Account) (Window, bool) {
	var best Window
	found := false
	for _, w := range a.Windows {
		if w.Ended || !projected(w) || w.Burn.ExhaustsAt == nil || w.Burn.BeforeReset == nil || !*w.Burn.BeforeReset {
			continue
		}
		if !found || earlier(w.Burn.ExhaustsAt, best.Burn.ExhaustsAt) {
			best, found = w, true
		}
	}
	return best, found
}

func earlier(a, b *time.Time) bool {
	if a == nil {
		return false
	}
	return b == nil || a.Before(*b)
}

var waitingLabels = map[string]string{
	"asked":  "asked you",
	"held":   "on hold",
	"limit":  "at limit",
	"checks": "checks failing",
}

func buildNeed(n Need, now time.Time) NeedView {
	if n.Kind == "handoff_approval" || n.Kind == "local_claim_approval" {
		v := NeedView{
			Key:              n.Key,
			Loop:             n.Loop,
			Kind:             n.Kind,
			Class:            "attn approval",
			Reason:           n.Reason,
			ActionNote:       n.ActionNote,
			Age:              dash,
			Approval:         true,
			ApprovalID:       n.ApprovalID,
			Digest:           n.Digest,
			Principal:        n.Principal,
			Generation:       n.Generation,
			Grants:           n.Grants,
			RequiresPresence: n.RequiresPresence,
		}
		if n.Since != nil {
			v.Age = age(now, *n.Since)
		}
		if n.ExpiresAt != nil {
			v.Expires = until(now, *n.ExpiresAt)
		}
		if n.Kind == "handoff_approval" {
			v.ApprovalKind = "handoff"
			v.ApprovalSubkind = n.ApprovalKind
			if n.ApprovalKind == approvalLaneCleanup {
				v.Label = cleanupLabel(n.Reason)
			} else if n.ApprovalKind != "" {
				v.Label = "handoff · " + words(n.ApprovalKind)
			} else {
				v.Label = "handoff approval"
			}
		} else {
			v.ApprovalKind = "local_claim"
			v.ApprovalSubkind = n.ApprovalAction
			switch n.ApprovalAction {
			case "enroll":
				v.Label = "enrollment grant"
			case "advance":
				v.Label = "advance owner grant"
			case "reenroll":
				v.Label = "re-enrollment grant"
			case "withdraw":
				v.Label = "withdraw owner"
			default:
				v.Label = "local claim"
			}
		}
		return v
	}
	label := waitingLabels[n.Waiting]
	if label == "" {
		label = words(n.Kind)
	}
	v := NeedView{Key: n.Key, Loop: n.Loop, Kind: n.Kind, Label: label, Class: "attn", Reason: n.Reason, Age: dash}
	if n.Since != nil {
		v.Age = age(now, *n.Since)
	}
	for _, a := range n.Actions {
		if a == "resume" {
			v.Actions = append(v.Actions, ActionView{Action: a, Label: "Resume…", Loop: n.Loop, Primary: true})
		}
	}
	return v
}

var accountWindowColumns = []string{"Tightest", "Next"}

func buildAccount(a Account, now time.Time, notes *noteSet) AccountView {
	v := AccountView{ID: a.ID, Label: a.Label, Provider: providerName(a), ReservePercent: clampReserve(a.ReservePercent)}
	switch a.Use {
	case "in_use":
		v.Use, v.UseLabel = a.Use, "in use"
	case "next":
		v.Use, v.UseLabel = a.Use, "next"
	}
	if strings.EqualFold(v.Provider, a.Label) {
		v.Provider = ""
	}
	if a.FailedRefreshAt != nil || a.FailedRefreshText != "" {
		reason := firstNonEmpty(a.FailedRefreshText, "Last refresh failed.")
		if a.FailedRefreshAt != nil {
			v.RefreshWarning = reason + " · " + age(now, *a.FailedRefreshAt) + " ago"
		} else {
			v.RefreshWarning = reason
		}
	}
	v.CanReauth = a.CanReauth
	v.DefaultLogin = a.ID != "" && a.DefaultLogin
	if v.DefaultLogin && a.DefaultLoginHeldAt != nil {
		v.DefaultHeld = "The provider refused the default login " + a.DefaultLoginHeldAt.Local().Format("Jan 2 15:04") + ". Its sessions stay on their own login until a person lifts it with looptender router retry --default-login --lift-restriction."
		if a.DefaultLoginHeldUnsaved {
			v.DefaultHeld += " Not saved yet: a router restart would forget it."
		}
	}
	if v.DefaultLogin && a.DefaultLoginReadingsDisagree {
		v.DefaultDisagree = notes.note("Usage readings of the default login and of this account, taken close together, are too far apart to be one subscription. The mark may be on the wrong account. Where this session may change accounts, Change… and Clear… in this row correct it. This is a hint: nothing was changed.")
	}
	if a.Login != nil {
		v.Login, v.LoginState, v.Shared = loginRowText(a.Login, now), a.Login.State, loginShared(a.Login)
	}
	v.NeedsReauth = a.ID != "" && a.CanReauth && (a.FailedRefreshAt != nil || a.FailedRefreshText != "" || a.Freshness == "stale" || a.Freshness == "expired" || (a.Updates != nil && a.Updates.Action == "reauth"))
	v.NeedsReview = a.ID != "" && a.Updates != nil && a.Updates.Action == "review_selection"
	v.CanPauseUpdates = a.ID != "" && a.Updates != nil && (a.Updates.State == "running" || a.Updates.State == "starting" || a.Updates.State == "retrying")
	if a.ID != "" && a.Updates != nil {
		if fix, ok := fixLabels[a.Updates.Action]; ok {
			if a.Updates.Action == "use_current_program" && a.Provider == "codex" {
				fix.label, fix.title = "Use current Codex…", "Use current Codex for"
			}
			v.FixAction, v.FixLabel, v.FixTitle = a.Updates.Action, fix.label, fix.title+" "+a.Label
		}
	}
	if label := updatingLabel(a); label != "" {
		v.Updating = label
		v.UpdatingNote = notes.note(a.Updates.Text, a.Updates.Fix, v.RefreshWarning)
		v.RefreshWarning = ""
	}
	v.Stale = a.Stale && a.State == "reported"
	if a.State != "reported" {
		for _, name := range accountWindowColumns {
			v.Windows = append(v.Windows, labelled(name, withEmptyBar(muted)))
		}
		v.Resets, v.Burn, v.RunsOut = muted, muted, muted
		v.Loops = loopsCell(a, notes)
		v.Read = Cell{Value: "no reading", Class: "muted", Note: notes.note(a.Text)}
		return v
	}
	sorted := tightestFirst(a.Windows)
	var soonest *time.Time
	for i, name := range accountWindowColumns {
		if i >= len(sorted) {
			v.Windows = append(v.Windows, labelled(name, withEmptyBar(muted)))
			continue
		}
		w := sorted[i]
		cell := windowCell(w)
		cell.Bar = windowBar(w)
		cell.Name, cell.Tip = windowLabel(w.Name), notes.note(windowPhrase(w.Name))
		if v.Stale {
			cell = staleCell(cell, a.ObservedAt, now)
		}
		if w.Ended && w.ResetsAt != nil {
			cell.Age = age(now, *w.ResetsAt) + " ago"
		}
		v.Windows = append(v.Windows, labelled(name, cell))
		if !w.Ended && earlier(w.ResetsAt, soonest) {
			soonest = w.ResetsAt
		}
	}
	v.Resets = muted
	if soonest != nil {
		v.Resets = Cell{Value: until(now, *soonest)}
	}
	v.Burn, v.RunsOut = burnCells(a, now, notes)
	if v.Stale {
		v.Resets.Class = "muted"
		v.Burn = muted
		v.RunsOut = Cell{Value: dash, Class: "muted", Note: notes.note("No verdict from a reading that is not being kept current.")}
	}
	v.Loops = loopsCell(a, notes)
	v.Read = muted
	if a.ObservedAt != nil {
		v.Read = Cell{Value: age(now, *a.ObservedAt)}
		if v.Stale {
			v.Read.Class = "stale"
			v.Read.Note = notes.note("Read " + age(now, *a.ObservedAt) + " ago and not being kept current.")
		} else if a.Freshness != "" && a.Freshness != "fresh" {
			v.Read.Class = "muted"
			v.Read.Note = notes.note("Reading is " + words(a.Freshness) + ".")
		}
	}
	return v
}

var fixLabels = map[string]struct{ label, title string }{
	"use_current_program": {"Use current Claude Code…", "Use current Claude Code for"},
	"keep_usage_updated":  {"Poll usage…", "Poll usage for"},
	"check_sign_in":       {"Check sign-in…", "Check sign-in for"},
}

func updatingLabel(a Account) string {
	u := a.Updates
	if u == nil {
		return ""
	}
	prefix := ""
	switch u.State {
	case "not_running", "off":
		prefix = "not updating"
	case "retrying":
		if !a.Stale {
			return ""
		}
		prefix = "retrying"
	default:
		return ""
	}
	if u.Label == "" {
		return prefix
	}
	return prefix + " · " + u.Label
}

func staleCell(c Cell, observedAt *time.Time, now time.Time) Cell {
	if c.Value == dash {
		return c
	}
	c.Class = "stale"
	if c.Ended {
		c.Class = "stale ended"
	}
	if c.Bar != nil {
		c.Bar = &Bar{Width: c.Bar.Width, Class: "stale"}
	}
	if observedAt != nil && !c.Ended {
		c.Age = age(now, *observedAt) + " old"
	}
	return c
}

func withEmptyBar(c Cell) Cell {
	c.Bar = &Bar{}
	return c
}

func labelled(label string, c Cell) Cell {
	c.Label = label
	return c
}

func windowCell(w Window) Cell {
	if w.UsedPercent == nil {
		return muted
	}
	c := Cell{Value: pctText(*w.UsedPercent), Ended: w.Ended}
	if w.Ended {
		c.Value = "reset"
		c.Class = "muted ended"
		return c
	}
	switch {
	case *w.UsedPercent >= 100:
		c.Class = "limit"
	case *w.UsedPercent >= 80:
		c.Class = "strong"
	}
	return c
}

func burnCells(a Account, now time.Time, notes *noteSet) (Cell, Cell) {
	burn := muted
	if w, ok := highestRate(a); ok {
		burn = Cell{Value: burnText(*w.Burn.PercentPerHour), Note: notes.note("Points per hour of the "+windowNoun(w.Name)+", from recent readings.", w.Burn.Text)}
	} else if burnState(a, "stable") {
		burn = Cell{Value: "0%/h", Class: "muted"}
	} else if burnState(a, "not_enough_readings") {
		burn = Cell{Value: dash, Class: "muted", Note: notes.note("Not enough readings yet to measure a rate.")}
	}
	for _, w := range a.Windows {
		if !w.Ended && w.Burn != nil && w.Burn.State == "exhausted" {
			return burn, Cell{Value: "used up", Class: "limit", Note: notes.note("The "+windowNoun(w.Name)+" is used up.", w.Burn.Text)}
		}
	}
	if w, ok := runsOutFirst(a); ok {
		return burn, Cell{Value: until(now, *w.Burn.ExhaustsAt) + " · " + windowLabel(w.Name), Class: "strong", Note: notes.note("At this rate the " + windowNoun(w.Name) + " runs out before it resets.")}
	}
	if _, ok := highestRate(a); ok {
		return burn, Cell{Value: "after reset", Class: "muted"}
	}
	return burn, muted
}

func burnState(a Account, state string) bool {
	for _, w := range a.Windows {
		if !w.Ended && w.Burn != nil && w.Burn.State == state {
			return true
		}
	}
	return false
}

func loopsCell(a Account, notes *noteSet) Cell {
	c := Cell{Value: strconv.Itoa(len(a.Loops))}
	if len(a.Loops) == 0 {
		c.Class = "muted"
	}
	if a.Warning != "" {
		c.Class = "strong"
		c.Note = notes.note(a.Warning)
	} else if len(a.Loops) > 0 {
		c.Note = notes.note(strings.Join(a.Loops, ", "))
	}
	return c
}

var stateGroups = map[string]string{
	"waiting_for_you":      "attn",
	"unknown":              "warn",
	"checks_failing":       "warn",
	"not_checked_recently": "warn",
	"waiting_on_limit":     "limit",
	"waiting_on_network":   "limit",
	"waiting_on_condition": "limit",
	"supervising":          "good",
}

var laneStates = map[string]string{
	"failed": "warn",
}

func stateClass(groups map[string]string, state string) string {
	if c, ok := groups[state]; ok {
		return c
	}
	return "calm"
}

func buildLoop(l Loop, accounts map[string]Account, workLanes []WorkLane, now time.Time, notes *noteSet) LoopView {
	phrase := l.Phrase
	if phrase == "" {
		phrase = words(l.State)
	}
	class := stateClass(stateGroups, l.State)
	v := LoopView{
		Key:            l.Key,
		Name:           l.Name,
		InternalName:   l.InternalName,
		Distinct:       l.Distinct,
		Tip:            twinTip(l),
		Reason:         l.Reason,
		Route:          nonEmpty(l.Account, firstNonEmpty(l.Model, l.ProviderName, l.Provider)),
		RouteMode:      l.RouteMode,
		RouteModeLabel: routeModeLabels[l.RouteMode],
		RouteActions:   loopRouteActions(l),
		AtLimit:        atLimitBesideTheQuestion(l, notes),
		UnknownError:   buildUnknownError(l),
		CarryOn:        buildCarryOn(l),
		State:          Cell{Value: phrase, Class: class, Note: notes.note(l.Reason)},
		Cadence:        cadence(class, l.Inactive || l.Archived),
		Account:        muted,
		Burn:           muted,
		Checked:        muted,
		Omitted:        l.Lanes.Omitted,
		Actions:        actionsBesideTheQuestion(l),
		Limits:         buildLoopLimits(l.Limits),
		BuildFreshness: buildLoopFreshness(l.BuildFreshness, now),
		Assignments:    buildLoopAssignments(l.Assignments, now),
		Repository:     buildLoopRepository(l.Repository),
		Ignored:        l.Ignored || l.Archived,
		IgnoreAction:   loopIgnoreAction(l),
	}
	if l.Account != "" {
		v.Account = Cell{Value: l.Account}
		if a, ok := accounts[l.Account]; ok {
			if w, ok := highestRate(a); ok {
				v.Burn = Cell{Value: burnText(*w.Burn.PercentPerHour), Note: notes.note("Use of "+l.Account+"'s "+windowNoun(w.Name)+" per hour, by every loop on that account.", l.UsageBurn)}
				if l.UsageBurn != "" {
					v.Burn.Class = "strong"
				}
			}
		}
	}
	if l.CheckedAt != nil {
		v.Checked = Cell{Value: age(now, *l.CheckedAt)}
	}
	buildMove(&v, l, now)
	v.Billing = buildBilling(l, notes)
	if l.Sends != nil {
		v.Wakes = &Wakes{Used: l.Sends.Used, Max: l.Sends.Max, Note: notes.note(wakesHint)}
	}
	count := len(l.Lanes.Items) + l.Lanes.Omitted
	v.Lanes = Cell{Value: strconv.Itoa(count)}
	switch l.Lanes.Availability {
	case "available":
	case "none", "":
		v.Lanes = Cell{Value: dash, Class: "muted"}
	case "stale":
		if count == 0 {
			v.Lanes = unknownLanes("No current lane list.", notes)
			break
		}
		v.Lanes.Class = "muted"
		v.Lanes.Note = notes.note("Recorded at the last check before this loop was held.")
	default:
		if count == 0 {
			v.Lanes = unknownLanes("No lane list from the last check.", notes)
			break
		}
		v.Lanes.Class = "muted"
		v.Lanes.Note = notes.note("Lane list is " + words(l.Lanes.Availability) + ".")
	}
	laneBurn := muted
	if l.Lanes.Usage != "reported" && len(l.Lanes.Items) > 0 {
		laneBurn = Cell{Value: dash, Class: "muted", Note: notes.note("No harness reports a lane's own usage yet; the loop's figure covers its lanes.")}
	}
	named := map[string]int{}
	for _, lane := range l.Lanes.Items {
		named[laneNameKey(firstNonEmpty(lane.Title, "Lane "+strconv.Itoa(lane.Number)))]++
	}
	for _, lane := range l.Lanes.Items {
		name := firstNonEmpty(lane.Title, "Lane "+strconv.Itoa(lane.Number))
		wl, hasWork := matchOverviewWorkLane(lane, workLanes)
		laneWorkHref := ""
		if hasWork && workLoopKey.MatchString(l.Key) && wl.ID != "" {
			laneWorkHref = workHref("", l.Key, wl.ID, false)
		}
		href := laneWorkHref
		if href == "" && l.Key != "" {
			href = "?loop=" + url.QueryEscape(l.Key)
		}
		ctxText := overviewLaneContext(wl, hasWork)
		if named[laneNameKey(name)] > 1 {
			ctxText = joinNonEmpty(" · ", "number "+strconv.Itoa(lane.Number), ctxText)
		}
		lv := LaneView{
			Name:     name,
			Href:     href,
			WorkHref: laneWorkHref,
			Context:  ctxText,
			State:    Cell{Value: lane.Phrase, Class: laneClass(lane.State), Note: notes.note(lane.Reason)},
			Burn:     muted,
			Reason:   lane.Reason,
		}
		if foldedLane(lane, l.Lanes.Availability) {
			v.Folded = append(v.Folded, lv)
			continue
		}
		if len(v.Items) == 0 {
			lv.Burn = laneBurn
		}
		v.Items = append(v.Items, lv)
	}
	return v
}

func unknownLanes(why string, notes *noteSet) Cell {
	return Cell{Value: dash, Class: "muted", Note: notes.note(why, "Looptender's own lanes are on Work.")}
}

func matchOverviewWorkLane(lane Lane, workLanes []WorkLane) (WorkLane, bool) {
	if len(workLanes) == 0 {
		return WorkLane{}, false
	}
	bbID := "bb-" + strconv.Itoa(lane.Number)
	for _, wl := range workLanes {
		if wl.ID == bbID {
			return wl, true
		}
	}
	return WorkLane{}, false
}

func overviewLaneContext(wl WorkLane, hasWork bool) string {
	var parts []string
	if hasWork {
		if h := harnessName(wl.Harness); h != "" {
			parts = append(parts, h)
		}
		if wl.Outcome != "" {
			parts = append(parts, words(wl.Outcome))
		}
	}
	return strings.Join(parts, " · ")
}

func foldedLane(lane Lane, availability string) bool {
	return lane.State == "failed" || availability == "stale"
}

const wakesHint = "Messages Looptender sent to keep this loop going; it stops at the cap."

var actionLabels = map[string]string{"pause": "Pause…", "stop": "Stop…", "resume": "Resume…"}

var routeModeLabels = map[string]string{
	"standard": "Follows default route order",
	"own":      "Pinned to own route list",
	"none":     "No other routes",
}

var routeActionLabels = map[string]string{
	"own":             "Pin to own list…",
	"follow_standard": "Follow default order…",
}

func clampReserve(p int) int {
	if p < 0 {
		return 0
	}
	if p > 50 {
		return 50
	}
	return p - (p % 5)
}

func loopRouteActions(l Loop) []ActionView {
	var out []ActionView
	for _, a := range []string{"own", "follow_standard"} {
		if slices.Contains(l.RouteCan, a) {
			out = append(out, ActionView{Action: a, Label: routeActionLabels[a], Loop: l.Name})
		}
	}
	return out
}

func loopActions(l Loop) []ActionView {
	var out []ActionView
	for _, a := range []string{"resume", "pause", "stop"} {
		if slices.Contains(l.Can, a) {
			out = append(out, ActionView{Action: a, Label: actionLabels[a], Loop: l.Name, Primary: a == "resume"})
		}
	}
	return out
}

func loopIgnoreAction(l Loop) *ActionView {
	if l.Key == "" {
		return nil
	}
	if l.Ignored || l.Archived {
		return &ActionView{Action: "unignore", Label: "Unarchive…", Loop: l.Name}
	}
	return &ActionView{Action: "ignore", Label: "Archive…", Loop: l.Name}
}

func buildLoopLimits(limits []LoopLimit) []LoopLimitView {
	if len(limits) == 0 {
		return nil
	}
	out := make([]LoopLimitView, 0, len(limits))
	for _, lim := range limits {
		if lim.Label == "" && lim.Phrase == "" {
			continue
		}
		class := ""
		if lim.Reached {
			class = "limit"
		} else if lim.Unknown {
			class = "muted"
		}
		out = append(out, LoopLimitView{
			Label:  lim.Label,
			Phrase: lim.Phrase,
			Class:  class,
			Effect: lim.Effect,
		})
	}
	return out
}

func buildLoopFreshness(f *BuildFreshness, now time.Time) *BuildFreshnessView {
	if f == nil || (f.State == "" && f.Text == "") {
		return nil
	}
	class := "calm"
	switch f.State {
	case "fresh", "current":
		class = "good"
	case "stale", "behind", "outdated", "restart_required":
		class = "warn"
	}
	v := &BuildFreshnessView{
		Text:      firstNonEmpty(f.Text, words(f.State)),
		Class:     class,
		Detail:    f.Detail,
		Running:   f.Running,
		Installed: f.Installed,
	}
	if f.SwitchedAt != nil {
		v.Switched = age(now, *f.SwitchedAt) + " ago"
	}
	return v
}

func buildLoopAssignments(a *LoopAssignments, now time.Time) *AssignmentsView {
	if a == nil || a.Availability == "" {
		return nil
	}
	v := &AssignmentsView{
		Availability: words(a.Availability),
		Coverage:     words(a.Coverage),
		Revision:     a.Revision,
		Text:         a.Text,
	}
	if a.ObservedAt != nil {
		v.Observed = age(now, *a.ObservedAt) + " ago"
	}
	return v
}

func safeHTTPSURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	return u.String()
}

func buildLoopRepository(r *LoopRepository) *RepositoryView {
	if r == nil {
		return nil
	}
	safeURL := safeHTTPSURL(r.URL)
	var paths []string
	for _, p := range r.Paths {
		if t := strings.TrimSpace(p); t != "" {
			paths = append(paths, t)
		}
	}
	path := strings.TrimSpace(r.Path)
	if len(paths) == 0 && path == "" && safeURL == "" {
		return nil
	}
	label := ""
	if safeURL != "" {
		if u, err := url.Parse(safeURL); err == nil {
			if strings.EqualFold(u.Host, "github.com") {
				label = strings.TrimPrefix(u.Path, "/")
			}
			if label == "" {
				label = u.Host + u.Path
			}
		}
	}
	return &RepositoryView{
		Path:      path,
		Paths:     paths,
		URL:       safeURL,
		LinkLabel: label,
	}
}

func laneClass(state string) string {
	if state == "working" {
		return "work"
	}
	return stateClass(laneStates, state)
}

func cadence(class string, resting bool) []string {
	ticks := make([]string, 11)
	switch {
	case resting:
		for i := range ticks {
			ticks[i] = "off"
		}
	case class == "good":
		ticks[9] = "on"
	case class == "attn":
		ticks[8], ticks[9], ticks[10] = "gate", "gate", "off"
	case class == "limit":
		ticks[8], ticks[9], ticks[10] = "lim", "off", "off"
	case class == "warn":
		ticks[9], ticks[10] = "fail", "off"
	}
	return ticks
}

func firstNonEmpty(parts ...string) string {
	for _, p := range parts {
		if p != "" {
			return p
		}
	}
	return ""
}

func words(s string) string {
	return strings.ReplaceAll(s, "_", " ")
}

func nonEmpty(parts ...string) []string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return kept
}

func joinNonEmpty(sep string, parts ...string) string {
	return strings.Join(nonEmpty(parts...), sep)
}

func pctText(p float64) string {
	return strconv.Itoa(int(math.Round(p))) + "%"
}

func burnText(p float64) string {
	if p > 0 && p < 1 {
		return strconv.FormatFloat(p, 'f', 1, 64) + "%/h"
	}
	return strconv.Itoa(int(math.Round(p))) + "%/h"
}

func age(now, t time.Time) string {
	if t.IsZero() {
		return dash
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	return duration(d)
}

func until(now, t time.Time) string {
	d := t.Sub(now)
	if d <= 0 {
		return "now"
	}
	return duration(d)
}

func duration(d time.Duration) string {
	switch {
	case d < time.Minute:
		return strconv.Itoa(int(d/time.Second)) + "s"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + "m"
	case d < 48*time.Hour:
		return strconv.Itoa(int(d/time.Hour)) + "h"
	default:
		return strconv.Itoa(int(d/(24*time.Hour))) + "d"
	}
}

type ProviderUseView struct {
	ProviderUse
	Reasons string
	Why     *Note
}

func buildProviderUse(pu ProviderUse, notes *noteSet) ProviderUseView {
	v := ProviderUseView{ProviderUse: pu}
	if len(pu.Unknown) == 0 {
		return v
	}
	var order []string
	loops := map[string][]string{}
	words := map[string]UnknownLoop{}
	for _, u := range pu.Unknown {
		if _, ok := words[u.Reason]; !ok {
			order = append(order, u.Reason)
			words[u.Reason] = u
		}
		loops[u.Reason] = append(loops[u.Reason], u.Loop)
	}
	parts := make([]string, 0, len(order))
	for _, r := range order {
		u := words[r]
		part := firstNonEmpty(u.Label, r) + " (" + r + "): " + strings.Join(loops[r], ", ") + "."
		if u.Detail != "" {
			part += " " + u.Detail
		}
		parts = append(parts, part)
	}
	v.Reasons = strings.Join(order, " ")
	v.Why = notes.note(parts...)
	return v
}

func sessionHoldWords(hold string) (string, string) {
	parts := strings.Split(hold, ",")
	chip := "Held"
	var rest []string
	for i, p := range parts {
		p = strings.TrimSpace(p)
		switch {
		case p == "":
		case i == 0 && p == "paused":
			chip = "Paused"
		case p == "awaiting user":
			rest = append(rest, "held for you")
		default:
			rest = append(rest, p)
		}
	}
	if chip == "Held" && len(rest) > 0 && rest[0] == "held for you" {
		rest[0] = "for you"
	}
	rest = append(rest, "no wakes")
	return chip, strings.Join(rest, " · ")
}
