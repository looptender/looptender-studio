package studio

import (
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

func ptr[T any](v T) *T { return &v }

func TestDurationWords(t *testing.T) {
	cases := map[time.Duration]string{
		4 * time.Second:  "4s",
		90 * time.Second: "1m",
		59 * time.Minute: "59m",
		47 * time.Hour:   "47h",
		50 * time.Hour:   "2d",
	}
	for d, want := range cases {
		if got := duration(d); got != want {
			t.Errorf("duration(%v) = %q, want %q", d, got, want)
		}
	}
	if got := until(testNow, testNow.Add(-time.Minute)); got != "now" {
		t.Errorf("past reset = %q, want now", got)
	}
}

func TestBurnAndPercentText(t *testing.T) {
	cases := map[float64]string{0: "0%/h", 0.4: "0.4%/h", 9: "9%/h", 9.6: "10%/h"}
	for p, want := range cases {
		if got := burnText(p); got != want {
			t.Errorf("burnText(%v) = %q, want %q", p, got, want)
		}
	}
	if got := pctText(63.6); got != "64%" {
		t.Errorf("pctText = %q", got)
	}
}

func account(windows ...Window) Account {
	return Account{Label: "acct", Provider: "p", State: "reported", Windows: windows, Loops: []string{}}
}

func window(name string, used float64, resetIn time.Duration, burn *Burn) Window {
	return Window{Name: name, UsedPercent: ptr(used), ResetsAt: ptr(testNow.Add(resetIn)), Burn: burn}
}

func projectedBurn(rate float64, exhaustIn time.Duration, beforeReset bool) *Burn {
	return &Burn{State: "projected", PercentPerHour: ptr(rate), ExhaustsAt: ptr(testNow.Add(exhaustIn)), BeforeReset: ptr(beforeReset)}
}

func TestAccountShowsHighestRateAndFirstWindowToRunOut(t *testing.T) {
	a := account(
		window("5h", 64, 2*time.Hour, projectedBurn(9, 4*time.Hour, false)),
		window("week", 38, 72*time.Hour, projectedBurn(1.2, 52*time.Hour, true)),
	)
	v := buildAccount(a, []string{"5h", "week"}, testNow, &noteSet{})
	if v.Burn.Value != "9%/h" {
		t.Errorf("burn = %q, want the highest rate 9%%/h", v.Burn.Value)
	}
	if v.RunsOut.Value != "2d · week" || v.RunsOut.Class != "strong" {
		t.Errorf("runs out = %+v, want the week window that runs out before reset", v.RunsOut)
	}
	if v.Resets.Value != "2h" {
		t.Errorf("resets = %q, want the soonest reset", v.Resets.Value)
	}
}

func TestAccountThatOutlastsItsResetsIsCalm(t *testing.T) {
	a := account(window("5h", 10, 2*time.Hour, projectedBurn(3, 30*time.Hour, false)))
	v := buildAccount(a, []string{"5h"}, testNow, &noteSet{})
	if v.RunsOut.Value != "after reset" || v.RunsOut.Class != "muted" {
		t.Errorf("runs out = %+v, want a calm after reset", v.RunsOut)
	}
}

func TestMissingReadingIsADashWithItsReasonInANote(t *testing.T) {
	a := Account{Label: "grok-a", Provider: "grok-build", State: "unavailable", Text: "No usage reader for this provider yet.", Windows: []Window{}, Loops: []string{}}
	v := buildAccount(a, []string{"5h", "week"}, testNow, &noteSet{})
	for _, c := range v.Windows {
		if c.Value != dash {
			t.Errorf("window cell = %q, want a dash, never a zero", c.Value)
		}
	}
	if v.Read.Note == nil || v.Read.Note.Text != a.Text {
		t.Errorf("read note = %+v, want the core's reason", v.Read.Note)
	}
}

func TestSharedAccountWarningGoesToTheNote(t *testing.T) {
	a := account()
	a.Loops = []string{"one", "two"}
	a.Warning = "2 loops share this account."
	c := loopsCell(a, &noteSet{})
	if c.Value != "2" || c.Note == nil || c.Note.Text != a.Warning {
		t.Errorf("loops cell = %+v", c)
	}
}

func TestStateColoursFollowTheSchemaGroups(t *testing.T) {
	cases := map[string]string{
		"waiting_for_you":      "attn",
		"checks_failing":       "warn",
		"waiting_on_limit":     "limit",
		"supervising":          "good",
		"paused":               "calm",
		"some_future_state":    "calm",
		"not_checked_recently": "warn",
	}
	for state, want := range cases {
		if got := stateClass(stateGroups, state); got != want {
			t.Errorf("%s: class %q, want %q", state, got, want)
		}
	}
}

func TestBoardSplitsRestingLoopsAndNotesLaneUsage(t *testing.T) {
	snap := Snapshot{
		SchemaVersion: 1,
		ReadAt:        testNow.Add(-4 * time.Second),
		Complete:      false,
		Accounts:      AccountsPart{Items: []Account{account(window("5h", 50, time.Hour, projectedBurn(6, 8*time.Hour, false)))}},
		Loops: []Loop{
			{Key: "a", Name: "example-a", State: "supervising", Phrase: "Supervising", Account: "acct", Lanes: LanesPart{Availability: "available", Usage: "not_reported", Items: []Lane{{Number: 1, State: "working", Phrase: "Working", Title: "docs"}}}},
			{Key: "b", Name: "example-b", State: "off", Phrase: "Off", Inactive: true},
			{Key: "c", Name: "example-c", State: "archived", Phrase: "Archived", Archived: true},
		},
	}
	b := buildBoard(snap, testNow)
	if len(b.Loops) != 1 || len(b.Resting) != 2 {
		t.Fatalf("loops %d, resting %d; want 1 and 2", len(b.Loops), len(b.Resting))
	}
	if b.Partial == nil {
		t.Error("an incomplete read must say so")
	}
	if b.ReadAge != "4s" {
		t.Errorf("read age %q", b.ReadAge)
	}
	loop := b.Loops[0]
	if loop.Burn.Value != "6%/h" {
		t.Errorf("loop burn %q, want its account's rate", loop.Burn.Value)
	}
	if loop.Items[0].Name != "#1 docs" || loop.Items[0].Burn.Note == nil {
		t.Errorf("lane = %+v, want a name and a note that lane usage is not reported", loop.Items[0])
	}
}

func TestTopBurnTileKeepsTheAccountNameWhole(t *testing.T) {
	snap := Snapshot{Accounts: AccountsPart{Items: []Account{
		account(window("5h", 40, time.Hour, projectedBurn(3, 20*time.Hour, false))),
	}}}
	tiles := buildTiles(snap, &noteSet{})
	top := tiles[len(tiles)-1]
	if top.Label != "top burn" || top.Sub != "acct" || top.Value != "3%/h" {
		t.Errorf("top burn tile = %+v", top)
	}
}

func TestWindowWithoutReadingIsADash(t *testing.T) {
	if c := windowCell(Window{Name: "5h"}); c.Value != dash || c.Note != nil {
		t.Errorf("cell = %+v, want a plain dash", c)
	}
}

func TestNeedOffersResumeOnly(t *testing.T) {
	n := buildNeed(Need{Key: "k", Loop: "example", Kind: "waiting", Waiting: "asked", Reason: "r", Since: ptr(testNow.Add(-41 * time.Hour)), Actions: []string{"stop", "resume"}}, testNow)
	if len(n.Actions) != 1 || n.Actions[0].Action != "resume" {
		t.Errorf("actions = %+v, want resume only", n.Actions)
	}
	if n.Label != "asked you" || n.Age != "41h" {
		t.Errorf("need = %+v", n)
	}
}
