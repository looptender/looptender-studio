package studio

import (
	"slices"
	"strings"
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
	v := buildAccount(a, testNow, &noteSet{})
	if v.Burn.Value != "9%/h" {
		t.Errorf("burn = %q, want the highest rate 9%%/h", v.Burn.Value)
	}
	if v.RunsOut.Value != "2d · Week" || v.RunsOut.Class != "strong" {
		t.Errorf("runs out = %+v, want the week window that runs out before reset", v.RunsOut)
	}
	if v.Resets.Value != "2h" {
		t.Errorf("resets = %q, want the soonest reset", v.Resets.Value)
	}
}

func TestAccountThatOutlastsItsResetsIsCalm(t *testing.T) {
	a := account(window("5h", 10, 2*time.Hour, projectedBurn(3, 30*time.Hour, false)))
	v := buildAccount(a, testNow, &noteSet{})
	if v.RunsOut.Value != "after reset" || v.RunsOut.Class != "muted" {
		t.Errorf("runs out = %+v, want a calm after reset", v.RunsOut)
	}
}

func TestMissingReadingIsADashWithItsReasonInANote(t *testing.T) {
	a := Account{Label: "grok-a", Provider: "grok-build", State: "unavailable", Text: "No usage reader for this provider yet.", Windows: []Window{}, Loops: []string{}}
	v := buildAccount(a, testNow, &noteSet{})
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
	b := buildBoard(snap, testNow, "")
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
	if loop.Items[0].Name != "docs" || loop.Items[0].Burn.Note == nil {
		t.Errorf("lane = %+v, want a name and a note that lane usage is not reported", loop.Items[0])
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

func TestWakeLimitItemsComeFromTheCoreList(t *testing.T) {
	snap := Snapshot{
		Loops: []Loop{
			{Key: "k-near", Name: "Example near", InternalName: "example-near", State: "supervising", Account: "acct-a", Model: "model-x", Sends: &Sends{Used: 20, Max: 200}},
			{Key: "k-unlisted", Name: "example-unlisted", State: "supervising", Sends: &Sends{Used: 200, Max: 200}},
		},
		ToReview: []Review{{Key: "k-near", Loop: "example-near", Kind: "wake_limit", Reason: "It is close to its wake limit (20/200).", ThresholdPercent: 10}},
	}
	b := buildBoard(snap, testNow, "k-near")
	reviews := b.Reviews()
	if len(reviews) != 1 {
		t.Fatalf("to review = %+v, want only the item the core listed", reviews)
	}
	n := reviews[0]
	if n.Loop != "Example near" || n.RawLoop != "example-near" || n.Label != "near wake limit" || n.Reason != "It is close to its wake limit (20/200)." || n.Route != "acct-a · model-x" {
		t.Errorf("item = %+v", n)
	}
	if len(n.Actions) != 1 || n.Actions[0].Href != "?loop=k-near" || n.Actions[0].Action != "" {
		t.Errorf("action = %+v, want a link to the loop's detail and no change", n.Actions)
	}
	if w := b.Loops[0].Wakes; w == nil || w.Used != 20 || w.Class != "attn" || w.Note.Text != wakesHint {
		t.Errorf("listed loop's wakes = %+v, want the attention colour", w)
	}
	if b.Selected.Wakes.Class != "attn" {
		t.Errorf("detail wakes = %+v, want the attention colour", b.Selected.Wakes)
	}
	if w := b.Loops[1].Wakes; w == nil || w.Class != "" {
		t.Errorf("unlisted loop's wakes = %+v, want no colour", w)
	}
}

func TestACoreWithoutTheReviewListShowsNoWakeWarning(t *testing.T) {
	snap := Snapshot{Loops: []Loop{{Key: "k-near", Name: "example-near", State: "supervising", Sends: &Sends{Used: 199, Max: 200}}}}
	b := buildBoard(snap, testNow, "")
	if len(b.Reviews()) != 0 || b.Loops[0].Wakes.Class != "" {
		t.Errorf("to review = %+v, wakes = %+v; want no derived warning", b.Reviews(), b.Loops[0].Wakes)
	}
}

func TestAnUnknownReviewKindIsShownInPlainWords(t *testing.T) {
	snap := Snapshot{
		Loops: []Loop{{Key: "k-a", Name: "example-a", State: "supervising", Sends: &Sends{Used: 199, Max: 200}}},
		ToReview: []Review{
			{Key: "k-a", Loop: "example-a", Kind: "long_quiet_spell", Reason: "It has been quiet for two days."},
			{Key: "k-a", Loop: "example-a", Reason: "Have a look."},
		},
	}
	b := buildBoard(snap, testNow, "")
	reviews := b.Reviews()
	if len(reviews) != 2 {
		t.Fatalf("to review = %+v, want both items", reviews)
	}
	if n := reviews[0]; n.Label != "long quiet spell" || n.Reason != "It has been quiet for two days." || len(n.Actions) != 1 {
		t.Errorf("unknown kind = %+v", n)
	}
	if n := reviews[1]; n.Label != "worth a look" {
		t.Errorf("empty kind = %+v", n)
	}
	if b.Loops[0].Wakes.Class != "" {
		t.Errorf("wakes = %+v, want no colour from another kind", b.Loops[0].Wakes)
	}
}

func TestCadenceShowsHoldAndLimitByShape(t *testing.T) {
	cases := map[string]string{
		"good":  "on",
		"attn":  "gate",
		"limit": "lim",
		"warn":  "fail",
	}
	for class, mark := range cases {
		ticks := cadence(class, false)
		if len(ticks) != 11 || !slices.Contains(ticks, mark) {
			t.Errorf("%s: ticks %v, want an %q mark", class, ticks, mark)
		}
	}
	if ticks := cadence("calm", true); slices.ContainsFunc(ticks, func(s string) bool { return s != "off" }) {
		t.Errorf("resting loop ticks %v, want all off", ticks)
	}
}

func TestSelectedLoopHasDetailWithItsChanges(t *testing.T) {
	snap := Snapshot{Loops: []Loop{
		{Key: "a", Name: "example-a", State: "supervising", Account: "acct", Model: "model-x", Provider: "prov", Can: []string{"stop", "pause"}},
		{Key: "b", Name: "example-b", State: "waiting_for_you", Provider: "prov", Can: []string{"resume"}},
	}}
	b := buildBoard(snap, testNow, "a")
	if b.Selected == nil || b.Selected.Name != "example-a" || !b.Loops[0].Selected || b.Loops[1].Selected {
		t.Fatalf("selected = %+v", b.Selected)
	}
	if got := b.Selected.Route; !slices.Equal(got, []string{"acct", "model-x"}) {
		t.Errorf("route %v, want account and model", got)
	}
	if got := b.Loops[1].Route; !slices.Equal(got, []string{"prov"}) {
		t.Errorf("route %v, want the provider when no account or model", got)
	}
	var actions []string
	for _, a := range b.Selected.Actions {
		actions = append(actions, a.Action)
	}
	if !slices.Equal(actions, []string{"pause", "stop"}) {
		t.Errorf("actions %v", actions)
	}
	if buildBoard(snap, testNow, "missing").Selected != nil {
		t.Error("an unknown loop key must not open a detail")
	}
}

func TestUsageCardsKeepEveryAccount(t *testing.T) {
	warned := account(window("5h", 64, time.Hour, projectedBurn(9, 4*time.Hour, false)))
	warned.Warning = "runs out"
	none := Account{Label: "antigravity-a", Provider: "antigravity", State: "unavailable", Windows: []Window{}, Loops: []string{}}
	b := buildBoard(Snapshot{Accounts: AccountsPart{Items: []Account{warned, none}}}, testNow, "")
	if len(b.Usage) != 2 {
		t.Fatalf("usage cards %d, want 2", len(b.Usage))
	}
	if c := b.Usage[0]; !c.Reading || c.Windows[0].Bar.Width != 64 || c.Windows[0].Bar.Class != "attn" || c.Windows[0].Value != "64%" || c.Windows[0].Label != "5h" || !c.Windows[1].Empty {
		t.Errorf("card = %+v", c)
	}
	if c := b.Usage[1]; c.Reading || c.Label != "antigravity-a" || len(c.Windows) != 2 || c.Windows[0].Label != "No reading" || !c.Windows[1].Empty {
		t.Errorf("card = %+v, want no reading", c)
	}
	if got := b.NoReadingText(); got != "antigravity-a reports no usage reading yet." {
		t.Errorf("footnote %q", got)
	}
	b.NoReading = []string{"a", "b", "c"}
	if got := b.NoReadingText(); got != "a, b and c report no usage reading yet." {
		t.Errorf("footnote %q", got)
	}
}

func TestWindowBarFlagsARunOutBeforeReset(t *testing.T) {
	if b := windowBar(window("week", 38, time.Hour, projectedBurn(1, time.Hour, true))); b.Class != "attn" || b.Width != 38 {
		t.Errorf("bar = %+v", b)
	}
	if b := windowBar(window("5h", 120, time.Hour, nil)); b.Class != "limit" || b.Width != 100 {
		t.Errorf("bar = %+v", b)
	}
}

func TestEndedWindowIsMutedInsteadOfLiveLimit(t *testing.T) {
	w := window("5h", 100, -6*24*time.Hour, &Burn{State: "exhausted"})
	w.Ended = true
	if b := windowBar(w); b.Class != "ended" || b.Width != 0 {
		t.Errorf("ended window bar = %+v, want ended class", b)
	}
	if c := windowCell(w); c.Class != "muted ended" || !c.Ended || c.Value != "reset" {
		t.Errorf("ended window cell = %+v, want muted ended", c)
	}
	a := account(w)
	v := buildAccount(a, testNow, &noteSet{})
	if v.RunsOut.Value != dash {
		t.Errorf("ended window runs out = %+v, want dash", v.RunsOut)
	}
	if v.Windows[0].Value != "reset" || v.Windows[0].Age != "6d ago" {
		t.Errorf("ended account window = %+v, want reset and when", v.Windows[0])
	}
	card := usageCard(a, time.Now(), &noteSet{})
	if card.Windows[0].Bar.Class != "ended" || !card.Windows[0].Ended || card.Windows[0].Value != "reset" {
		t.Errorf("ended usage card = %+v, want ended bar and part", card)
	}
}

func TestAccountSurfacesFailedRefreshOnRow(t *testing.T) {
	a := account(window("5h", 100, -time.Hour, nil))
	a.ID = "acct-fail"
	a.CanReauth = true
	a.FailedRefreshAt = ptr(testNow.Add(-2 * time.Hour))
	a.FailedRefreshText = "Login expired."
	v := buildAccount(a, testNow, &noteSet{})
	if v.RefreshWarning != "Login expired. · 2h ago" {
		t.Errorf("refresh warning = %q, want Login expired. · 2h ago", v.RefreshWarning)
	}
	if !v.NeedsReauth {
		t.Errorf("expected NeedsReauth true for failed refresh with CanReauth")
	}
	a.CanReauth = false
	if buildAccount(a, testNow, &noteSet{}).NeedsReauth {
		t.Errorf("expected NeedsReauth false when CanReauth is false")
	}
	stale := account(window("5h", 10, time.Hour, nil))
	stale.ID = "acct-stale"
	stale.CanReauth = true
	stale.Freshness = "stale"
	if !buildAccount(stale, testNow, &noteSet{}).NeedsReauth {
		t.Errorf("expected NeedsReauth true for stale freshness with CanReauth")
	}
	healthy := account(window("5h", 10, time.Hour, nil))
	healthy.ID = "acct-ok"
	healthy.CanReauth = true
	healthy.Freshness = "fresh"
	if buildAccount(healthy, testNow, &noteSet{}).NeedsReauth {
		t.Errorf("expected NeedsReauth false for healthy account")
	}
}

func TestBuildBoardS5DetailAndBulkControls(t *testing.T) {
	now := testNow
	used := int64(10)
	limitMax := int64(10)
	snap := Snapshot{
		SchemaVersion: 2,
		ReadAt:        now,
		Complete:      true,
		Loops: []Loop{
			{
				Key: "k-1", Name: "example-one", State: "supervising", Phrase: "Supervising", Can: []string{"pause", "stop"},
				Limits:         []LoopLimit{{Label: "Send allowance", Phrase: "10 of 10 used", Used: &used, Max: &limitMax, Reached: true}},
				BuildFreshness: &BuildFreshness{State: "stale", Text: "Restart needed", Running: "v0.4", Installed: "v0.5"},
				Assignments:    &LoopAssignments{Availability: "available", Coverage: "complete", Revision: 2, Text: "All lanes tracked."},
				Repository:     &LoopRepository{Path: "~/work/app", URL: "javascript:alert(1)"},
				Lanes:          LanesPart{Availability: "none"},
			},
			{
				Key: "k-2", Name: "example-two", State: "archived", Phrase: "Archived", Archived: true, Ignored: true,
				Repository: &LoopRepository{URL: "https://github.com/example-org/example-app", Paths: []string{"~/work/a", "~/work/b"}},
				Lanes:      LanesPart{Availability: "none"},
			},
		},
	}
	b := buildBoard(snap, now, "k-1")
	if !b.CanBulk || !b.CanPauseAll || !b.CanStopAll {
		t.Fatalf("expected bulk controls enabled, got bulk=%v pause=%v stop=%v", b.CanBulk, b.CanPauseAll, b.CanStopAll)
	}
	if b.Selected == nil || len(b.Selected.Limits) != 1 || b.Selected.Limits[0].Class != "limit" {
		t.Fatalf("expected reached limit class, got %+v", b.Selected)
	}
	if b.Selected.BuildFreshness == nil || b.Selected.BuildFreshness.Class != "warn" {
		t.Fatalf("expected warn freshness class, got %+v", b.Selected.BuildFreshness)
	}
	if b.Selected.Repository == nil || b.Selected.Repository.URL != "" || b.Selected.Repository.Path != "~/work/app" {
		t.Fatalf("expected non-https URL rejected, got %+v", b.Selected.Repository)
	}
	if b.Selected.IgnoreAction == nil || b.Selected.IgnoreAction.Action != "ignore" {
		t.Fatalf("expected ignore action, got %+v", b.Selected.IgnoreAction)
	}
	b2 := buildBoard(snap, now, "k-2")
	if b2.Selected == nil || !b2.Selected.Ignored || b2.Selected.IgnoreAction == nil || b2.Selected.IgnoreAction.Action != "unignore" {
		t.Fatalf("expected ignored loop with unignore action, got %+v", b2.Selected)
	}
	if b2.Selected.Repository == nil || b2.Selected.Repository.URL != "https://github.com/example-org/example-app" || b2.Selected.Repository.LinkLabel != "example-org/example-app" {
		t.Fatalf("expected safe github repo link, got %+v", b2.Selected.Repository)
	}
}

func TestBoardNamesProvidersAndFoldsFinishedLanes(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	snap := Snapshot{SchemaVersion: 1, ReadAt: now, Complete: true,
		Accounts: AccountsPart{State: "available", Complete: true, Items: []Account{
			{Label: "example-razor", Provider: "antigravity", ProviderName: "Antigravity", State: "unavailable", Windows: []Window{}, Loops: []string{}},
			{Label: "Grok Build", Provider: "cursor", ProviderName: "Grok Build", State: "unavailable", Windows: []Window{}, Loops: []string{}},
			{Label: "example-old", Provider: "codex", State: "unavailable", Windows: []Window{}, Loops: []string{}},
		}},
		Loops: []Loop{
			{Key: "p", Name: "example-paused", State: "paused", Phrase: "Paused", Lanes: LanesPart{Availability: "stale", Usage: "not_reported", Items: []Lane{
				{Number: 1, State: "failed", Phrase: "Had failed", Title: "settings page", Reason: "Reported an error before the hold."},
				{Number: 2, State: "working", Phrase: "Was working"},
			}}},
			{Key: "w", Name: "example-live", State: "supervising", Phrase: "Supervising", Lanes: LanesPart{Availability: "available", Usage: "not_reported", Items: []Lane{
				{Number: 1, State: "working", Phrase: "Working", Title: "docs"},
				{Number: 2, State: "failed", Phrase: "Failed", Reason: "Its conversation reported an error."},
			}}},
		},
	}
	b := buildBoard(snap, now, "")
	if got := []string{b.Usage[0].Provider, b.Usage[1].Provider, b.Usage[2].Provider}; strings.Join(got, ",") != "Antigravity,,codex" {
		t.Errorf("usage providers = %q", got)
	}
	if got := []string{b.Accounts[0].Provider, b.Accounts[1].Provider}; strings.Join(got, ",") != "Antigravity," {
		t.Errorf("account providers = %q", got)
	}
	paused, live := b.Loops[0], b.Loops[1]
	if len(paused.Items) != 0 || len(paused.Folded) != 2 || paused.Folded[0].Name != "settings page" || paused.Folded[1].Name != "Lane 2" {
		t.Errorf("paused lanes = %+v / %+v", paused.Items, paused.Folded)
	}
	if paused.Folded[0].State.Note == nil || paused.Folded[0].State.Note.Text != "Reported an error before the hold." || paused.Lanes.Note == nil {
		t.Errorf("reasons = %+v, lanes = %+v", paused.Folded[0].State, paused.Lanes)
	}
	if len(live.Items) != 1 || live.Items[0].Name != "docs" || live.Items[0].Burn.Note == nil || len(live.Folded) != 1 {
		t.Errorf("live lanes = %+v / %+v", live.Items, live.Folded)
	}
}

func TestALaneListThatWasNotReadIsADashAndNeverZero(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	lane := []Lane{{Number: 1, State: "working", Phrase: "Working"}}
	for _, tc := range []struct {
		availability string
		items        []Lane
		omitted      int
		want, note   string
	}{
		{"unavailable", nil, 0, dash, "No lane list from the last check. Looptender's own lanes are on Work."},
		{"partial", nil, 0, dash, "No lane list from the last check. Looptender's own lanes are on Work."},
		{"a newer word", nil, 0, dash, "No lane list from the last check. Looptender's own lanes are on Work."},
		{"stale", nil, 0, dash, "No current lane list. Looptender's own lanes are on Work."},
		{"none", nil, 0, dash, ""},
		{"available", nil, 0, "0", ""},
		{"available", lane, 0, "1", ""},
		{"partial", lane, 2, "3", "Lane list is partial."},
		{"stale", lane, 0, "1", "Recorded at the last check before this loop was held."},
	} {
		got := buildLoop(Loop{Key: "k", Lanes: LanesPart{Availability: tc.availability, Items: tc.items, Omitted: tc.omitted}}, nil, nil, now, &noteSet{}).Lanes
		note := ""
		if got.Note != nil {
			note = got.Note.Text
		}
		if got.Value != tc.want || note != tc.note {
			t.Errorf("%s with %d lanes = %q, %q; want %q, %q", tc.availability, len(tc.items), got.Value, note, tc.want, tc.note)
		}
	}
}

func TestOverviewLanesShowTitleContextAndClickThrough(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	snap := Snapshot{SchemaVersion: 2, ReadAt: now, Complete: true,
		Accounts: AccountsPart{State: "available", Complete: true, Items: []Account{}},
		Loops: []Loop{
			{Key: "k-api", Name: "Example API", State: "supervising", Phrase: "Supervising", Lanes: LanesPart{Availability: "available", Usage: "not_reported", Items: []Lane{
				{Number: 1, State: "working", Phrase: "Working", Title: "usage reading"},
				{Number: 2, State: "failed", Phrase: "Failed", Title: "quota sync", Reason: "Its conversation reported an error at the loop's last check."},
				{Number: 3, State: "working", Phrase: "Working"},
			}}},
		},
		Work: &WorkPart{
			Availability: "available",
			Usage:        "not_reported",
			PullRequests: "not_reported",
			Items: []WorkItem{{
				Loop: "k-api",
				Lanes: []WorkLane{
					{ID: "usage-reading", Kind: "native", Name: "usage reading", Harness: "codex", State: "working", Phrase: "Working"},
					{ID: "bb-1", Kind: "bb", Name: "usage reading", Harness: "bb", State: "working", Phrase: "Working"},
				},
			}},
		},
	}
	b := buildBoard(snap, now, "")
	if len(b.Loops) != 1 {
		t.Fatalf("loops = %d", len(b.Loops))
	}
	loop := b.Loops[0]
	if len(loop.Items) != 2 || len(loop.Folded) != 1 {
		t.Fatalf("items=%d folded=%d", len(loop.Items), len(loop.Folded))
	}
	if loop.Items[0].Name != "usage reading" || loop.Items[0].Href != "work?lane=bb-1&loop=k-api" || strings.Contains(loop.Items[0].Context, "Codex") {
		t.Errorf("a BB lane matched a native lane with the same title instead of its own row: %+v", loop.Items[0])
	}
	if loop.Items[1].Name != "Lane 3" || loop.Items[1].Href != "?loop=k-api" || loop.Items[1].Context != "" {
		t.Errorf("redacted fallback lane = %+v", loop.Items[1])
	}
	if loop.Folded[0].Name != "quota sync" || loop.Folded[0].Href != "?loop=k-api" || loop.Folded[0].Context != "" || loop.Folded[0].State.Note == nil || !strings.Contains(loop.Folded[0].State.Note.Text, "reported an error") {
		t.Errorf("folded failed lane = %+v", loop.Folded[0])
	}
}

func TestBuildBoardMapsRoutingOrderReserveAndLoopRoutePin(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	snap := Snapshot{
		SchemaVersion: SchemaVersion,
		ReadAt:        now,
		Complete:      true,
		Accounts: AccountsPart{
			State:             "available",
			Complete:          true,
			DefaultRouteOrder: true,
			Items: []Account{
				{ID: "a1", Label: "claude-a", Provider: "claude-code", State: "reported", ReservePercent: 25},
				{ID: "a2", Label: "codex-a", Provider: "codex", State: "reported", ReservePercent: 73},
			},
		},
		Loops: []Loop{
			{Key: "k-1", Name: "example-api", State: "supervising", Phrase: "Supervising", RouteMode: "standard", RouteCan: []string{"own"}},
			{Key: "k-2", Name: "example-docs", State: "supervising", Phrase: "Supervising", RouteMode: "own", RouteCan: []string{"follow_standard"}},
		},
	}
	b := buildBoard(snap, now, "k-1")
	if !b.RouteOrder.Linked {
		t.Fatal("want the route order linked")
	}
	if len(b.Accounts) != 2 {
		t.Fatalf("accounts = %d", len(b.Accounts))
	}
	if b.Accounts[0].ID != "a1" || b.Accounts[0].ReservePercent != 25 {
		t.Errorf("first account = %+v", b.Accounts[0])
	}
	if b.Accounts[1].ID != "a2" || b.Accounts[1].ReservePercent != 50 {
		t.Errorf("second account = %+v", b.Accounts[1])
	}
	if b.Selected == nil || b.Selected.RouteModeLabel != "Follows default route order" || len(b.Selected.RouteActions) != 1 || b.Selected.RouteActions[0].Action != "own" {
		t.Errorf("selected loop route = %+v", b.Selected)
	}
	if b.Loops[1].RouteModeLabel != "Pinned to own route list" || len(b.Loops[1].RouteActions) != 1 || b.Loops[1].RouteActions[0].Action != "follow_standard" {
		t.Errorf("second loop route = %+v", b.Loops[1])
	}
}

func TestBuildHostNoticeQuietWhenHealthyAndShownOnWarningOrCritical(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	okSnap := Snapshot{
		SchemaVersion: SchemaVersion,
		ReadAt:        now,
		Complete:      true,
		Host: &HostNotice{
			Level:   "ok",
			Session: "available",
			Load:    HostLoad{Level: "ok"},
			Disk:    HostDisk{Level: "ok"},
			Notices: []string{},
		},
	}
	if b := buildBoard(okSnap, now, ""); b.HostNotice != nil {
		t.Fatalf("healthy host should stay quiet, got %+v", b.HostNotice)
	}
	warnSnap := okSnap
	warnSnap.Host = &HostNotice{
		Level:   "warning",
		Message: "This computer is busy.",
		Session: "available",
		Load:    HostLoad{Level: "high"},
		Disk:    HostDisk{Level: "ok"},
		Notices: []string{"This computer is busy."},
	}
	wb := buildBoard(warnSnap, now, "")
	if wb.HostNotice == nil || wb.HostNotice.Class != "attn" || wb.HostNotice.Message != "This computer is busy." {
		t.Fatalf("warning host notice = %+v", wb.HostNotice)
	}
	critSnap := okSnap
	critSnap.Host = &HostNotice{
		Level:   "critical",
		Message: "Disk nearly full.",
		Session: "available",
		Load:    HostLoad{Level: "ok"},
		Disk:    HostDisk{Level: "critical"},
		Notices: []string{"Disk nearly full."},
	}
	cb := buildBoard(critSnap, now, "")
	if cb.HostNotice == nil || cb.HostNotice.Class != "warn" || cb.HostNotice.Title != "Host alert" {
		t.Fatalf("critical host notice = %+v", cb.HostNotice)
	}
}

func TestBuildSchedulesFromDoc(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	next := now.Add(2 * time.Hour)
	doc := SchedulesDoc{
		SchemaVersion: SchemaVersion,
		ReadAt:        now,
		Executor:      "recent",
		Caps:          ScheduleCaps{MaxConcurrent: 1, MinSpacingMinutes: 15, MaxPerDay: 96},
		Schedules: []ScheduleItem{
			{
				ID:           "morning-digest",
				Name:         "Morning digest",
				Enabled:      true,
				State:        "enabled",
				Revision:     "r0123456789abcdef",
				Trigger:      ScheduleTrigger{Kind: "cron", Cron: "0 9 * * 1-5", Summary: "0 9 * * 1-5 (UTC)"},
				NextRunAt:    &next,
				NextRunBasis: "cron",
				Caps:         ScheduleItemCaps{RunsLast24h: 2, MaxPerDay: 96},
				Target:       ScheduleTarget{ProviderName: "Claude Code", Model: "claude-sonnet-5-5", Loop: "example-docs"},
				Can:          []string{"disable"},
			},
		},
	}
	v := buildSchedulesFromDoc(doc, now)
	if v.ExecutorClass != "good" || len(v.Items) != 1 {
		t.Fatalf("schedules view = %+v", v)
	}
	item := v.Items[0]
	if item.StateLabel != "Enabled" || item.NextRunText != "in 2h" || item.TargetLoop != "example-docs" || !item.CanDisable || item.CanEnable {
		t.Fatalf("schedule item view = %+v", item)
	}
}

func TestStaleReadingIsFadedWithItsAgeAndNoVerdict(t *testing.T) {
	a := account(window("week", 100, 42*time.Hour, &Burn{State: "exhausted"}))
	a.ID = "acct-frozen"
	a.ObservedAt = ptr(testNow.Add(-70 * time.Minute))
	a.Stale = true
	a.FailedRefreshText = "The selected CLI context does not expose subscription quota."
	a.Updates = &AccountUpdates{State: "not_running", Reason: "program_missing", Label: "program missing", Text: "The selected program is no longer there."}
	v := buildAccount(a, testNow, &noteSet{})
	if !v.Stale || v.Updating != "not updating · program missing" {
		t.Fatalf("stale=%v updating=%q", v.Stale, v.Updating)
	}
	if v.UpdatingNote == nil || !strings.Contains(v.UpdatingNote.Text, "no longer there") || !strings.Contains(v.UpdatingNote.Text, "subscription quota") {
		t.Fatalf("note = %+v", v.UpdatingNote)
	}
	if v.RefreshWarning != "" {
		t.Fatalf("refresh warning shown twice: %q", v.RefreshWarning)
	}
	w := v.Windows[0]
	if w.Value != "100%" || w.Class != "stale" || w.Age != "1h old" || w.Bar == nil || w.Bar.Class != "stale" {
		t.Fatalf("window = %+v bar=%+v", w, w.Bar)
	}
	if v.RunsOut.Value != dash || v.Burn.Value != dash || strings.Contains(v.RunsOut.Value, "used up") {
		t.Fatalf("verdict drawn from a stale reading: burn=%+v runsOut=%+v", v.Burn, v.RunsOut)
	}
	if v.Read.Class != "stale" || v.Read.Value != "1h" {
		t.Fatalf("read = %+v", v.Read)
	}
	if v.NeedsReview {
		t.Fatal("no review offered for a missing program")
	}
}

func TestNotUpdatingSelectionOffersReview(t *testing.T) {
	a := account(window("5h", 40, time.Hour, nil))
	a.ID = "acct-review"
	a.ObservedAt = ptr(testNow.Add(-time.Minute))
	a.Stale = true
	a.Updates = &AccountUpdates{State: "not_running", Reason: "needs_review", Label: "review needed", Action: "review_selection"}
	v := buildAccount(a, testNow, &noteSet{})
	if !v.NeedsReview || v.Updating != "not updating · review needed" {
		t.Fatalf("needsReview=%v updating=%q", v.NeedsReview, v.Updating)
	}
}

func TestNotUpdatingReasonOffersItsFix(t *testing.T) {
	cases := []struct {
		provider, name, action, label, title string
	}{
		{"claude-code", "claude-x", "use_current_program", "Use current Claude Code…", "Use current Claude Code for claude-x"},
		{"codex", "codex-x", "use_current_program", "Use current Codex…", "Use current Codex for codex-x"},
		{"claude-code", "claude-x", "keep_usage_updated", "Poll usage…", "Poll usage for claude-x"},
		{"codex", "codex-x", "check_sign_in", "Check sign-in…", "Check sign-in for codex-x"},
	}
	for _, c := range cases {
		a := account(window("week", 100, time.Hour, &Burn{State: "exhausted"}))
		a.ID, a.Label, a.Provider = "acct-fix", c.name, c.provider
		a.ObservedAt = ptr(testNow.Add(-time.Hour))
		a.Stale = true
		a.Updates = &AccountUpdates{State: "not_running", Reason: "r", Label: "r", Action: c.action}
		v := buildAccount(a, testNow, &noteSet{})
		if v.FixAction != c.action || v.FixLabel != c.label || v.FixTitle != c.title || v.NeedsReview {
			t.Fatalf("%s: %+v", c.action, v)
		}
	}
	a := account(window("week", 40, time.Hour, nil))
	a.ID = "acct-fix"
	a.Stale = true
	a.ObservedAt = ptr(testNow.Add(-time.Hour))
	a.Updates = &AccountUpdates{State: "not_running", Reason: "quota_unavailable", Label: "no quota", Text: "Usage updates not running.", Fix: "Sign in again with claude auth login."}
	notes := &noteSet{}
	v := buildAccount(a, testNow, notes)
	if v.FixAction != "" || v.UpdatingNote == nil || !strings.Contains(v.UpdatingNote.Text, "Sign in again") {
		t.Fatalf("fix text missing: %+v %+v", v, v.UpdatingNote)
	}
}

func TestCurrentReadingKeepsItsVerdict(t *testing.T) {
	a := account(window("week", 100, 42*time.Hour, &Burn{State: "exhausted"}))
	a.ObservedAt = ptr(testNow.Add(-5 * time.Minute))
	a.Updates = &AccountUpdates{State: "running"}
	v := buildAccount(a, testNow, &noteSet{})
	if v.Stale || v.Updating != "" || v.RunsOut.Value != "used up" || v.Windows[0].Class != "limit" {
		t.Fatalf("current reading changed: %+v", v)
	}
	c := usageCard(a, time.Now(), &noteSet{})
	if c.Windows[0].Bar.Class == "stale" {
		t.Fatal("current usage card faded")
	}
	a.Stale = true
	if c := usageCard(a, time.Now(), &noteSet{}); c.Windows[0].Bar.Class != "stale" || c.Windows[0].Class != "stale" {
		t.Fatalf("stale usage card = %+v", c)
	}
}

func TestNotUpdatingCountLeavesRetryingRowsOut(t *testing.T) {
	stopped := account(window("5h", 40, time.Hour, nil))
	stopped.Label, stopped.Stale = "stopped", true
	stopped.ObservedAt = ptr(testNow.Add(-2 * time.Hour))
	stopped.Updates = &AccountUpdates{State: "not_running", Label: "program missing"}
	retrying := account(window("5h", 40, time.Hour, nil))
	retrying.Label, retrying.Stale = "retrying", true
	retrying.ObservedAt = ptr(testNow.Add(-2 * time.Hour))
	retrying.Updates = &AccountUpdates{State: "retrying", Label: "last read failed"}
	b := buildBoard(Snapshot{Accounts: AccountsPart{Items: []Account{stopped, retrying}}}, testNow, "")
	if b.NotUpdating != 1 {
		t.Fatalf("not updating = %d, want 1", b.NotUpdating)
	}
}

func TestUpdateCountsAddUpAndKeepUnknownApart(t *testing.T) {
	running := account(window("5h", 40, time.Hour, nil))
	running.Updates = &AccountUpdates{State: "running"}
	stopped := account(window("5h", 40, time.Hour, nil))
	stopped.Updates = &AccountUpdates{State: "not_running", Label: "program missing"}
	none := account()
	none.Updates = &AccountUpdates{State: "none", Label: "no usage reading"}
	unknown := account()
	unknown.Updates = &AccountUpdates{State: "unknown"}
	missing := account()
	b := buildBoard(Snapshot{Accounts: AccountsPart{Items: []Account{running, stopped, none, unknown, missing}}}, testNow, "")
	if b.Updating != 1 || b.NotUpdating != 1 || b.CannotUpdate != 1 || b.UpdatesUnknown != 2 {
		t.Fatalf("updating %d, not updating %d, can't update %d, unknown %d", b.Updating, b.NotUpdating, b.CannotUpdate, b.UpdatesUnknown)
	}
}

func TestWindowsAreLabelledByWhatTheyAreTightestFirst(t *testing.T) {
	a := account(
		window("Other 5h", 0, 4*time.Hour, nil),
		window("Gemini 5h", 99, 2*time.Hour, nil),
		window("Gemini week", 41, 72*time.Hour, nil),
		window("Other week", 7, 96*time.Hour, nil),
	)
	c := usageCard(a, time.Now(), &noteSet{})
	if len(c.Windows) != 2 || c.Windows[0].Label != "Gemini 5h" || c.Windows[0].Value != "99%" || c.Windows[1].Label != "Gemini week" {
		t.Fatalf("card = %+v, want Gemini 5h then Gemini week", c.Windows)
	}
	if c.Windows[0].Tip == nil || c.Windows[0].Tip.Text != "5-hour window for Gemini models" {
		t.Errorf("tip = %+v", c.Windows[0].Tip)
	}
	v := buildAccount(a, testNow, &noteSet{})
	if v.Windows[0].Label != "Tightest" || v.Windows[0].Name != "Gemini 5h" || v.Windows[1].Label != "Next" || v.Windows[1].Name != "Gemini week" {
		t.Errorf("account columns = %+v", v.Windows)
	}
	for name, want := range map[string]string{
		"5h":           "5-hour window",
		"Week":         "Weekly window",
		"Month":        "Monthly window",
		"Other week":   "Weekly window for other models",
		"Opus week":    "Weekly window for Opus models",
		"primary":      "Primary window",
		"daily_spend":  "Daily spend window",
		"":             "Usage window",
		"window":       "Window",
		"Spend window": "Spend window",
	} {
		if got := windowPhrase(name); got != want {
			t.Errorf("windowPhrase(%q) = %q, want %q", name, got, want)
		}
	}
	if windowLabel("primary") != "Primary" {
		t.Error("an older core's window name is not title-cased")
	}
}

func TestNeedsShowTheLoopsDisplayNameRouteAndNoteAge(t *testing.T) {
	snap := Snapshot{
		Loops: []Loop{{Key: "k-coord", Name: "Example · Coordinator", State: "waiting_for_you", NeedsYou: true, Account: "claude-a", Model: "claude-opus-5-5", Reason: "Asked a person."}},
		NeedsYou: []Need{
			{Key: "k-coord", Loop: "example-coordinator-2", Kind: "waiting", Waiting: "asked", Reason: "Asked a person.", Since: ptr(testNow.Add(-72 * time.Hour)), Actions: []string{"resume"}},
			{Key: "k-coord", Loop: "example-coordinator-2", Kind: "handoff_approval", ApprovalID: "ap-1", Reason: "Hand off."},
		},
	}
	b := buildBoard(snap, testNow, "k-coord")
	for _, n := range b.Needs {
		if n.Loop != "Example · Coordinator" || n.RawLoop != "example-coordinator-2" || n.Route != "claude-a · claude-opus-5-5" {
			t.Errorf("need = %+v, want the display name, raw name aside and route", n)
		}
	}
	if len(b.Reviews()) != 1 || !b.Reviews()[0].Approval || needsYouCount(snap) != 1 {
		t.Errorf("reviews = %+v needs you = %d, want only the approval listed and one loop needing you", b.Reviews(), needsYouCount(snap))
	}
	if b.Selected == nil || b.Selected.NoteAge != "3d" {
		t.Errorf("selected = %+v, want the note's age", b.Selected)
	}
}

func TestLoopMoveShowsTargetsWaitingAndOutcomeFromCore(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	l := Loop{Key: "k-example", Name: "Example", MoveTo: []MoveTarget{
		{ID: "example-thread", Mode: "new_thread"},
		{ID: "example-place", Mode: "in_place"},
		{ID: "example-own", Mode: "own_session"},
		{ID: "example-future", Mode: "teleport"},
	}, MoveWaiting: &MoveWaiting{Route: "example-own", From: "primary", RequestedAt: now.Add(-2 * time.Minute), Text: "Waits for the loop's next check."},
		MoveOutcome: &MoveOutcome{Route: "example-place", Outcome: "failed", Reason: "failed", Text: "The move failed; the loop's log has the error.", At: now.Add(-5 * time.Minute)}}
	v := buildLoop(l, nil, nil, now, &noteSet{})
	if len(v.MoveTargets) != 3 || v.MoveTargets[0].ModeLabel != "Starts a new BB thread" || v.MoveTargets[1].ModeLabel != "Switches this thread in place" || v.MoveTargets[2].ModeLabel != "Briefs its own session" {
		t.Fatalf("targets = %+v", v.MoveTargets)
	}
	if v.MoveWaiting == nil || v.MoveWaiting.Route != "example-own" || v.MoveWaiting.Text != "Waits for the loop's next check." || v.MoveWaiting.Dropping || v.MoveWaiting.Age != "2m" {
		t.Fatalf("waiting = %+v", v.MoveWaiting)
	}
	if o := v.MoveOutcome; o == nil || o.Label != "Failed" || o.Class != "warn" || o.Route != "example-place" || o.Text != "The move failed; the loop's log has the error." || o.Age != "5m" {
		t.Fatalf("outcome = %+v", o)
	}
	for outcome, label := range map[string]string{"moved": "Moved", "not_moved": "Not moved", "held": "Held for you", "refused": "Dropped"} {
		l.MoveOutcome = &MoveOutcome{Outcome: outcome, Text: "x", At: now}
		if v := buildLoop(l, nil, nil, now, &noteSet{}); v.MoveOutcome == nil || v.MoveOutcome.Label != label {
			t.Errorf("%s: %+v", outcome, v.MoveOutcome)
		}
	}
	l.MoveOutcome = &MoveOutcome{Outcome: "unheard_of", Text: "x", At: now}
	if v := buildLoop(l, nil, nil, now, &noteSet{}); v.MoveOutcome != nil {
		t.Errorf("an unknown outcome is shown: %+v", v.MoveOutcome)
	}
	l.MoveOutcome = &MoveOutcome{Outcome: "refused", Reason: "check_held", Text: "example-place is not capitalised by Studio", At: now}
	if v := buildLoop(l, nil, nil, now, &noteSet{}); v.MoveOutcome == nil || v.MoveOutcome.Text != "example-place is not capitalised by Studio" {
		t.Errorf("core's text is changed: %+v", v.MoveOutcome)
	}
	l.MoveWaiting = &MoveWaiting{RequestedAt: now.Add(-40 * time.Minute), Drop: "expired", Text: "It has waited more than 30 minutes, so the next check drops it."}
	if v := buildLoop(l, nil, nil, now, &noteSet{}); v.MoveWaiting == nil || !v.MoveWaiting.Dropping || v.MoveWaiting.Route != "" || v.MoveWaiting.Text != l.MoveWaiting.Text {
		t.Errorf("a waiting move without a route or with a drop: %+v", v.MoveWaiting)
	}
}

func TestLoopSessionShowsTurnIDAndOnlyLaunchableApps(t *testing.T) {
	l := Loop{Key: "k-example", Name: "Example"}
	s := buildSession(Session{Key: "k-example", ID: "00000000-0000-4000-8000-0000000000aa", State: "saved", Turn: "not_running", Held: true, Hold: "paused", PersonOpen: true, Rule: "example rule", Ways: []OpenWay{
		{ID: "codex-app", Label: "Codex app", Kind: "app", Allowed: true, Launch: true, DefaultLoginOnly: true, Tried: true, Evidence: "tried", Command: "open codex://threads/x", Doc: "https://example.com/a"},
		{ID: "codex-terminal", Label: "Codex in a terminal", Kind: "terminal", Allowed: true, Launch: true, Evidence: "Documented", Command: "codex resume x", Doc: "https://example.com/b"},
		{ID: "claude-desktop", Label: "Claude desktop", Kind: "app", Withheld: true, Command: "claude --desktop --resume x", Doc: "https://example.com/c"},
		{ID: "", Label: "dropped"},
	}}, l)
	if s.TurnLabel != "No turn running" || s.ID == "" || !s.PersonOpen || !s.OfferHandBack || s.OfferPause || s.HoldLabel != "" || len(s.Ways) != 3 {
		t.Fatalf("session = %+v", s)
	}
	if w := s.Ways[0]; !w.Launch || !w.Copy || !w.Tried || w.KindLabel != "App" || !w.DefaultLoginOnly {
		t.Errorf("app way = %+v", w)
	}
	if w := s.Ways[1]; w.Launch || !w.Copy || w.Tried || w.KindLabel != "Terminal" {
		t.Errorf("a terminal way is never launched by Studio: %+v", w)
	}
	if w := s.Ways[2]; w.Launch || w.Copy || !w.Withheld || w.Command != "" {
		t.Errorf("a withheld way keeps its command: %+v", w)
	}
	s = buildSession(Session{State: "missing", Turn: "never_run", CanPause: true, Ways: []OpenWay{{ID: "x", Label: "X", Kind: "terminal", Command: "codex resume x", Note: "Pause it first."}}}, l)
	if w := s.Ways[0]; w.Command != "" || w.Copy || !w.Withheld {
		t.Errorf("a way not allowed now shows a command to copy: %+v", w)
	}
	if s.StateLabel != "No session saved yet" || !s.OfferPause || s.OfferHandBack || s.TurnLabel != "No turn yet" {
		t.Errorf("no session yet = %+v", s)
	}
	s = buildSession(Session{State: "saved", Turn: "sideways", Held: true, Hold: "awaiting user"}, l)
	if s.TurnLabel != "Turn unknown" || s.StateLabel != "Session saved" || s.HoldLabel != "for you · no wakes" || s.HoldChip != "Held" {
		t.Errorf("unknown turn, hidden ID or another hold = %+v", s)
	}
	inactive := buildSession(Session{CanPause: true, PersonOpen: true, Ways: []OpenWay{{ID: "a", Label: "A", Kind: "app", Allowed: true, Launch: true}}}, Loop{Key: "k", Inactive: true})
	if inactive.OfferPause || inactive.OfferHandBack || inactive.Ways[0].Launch {
		t.Errorf("an inactive loop offers changes: %+v", inactive)
	}
}

func TestLoopMoveToProviderFollowsCore(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	if v := buildLoop(Loop{Key: "k-example", Name: "Example", MoveToProvider: true}, nil, nil, now, &noteSet{}); !v.MoveToProvider {
		t.Error("core offers another provider but the view does not")
	}
	if v := buildLoop(Loop{Key: "k-example", Name: "Example"}, nil, nil, now, &noteSet{}); v.MoveToProvider {
		t.Error("the view offers another provider core did not")
	}
}

func TestPersonMovesShowCoresCountAndOfferRenewOnlyWhenNeeded(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		p     *PersonMoves
		shown bool
		renew bool
	}{
		{nil, false, false},
		{&PersonMoves{Used: 0, Max: 3}, false, false},
		{&PersonMoves{Used: 1, Max: 3}, true, false},
		{&PersonMoves{Used: 3, Max: 3}, true, true},
		{&PersonMoves{Max: 3, Unreadable: true}, true, true},
	} {
		v := buildLoop(Loop{Key: "k-example", Name: "Example", PersonMoves: c.p}, nil, nil, now, &noteSet{})
		if (v.PersonMoves != nil) != c.shown || (v.PersonMoves != nil && v.PersonMoves.Renew != c.renew) {
			t.Errorf("%+v: view = %+v", c.p, v.PersonMoves)
		}
	}
}

func TestScheduleCadenceIsSaidInWordsWhenItIsSimple(t *testing.T) {
	for _, c := range []struct {
		trigger ScheduleTrigger
		want    string
	}{
		{ScheduleTrigger{Cron: "0 9 * * 1-5", Timezone: "UTC"}, "Weekdays 09:00 UTC"},
		{ScheduleTrigger{Cron: "30 7 * * *"}, "Daily 07:30"},
		{ScheduleTrigger{Cron: "0 10 * * 1", Timezone: "UTC"}, "Mondays 10:00 UTC"},
		{ScheduleTrigger{Cron: "0 18 * * 0,6"}, "Weekends 18:00"},
		{ScheduleTrigger{Every: "6h"}, "Every 6h"},
		{ScheduleTrigger{Cron: "*/15 * * * *"}, ""},
		{ScheduleTrigger{Cron: "0 9 1 * *"}, ""},
		{ScheduleTrigger{Cron: "0 9 * * 1-3"}, ""},
		{ScheduleTrigger{Cron: "61 9 * * *"}, ""},
		{ScheduleTrigger{Cron: "0 9 * *"}, ""},
	} {
		if got := cadenceWords(c.trigger); got != c.want {
			t.Errorf("cadenceWords(%+v) = %q, want %q", c.trigger, got, c.want)
		}
	}
	iv := buildScheduleItemView(ScheduleItem{ID: "s", Trigger: ScheduleTrigger{Cron: "0 9 * * 1-5", Timezone: "UTC", Summary: "0 9 * * 1-5 (UTC)"}, Caps: ScheduleItemCaps{RunsLast24h: 1, MaxPerDay: 96}}, testNow)
	if iv.TriggerSummary != "Weekdays 09:00 UTC" || iv.TriggerDetail != "0 9 * * 1-5 (UTC)" || iv.CapsText != "1 run" {
		t.Errorf("schedule item = %q %q %q", iv.TriggerSummary, iv.TriggerDetail, iv.CapsText)
	}
}

func TestSessionHoldIsSaidAsWhoItWaitsFor(t *testing.T) {
	for _, c := range []struct{ hold, chip, text string }{
		{"awaiting user", "Held", "for you · no wakes"},
		{"paused", "Paused", "no wakes"},
		{"paused, awaiting user", "Paused", "held for you · no wakes"},
		{"stopped", "Held", "stopped · no wakes"},
	} {
		if chip, text := sessionHoldWords(c.hold); chip != c.chip || text != c.text {
			t.Errorf("sessionHoldWords(%q) = %q, %q; want %q, %q", c.hold, chip, text, c.chip, c.text)
		}
	}
}

func TestOverviewTellsSameNamedLanesApartAndLinksEachToItsOwnRow(t *testing.T) {
	now := time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)
	snap := Snapshot{SchemaVersion: 2, ReadAt: now, Complete: true,
		Accounts: AccountsPart{State: "available", Complete: true, Items: []Account{}},
		Loops: []Loop{{Key: "k-api", Name: "Example API", State: "supervising", Phrase: "Supervising", Lanes: LanesPart{Availability: "available", Usage: "not_reported", Items: []Lane{
			{Number: 1, State: "working", Phrase: "Working", Title: "docs page"},
			{Number: 2, State: "working", Phrase: "Working", Title: "docs page"},
			{Number: 3, State: "working", Phrase: "Working"},
			{Number: 5, State: "working", Phrase: "Working", Title: "Lane 3"},
		}}}},
		Work: &WorkPart{Availability: "available", Usage: "not_reported", PullRequests: "not_reported", Items: []WorkItem{{
			Loop: "k-api",
			Lanes: []WorkLane{
				{ID: "docs-page", Kind: "native", Name: "docs page", Harness: "codex", State: "working", Phrase: "Working"},
				{ID: "bb-1", Kind: "bb", Name: "#1 docs page", Harness: "bb", State: "working", Phrase: "Working"},
				{ID: "bb-2", Kind: "bb", Name: "docs page", Harness: "bb", State: "working", Phrase: "Working"},
				{ID: "bb-3", Kind: "bb", Name: "Lane 3", Harness: "bb", State: "working", Phrase: "Working"},
				{ID: "bb-5", Kind: "bb", Name: "Lane 3", Harness: "bb", State: "working", Phrase: "Working"},
			},
		}}},
	}
	items := buildBoard(snap, now, "").Loops[0].Items
	want := []struct{ href, number string }{
		{"work?lane=bb-1&loop=k-api", "number 1"},
		{"work?lane=bb-2&loop=k-api", "number 2"},
		{"work?lane=bb-3&loop=k-api", "number 3"},
		{"work?lane=bb-5&loop=k-api", "number 5"},
	}
	if len(items) != len(want) {
		t.Fatalf("items = %+v", items)
	}
	for i, w := range want {
		if items[i].Href != w.href || !strings.HasPrefix(items[i].Context, w.number) {
			t.Errorf("lane %d = %+v, want link %s and %q first", i, items[i], w.href, w.number)
		}
	}
}

func TestAccountCanPauseUpdatesOnlyWhenSavedAndActive(t *testing.T) {
	cases := []struct {
		name    string
		id      string
		updates *AccountUpdates
		want    bool
		wantFix string
	}{
		{"running saved", "acct-1", &AccountUpdates{State: "running"}, true, ""},
		{"starting saved", "acct-1", &AccountUpdates{State: "starting"}, true, ""},
		{"retrying saved", "acct-1", &AccountUpdates{State: "retrying", Label: "last read failed"}, true, ""},
		{"running unsaved", "", &AccountUpdates{State: "running"}, false, ""},
		{"off paused saved", "acct-1", &AccountUpdates{State: "off", Reason: "account_off", Label: "paused", Action: "keep_usage_updated"}, false, "keep_usage_updated"},
		{"not_running saved", "acct-1", &AccountUpdates{State: "not_running", Reason: "program_missing", Label: "program missing", Action: "use_current_program"}, false, "use_current_program"},
		{"none saved", "acct-1", &AccountUpdates{State: "none"}, false, ""},
		{"unknown saved", "acct-1", &AccountUpdates{State: "unknown"}, false, ""},
		{"nil updates", "acct-1", nil, false, ""},
	}
	for _, tc := range cases {
		a := account(window("5h", 40, time.Hour, nil))
		a.ID = tc.id
		a.Label = "claude-a"
		a.Updates = tc.updates
		v := buildAccount(a, testNow, &noteSet{})
		if v.CanPauseUpdates != tc.want {
			t.Errorf("%s: CanPauseUpdates = %v, want %v", tc.name, v.CanPauseUpdates, tc.want)
		}
		if v.FixAction != tc.wantFix {
			t.Errorf("%s: FixAction = %q, want %q", tc.name, v.FixAction, tc.wantFix)
		}
	}
}
