package studio

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	approvalLaneCleanup = "lane-cleanup"
	unlistedLoop        = "a loop not listed here"
)

type HistoryRow struct {
	ID     string
	Label  string
	About  string
	Name   string
	Href   string
	Tip    string
	Detail string
	Note   *Note
}

type MigrationView struct {
	Rows []MigrationRow
}

type MigrationRow struct {
	Label string
	Value string
	Note  *Note
}

type SignalView struct {
	ID    string
	Label string
	About string
	Value string
	Note  *Note
}

type LaneDiskView struct {
	Used        string
	Reclaimable string
	Note        *Note
}

func buildHistory(l Loop, listed map[string]Loop, now time.Time, notes *noteSet) []HistoryRow {
	var rows []HistoryRow
	if c := l.ContinuedIn; c != nil {
		row := historyRow(c.Key, l.Key, listed)
		row.ID, row.Label, row.About = "later", "Later loop", "the later loop"
		if c.At != nil && !c.At.IsZero() {
			row.Detail = joinNonEmpty(" · ", row.Detail, age(now, *c.At)+" ago")
		}
		row.Note = notes.note("The work of this loop carries on there. Do not resume this one.")
		rows = append(rows, row)
	}
	if g := l.Lineage; g != nil && g.Count > 0 {
		row := historyRow(g.From, l.Key, listed)
		row.ID, row.Label, row.About = "earlier", "Earlier loop", "the earlier loop"
		text := "This loop continues that one."
		if g.Count > 1 {
			row.Detail = joinNonEmpty(" · ", row.Detail, strconv.Itoa(g.Count)+" earlier in all")
			text = "This loop continues that one, the latest of " + strconv.Itoa(g.Count) + " earlier loops of the same work."
		}
		row.Note = notes.note(text)
		rows = append(rows, row)
	}
	return rows
}

func historyRow(key, own string, listed map[string]Loop) HistoryRow {
	l, ok := listed[key]
	if !ok || key == "" || key == own {
		return HistoryRow{Name: unlistedLoop}
	}
	return HistoryRow{Name: l.Name, Detail: l.Distinct, Tip: twinTip(l), Href: "?loop=" + url.QueryEscape(key)}
}

func buildMigration(r *MigrationReview, now time.Time, notes *noteSet) *MigrationView {
	if r == nil || r.Availability != "available" || r.Counts == nil || r.Counts.Unfinished <= 0 {
		return nil
	}
	c := r.Counts
	about := notes.note("Assignments declared for the lanes an earlier coordinator started itself; their own lanes are not counted. It is a saved checklist: it does not show which lanes work now or that the move was completed, and dormant work may be intentional.")
	v := &MigrationView{Rows: []MigrationRow{
		{Label: "Unfinished", Value: strconv.Itoa(c.Unfinished) + " of " + strconv.Itoa(c.Assignments), Note: about},
		{Label: "Dormant", Value: strconv.Itoa(c.Dormant)},
		{Label: "Unresolved", Value: strconv.Itoa(c.Unresolved)},
		{Label: "Direct lanes seen", Value: strconv.Itoa(c.DirectLanes)},
		{Label: "Not in the lane list", Value: strconv.Itoa(c.AbsentAssignments)},
	}}
	if r.ObservedAt != nil && !r.ObservedAt.IsZero() {
		v.Rows = append(v.Rows, MigrationRow{Label: "Last read", Value: age(now, *r.ObservedAt) + " ago"})
	}
	return v
}

func buildSignals(l Loop, now time.Time, notes *noteSet) []SignalView {
	var out []SignalView
	permission := SignalView{ID: "permission", Label: "Permission request", About: "the permission request"}
	switch l.PermissionHistory {
	case "permission_observed":
		permission.Value = "seen this turn"
		permission.Note = notes.note("The runner saw a permission request during this turn. No request is saved for a reply. Cancellation delivery and the turn result are unknown.")
		out = append(out, permission)
	case "unavailable":
		permission.Value = "unknown"
		permission.Note = notes.note("Permission history for this turn is unavailable.")
		out = append(out, permission)
	}
	if w := l.SessionpipeWake; w != nil {
		wake := SignalView{ID: "sessionpipe-wake", Label: "Sessionpipe wake", About: "the Sessionpipe wake", Value: "running"}
		text := "The agent has not finished answering a wake, so the next one waits."
		switch {
		case w.Held:
			wake.Value, text = "next one held", "The next wake is held."
			if w.Until != nil && !w.Until.IsZero() && w.Until.After(now) {
				wake.Value += " for " + until(now, *w.Until)
			}
		case w.Since != nil && !w.Since.IsZero():
			wake.Value += " for " + age(now, *w.Since)
		}
		wake.Note = notes.note(firstNonEmpty(sentence(w.Text), text))
		out = append(out, wake)
	}
	return out
}

func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	first, size := utf8.DecodeRuneInString(s)
	s = string(unicode.ToUpper(first)) + s[size:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

func buildLaneDisk(d *LaneDisk, now time.Time, notes *noteSet) *LaneDiskView {
	if d == nil || d.Used == "" || d.Reclaimable == "" {
		return nil
	}
	text := "Added up from the pending cleanup requests of " + plural(d.Loops, "loop") + "; lanes of other loops are not in it."
	if !d.MeasuredAt.IsZero() {
		text += " Measured " + age(now, d.MeasuredAt) + " ago."
	}
	return &LaneDiskView{Used: d.Used, Reclaimable: d.Reclaimable, Note: notes.note(text)}
}

var cleanupAmount = regexp.MustCompile(`^Free ((?:[1-9][0-9]*(?:\.[0-9]+)?) (?:KiB|MiB|GiB)) from `)

func cleanupLabel(summary string) string {
	if m := cleanupAmount.FindStringSubmatch(summary); m != nil {
		return "Frees " + m[1] + " of disk space"
	}
	return "Frees disk space"
}
