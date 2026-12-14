package studio

import (
	"strings"
	"time"
)

type AwayState struct {
	Active     bool             `json:"active"`
	ID         string           `json:"id,omitempty"`
	Level      string           `json:"level,omitempty"`
	Extras     []string         `json:"extras,omitempty"`
	Scope      []string         `json:"scope,omitempty"`
	Since      time.Time        `json:"since,omitzero"`
	Until      time.Time        `json:"until,omitzero"`
	Ceiling    time.Time        `json:"ceiling,omitzero"`
	EndedAt    time.Time        `json:"endedAt,omitzero"`
	EndedBy    string           `json:"endedBy,omitempty"`
	Notice     string           `json:"notice,omitempty"`
	Unreadable bool             `json:"unreadable,omitempty"`
	Digest     *AwayDigestState `json:"digest,omitempty"`
}

type AwayDigestState struct {
	Every  string    `json:"every"`
	Sent   int       `json:"sent"`
	LastAt time.Time `json:"lastAt,omitzero"`
	Held   int       `json:"held"`
}

type AwayView struct {
	Active     bool
	ID         string
	Level      string
	Extras     string
	Scope      string
	Since      string
	SinceISO   string
	End        string
	EndISO     string
	Latest     string
	Unreadable bool
	Unnoticed  bool
	NextDigest string
}

const awayDigestsPerAbsence = 12

var awayDigestEvery = map[string]time.Duration{"1h": time.Hour, "2h": 2 * time.Hour, "4h": 4 * time.Hour, "8h": 8 * time.Hour}

func awayNextDigest(a *AwayState, now time.Time) time.Time {
	d := a.Digest
	if d == nil || d.Sent >= awayDigestsPerAbsence {
		return time.Time{}
	}
	every := awayDigestEvery[d.Every]
	if every == 0 {
		return time.Time{}
	}
	from := a.Since
	if !d.LastAt.IsZero() {
		from = d.LastAt
	}
	if from.IsZero() {
		return time.Time{}
	}
	next := from.Add(every)
	for _, end := range []time.Time{a.Until, a.Ceiling} {
		if !end.IsZero() && !next.Before(end) {
			return time.Time{}
		}
	}
	if !next.After(now) {
		return time.Time{}
	}
	return next
}

var awayLevelNames = map[string]string{"quiet": "Quiet", "routine": "Routine", "extended": "Extended", "unleashed": "Unleashed"}

func awayLevelName(level string) string {
	if n := awayLevelNames[level]; n != "" {
		return n
	}
	return level
}

const awayExtrasUntold = "extras not reported"

func awayExtrasText(level string, extras []string) string {
	switch {
	case level != "extended":
		return ""
	case len(extras) == 0:
		return awayExtrasUntold
	}
	names := make([]string, 0, len(extras))
	for _, x := range extras {
		names = append(names, strings.ReplaceAll(x, "-", " "))
	}
	return strings.Join(names, ", ")
}

func awayScopeText(scope []string) string {
	parts := make([]string, 0, len(scope))
	for _, s := range scope {
		kind, name, ok := strings.Cut(s, ":")
		switch {
		case !ok:
			parts = append(parts, s)
		case kind == "project":
			parts = append(parts, tidySlug(name, ""))
		default:
			parts = append(parts, "loop "+name)
		}
	}
	return strings.Join(parts, ", ")
}

func awayClock(t, now time.Time) string {
	t, now = t.Local(), now.Local()
	if t.Year() == now.Year() && t.YearDay() == now.YearDay() {
		return t.Format("15:04")
	}
	return t.Format("Mon 15:04")
}

func buildAwayView(a *AwayState, now time.Time) *AwayView {
	if a == nil {
		return nil
	}
	if a.Unreadable {
		return &AwayView{Unreadable: true}
	}
	if !a.Active {
		return &AwayView{Latest: a.ID}
	}
	v := &AwayView{Active: true, ID: a.ID, Level: awayLevelName(a.Level), Extras: awayExtrasText(a.Level, a.Extras), Scope: awayScopeText(a.Scope), Since: awayClock(a.Since, now), SinceISO: a.Since.UTC().Format(time.RFC3339), Unnoticed: a.Notice == "none_accepted" || a.Notice == "no_channel"}
	if next := awayNextDigest(a, now); !next.IsZero() {
		v.NextDigest = "next digest ~" + awayClock(next, now)
	}
	switch {
	case !a.Until.IsZero():
		v.End, v.EndISO = "until "+awayClock(a.Until, now), a.Until.UTC().Format(time.RFC3339)
	case !a.Ceiling.IsZero():
		v.End, v.EndISO = "until you're back", a.Ceiling.UTC().Format(time.RFC3339)
	default:
		v.End = "until you're back"
	}
	return v
}
