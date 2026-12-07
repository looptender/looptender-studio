package studio

import (
	"math"
	"strconv"
	"strings"
	"time"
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
	Value string
	Class string
	Note  *Note
}

type Tile struct {
	Label string
	Sub   string
	Value string
	Class string
	Note  *Note
}

type NeedView struct {
	Key     string
	Loop    string
	Label   string
	Age     string
	Reason  string
	Actions []ActionView
}

type ActionView struct {
	Action string
	Label  string
	Loop   string
}

type AccountView struct {
	Label    string
	Provider string
	Windows  []Cell
	Resets   Cell
	Burn     Cell
	RunsOut  Cell
	Loops    Cell
	Read     Cell
}

type LaneView struct {
	Name  string
	State Cell
	Burn  Cell
}

type LoopView struct {
	Key     string
	Name    string
	Route   []string
	Account Cell
	State   Cell
	Burn    Cell
	Lanes   Cell
	Checked Cell
	Sends   Cell
	Items   []LaneView
	Omitted int
}

type Board struct {
	Error       string
	Build       string
	ReadAge     string
	Partial     *Note
	Tiles       []Tile
	Needs       []NeedView
	WindowNames []string
	Accounts    []AccountView
	Loops       []LoopView
	Resting     []LoopView
	Inactive    int
	Archived    int
}

const dash = "—"

var muted = Cell{Value: dash, Class: "muted"}

func buildBoard(snap Snapshot, now time.Time) Board {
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
	accounts := map[string]Account{}
	for _, a := range snap.Accounts.Items {
		accounts[a.Label] = a
	}
	b.Tiles = buildTiles(snap, notes)
	for _, n := range snap.NeedsYou {
		b.Needs = append(b.Needs, buildNeed(n, now))
	}
	b.WindowNames = windowNames(snap.Accounts.Items)
	for _, a := range snap.Accounts.Items {
		b.Accounts = append(b.Accounts, buildAccount(a, b.WindowNames, now, notes))
	}
	for _, l := range snap.Loops {
		v := buildLoop(l, accounts, now, notes)
		if l.Inactive || l.Archived {
			b.Resting = append(b.Resting, v)
		} else {
			b.Loops = append(b.Loops, v)
		}
	}
	return b
}

func buildTiles(snap Snapshot, notes *noteSet) []Tile {
	s := snap.Summary
	tile := func(label string, n int, class string) Tile {
		t := Tile{Label: label, Value: strconv.Itoa(n)}
		if n > 0 {
			t.Class = class
		}
		return t
	}
	tiles := []Tile{
		tile("loops", s.Loops, ""),
		tile("working", s.Working, "good"),
		tile("needs you", s.NeedsYou, "attn"),
		tile("at limit", s.AtLimit, "limit"),
		tile("lanes", s.Lanes, ""),
		tile("inactive", s.Inactive, ""),
	}
	tiles[0].Note = notes.note("Loops neither archived nor inactive.")
	if label, w, ok := fastestBurn(snap.Accounts.Items); ok {
		tiles = append(tiles, Tile{
			Label: "top burn",
			Sub:   label,
			Value: burnText(*w.Burn.PercentPerHour),
			Note:  notes.note("Fastest use of any account window, in points of its " + w.Name + " window per hour."),
		})
	}
	return tiles
}

func projected(w Window) bool {
	return w.Burn != nil && w.Burn.State == "projected" && w.Burn.PercentPerHour != nil
}

func highestRate(a Account) (Window, bool) {
	var best Window
	found := false
	for _, w := range a.Windows {
		if projected(w) && (!found || *w.Burn.PercentPerHour > *best.Burn.PercentPerHour) {
			best, found = w, true
		}
	}
	return best, found
}

func runsOutFirst(a Account) (Window, bool) {
	var best Window
	found := false
	for _, w := range a.Windows {
		if !projected(w) || w.Burn.ExhaustsAt == nil || w.Burn.BeforeReset == nil || !*w.Burn.BeforeReset {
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

func fastestBurn(accounts []Account) (string, Window, bool) {
	var label string
	var best Window
	found := false
	for _, a := range accounts {
		for _, w := range a.Windows {
			if projected(w) && (!found || *w.Burn.PercentPerHour > *best.Burn.PercentPerHour) {
				label, best, found = a.Label, w, true
			}
		}
	}
	return label, best, found
}

var waitingLabels = map[string]string{
	"asked":  "asked you",
	"held":   "on hold",
	"limit":  "at limit",
	"checks": "checks failing",
}

func buildNeed(n Need, now time.Time) NeedView {
	label := waitingLabels[n.Waiting]
	if label == "" {
		label = words(n.Kind)
	}
	v := NeedView{Key: n.Key, Loop: n.Loop, Label: label, Reason: n.Reason, Age: dash}
	if n.Since != nil {
		v.Age = age(now, *n.Since)
	}
	for _, a := range n.Actions {
		if a == "resume" {
			v.Actions = append(v.Actions, ActionView{Action: a, Label: "Resume…", Loop: n.Loop})
		}
	}
	return v
}

func windowNames(accounts []Account) []string {
	var names []string
	seen := map[string]bool{}
	for _, a := range accounts {
		for _, w := range a.Windows {
			if !seen[w.Name] && len(names) < 3 {
				seen[w.Name] = true
				names = append(names, w.Name)
			}
		}
	}
	return names
}

func buildAccount(a Account, windowNames []string, now time.Time, notes *noteSet) AccountView {
	v := AccountView{Label: a.Label, Provider: a.Provider}
	if a.State != "reported" {
		for _, name := range windowNames {
			v.Windows = append(v.Windows, labelled(name, muted))
		}
		v.Resets, v.Burn, v.RunsOut = muted, muted, muted
		v.Loops = loopsCell(a, notes)
		v.Read = Cell{Value: "no reading", Class: "muted", Note: notes.note(a.Text)}
		return v
	}
	byName := map[string]Window{}
	for _, w := range a.Windows {
		byName[w.Name] = w
	}
	var soonest *time.Time
	for _, name := range windowNames {
		w, ok := byName[name]
		if !ok {
			v.Windows = append(v.Windows, labelled(name, muted))
			continue
		}
		v.Windows = append(v.Windows, labelled(name, windowCell(w)))
		if !w.Ended && earlier(w.ResetsAt, soonest) {
			soonest = w.ResetsAt
		}
	}
	v.Resets = muted
	if soonest != nil {
		v.Resets = Cell{Value: until(now, *soonest)}
	}
	v.Burn, v.RunsOut = burnCells(a, now, notes)
	v.Loops = loopsCell(a, notes)
	v.Read = muted
	if a.ObservedAt != nil {
		v.Read = Cell{Value: age(now, *a.ObservedAt)}
		if a.Freshness != "" && a.Freshness != "fresh" {
			v.Read.Class = "muted"
			v.Read.Note = notes.note("Reading is " + words(a.Freshness) + ".")
		}
	}
	return v
}

func labelled(label string, c Cell) Cell {
	c.Label = label
	return c
}

func windowCell(w Window) Cell {
	if w.UsedPercent == nil {
		return muted
	}
	c := Cell{Value: pctText(*w.UsedPercent)}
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
		burn = Cell{Value: burnText(*w.Burn.PercentPerHour), Note: notes.note("Points of the "+w.Name+" window per hour, from recent readings.", w.Burn.Text)}
	} else if burnState(a, "stable") {
		burn = Cell{Value: "0%/h", Class: "muted"}
	} else if burnState(a, "not_enough_readings") {
		burn = Cell{Value: dash, Class: "muted", Note: notes.note("Not enough readings yet to measure a rate.")}
	}
	for _, w := range a.Windows {
		if w.Burn != nil && w.Burn.State == "exhausted" {
			return burn, Cell{Value: "used up", Class: "limit", Note: notes.note("The "+w.Name+" window is used up.", w.Burn.Text)}
		}
	}
	if w, ok := runsOutFirst(a); ok {
		return burn, Cell{Value: until(now, *w.Burn.ExhaustsAt) + " · " + w.Name, Class: "strong", Note: notes.note("At this rate the " + w.Name + " window runs out before it resets.")}
	}
	if _, ok := highestRate(a); ok {
		return burn, Cell{Value: "after reset", Class: "muted"}
	}
	return burn, muted
}

func burnState(a Account, state string) bool {
	for _, w := range a.Windows {
		if w.Burn != nil && w.Burn.State == state {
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
	"working": "good",
	"failed":  "warn",
}

func stateClass(groups map[string]string, state string) string {
	if c, ok := groups[state]; ok {
		return c
	}
	return "calm"
}

func buildLoop(l Loop, accounts map[string]Account, now time.Time, notes *noteSet) LoopView {
	phrase := l.Phrase
	if phrase == "" {
		phrase = words(l.State)
	}
	v := LoopView{
		Key:     l.Key,
		Name:    l.Name,
		Route:   nonEmpty(l.Provider, l.Model),
		State:   Cell{Value: phrase, Class: stateClass(stateGroups, l.State), Note: notes.note(l.Reason)},
		Account: muted,
		Burn:    muted,
		Checked: muted,
		Sends:   muted,
		Omitted: l.Lanes.Omitted,
	}
	if l.Account != "" {
		v.Account = Cell{Value: l.Account}
		if a, ok := accounts[l.Account]; ok {
			if w, ok := highestRate(a); ok {
				v.Burn = Cell{Value: burnText(*w.Burn.PercentPerHour), Note: notes.note("Use of "+l.Account+"'s "+w.Name+" window per hour, by every loop on that account.", l.UsageBurn)}
				if l.UsageBurn != "" {
					v.Burn.Class = "strong"
				}
			}
		}
	}
	if l.CheckedAt != nil {
		v.Checked = Cell{Value: age(now, *l.CheckedAt)}
	}
	if l.Sends != nil {
		v.Sends = Cell{Value: strconv.Itoa(l.Sends.Used) + "/" + strconv.Itoa(l.Sends.Max)}
		if l.Sends.Max > 0 && l.Sends.Used*10 >= l.Sends.Max*9 {
			v.Sends.Class = "strong"
		}
	}
	count := len(l.Lanes.Items) + l.Lanes.Omitted
	v.Lanes = Cell{Value: strconv.Itoa(count)}
	switch l.Lanes.Availability {
	case "available":
	case "none", "":
		v.Lanes = Cell{Value: "0", Class: "muted"}
	default:
		v.Lanes.Class = "muted"
		v.Lanes.Note = notes.note("Lane list is " + words(l.Lanes.Availability) + ".")
	}
	laneBurn := muted
	if l.Lanes.Usage != "reported" && len(l.Lanes.Items) > 0 {
		laneBurn = Cell{Value: dash, Class: "muted", Note: notes.note("No harness reports a lane's own usage yet; the loop's figure covers its lanes.")}
	}
	for i, lane := range l.Lanes.Items {
		name := "#" + strconv.Itoa(lane.Number)
		if lane.Title != "" {
			name += " " + lane.Title
		}
		lv := LaneView{
			Name:  name,
			State: Cell{Value: lane.Phrase, Class: stateClass(laneStates, lane.State)},
			Burn:  muted,
		}
		if i == 0 {
			lv.Burn = laneBurn
		}
		v.Items = append(v.Items, lv)
	}
	return v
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
