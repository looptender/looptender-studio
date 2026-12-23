package studio_test

import (
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const billingHeading = `<h3 id="loop-billing">Billing</h3>`

var (
	billingPart = regexp.MustCompile(`(?s)<h3 id="loop-billing">.*?</ul>`)
	noteParts   = regexp.MustCompile(`(?s)<button[^>]*class="note".*?</button><span[^>]*class="note-pop"[^>]*>.*?</span>`)
	anyTag      = regexp.MustCompile(`<[^>]*>`)
	billingRow  = regexp.MustCompile(`(?s)<li.*?</li>`)
)

func billedPage(t *testing.T, value, path string) string {
	t.Helper()
	c := fixturecore.New(nil)
	if !c.SetRouteBilling(value) {
		t.Fatalf("unknown setting %q", value)
	}
	return page(t, c, path)
}

func billingRows(t *testing.T, body string) []string {
	t.Helper()
	part := noteParts.ReplaceAllString(billingPart.FindString(body), "")
	var rows []string
	for _, row := range billingRow.FindAllString(part, -1) {
		rows = append(rows, strings.Join(strings.Fields(html.UnescapeString(anyTag.ReplaceAllString(row, " "))), " "))
	}
	return rows
}

func TestLoopBillingShowsEachRouteAndItsSpend(t *testing.T) {
	day := `UTC day \d{4}-\d\d-\d\d `
	for value, want := range map[string][]string{
		"metered":    {`First route Subscription`, `example-gateway Metered an estimated \$3\.20 of \$5\.00`, `example-local Local`, `All metered routes ` + day + `an estimated \$3\.20 of \$10\.00`},
		"at-least":   {`First route Subscription`, `example-gateway Metered at least an estimated \$3\.20 of \$5\.00`, `example-local Local`, `All metered routes ` + day + `at least an estimated \$3\.20 of \$10\.00`},
		"at-limit":   {`First route Subscription`, `example-gateway Metered an estimated \$5\.00 of \$5\.00 Held Daily limit reached`, `example-local Local`, `All metered routes ` + day + `an estimated \$5\.00 of \$10\.00`},
		"unreadable": {`First route Subscription`, `example-gateway Metered spend could not be read, daily limit \$5\.00 Held Spend record can't be read`, `example-local Local`, `All metered routes ` + day + `spend could not be read, daily limit \$10\.00`},
		"local":      {`First route Subscription`, `example-local Local`},
	} {
		body := billedPage(t, value, "/?loop=k-api")
		rows := billingRows(t, body)
		if len(rows) != len(want) {
			t.Errorf("%s: rows %q", value, rows)
			continue
		}
		for i := range want {
			if !regexp.MustCompile("^" + want[i] + "$").MatchString(rows[i]) {
				t.Errorf("%s: row %d is %q, want %q", value, i, rows[i], want[i])
			}
		}
		if value == "unreadable" && strings.Contains(billingPart.FindString(body), "$0.00") {
			t.Error("an unreadable spend is drawn as zero")
		}
	}
}

func TestLoopBillingIsQuietForSubscriptionsAndUnknownForAnOlderCore(t *testing.T) {
	wantPage(t, billedPage(t, "", "/?loop=k-api"), []string{`class="loop-detail"`}, []string{billingHeading, "data-billing"})
	wantPage(t, billedPage(t, "metered", "/?loop=k-docs"), []string{`class="loop-detail"`}, []string{billingHeading})
	wantPage(t, billedPage(t, "older", "/?loop=k-api"), []string{billingHeading, "data-billing-unknown>Unknown"}, []string{"data-loop-billing", "Subscription"})
}

func TestLoopBillingNotesKeepTheCoresWords(t *testing.T) {
	wantPage(t, billedPage(t, "at-limit", "/?loop=k-api"), []string{"No turn starts: metered route example-gateway has spent an estimated $5.00 of its $5.00 daily ceiling", "Set a spend cap with the provider too."}, []string{"spend_ceiling"})
	wantPage(t, billedPage(t, "at-least", "/?loop=k-api"), []string{"1 turn running; 2 turns priced by guess (may be under the real bill)."}, nil)
}

func amount(v float64) *float64 { return &v }

func loopBilling(t *testing.T, bases []studio.RouteBilling, metered *studio.MeteredSpend) *studio.BillingView {
	t.Helper()
	return studio.BuildBillingForTest(studio.Loop{RouteBilling: bases, Metered: metered})
}

func TestLoopBillingNeverFillsAGap(t *testing.T) {
	metered := []studio.RouteBilling{{Position: 0, Billing: "metered"}}
	if v := loopBilling(t, metered, nil); v.Rows[0].Label != "First route" || v.Rows[0].Spend.Text != "spend unknown" || v.Total != nil {
		t.Errorf("no metered part: %+v", v)
	}
	if v := loopBilling(t, []studio.RouteBilling{{Position: 1, Billing: "prepaid"}}, nil); v.Rows[0].Label != "Route 2" || v.Rows[0].Basis != "Unknown" {
		t.Errorf("a basis Studio does not know: %+v", v)
	}
	unflagged := &studio.MeteredSpend{UTCDay: "2030-01-04", MeteredAmount: studio.MeteredAmount{DailyCeilingUSD: 10}, Routes: []studio.MeteredRoute{{Position: 0, MeteredAmount: studio.MeteredAmount{DailyCeilingUSD: 5}}}}
	if v := loopBilling(t, metered, unflagged); v.Rows[0].Spend.Text != "spend unknown, daily limit $5.00" || v.Total.Text != "spend unknown, daily limit $10.00" {
		t.Errorf("an amount that is missing without a flag: %+v %+v", v.Rows[0].Spend, v.Total)
	}
	unread := &studio.MeteredSpend{UTCDay: "2030-01-04", SpendUnreadable: true}
	if v := loopBilling(t, []studio.RouteBilling{{Billing: "subscription"}}, unread); v == nil || v.Total.Text != "spend could not be read" {
		t.Errorf("an unreadable record on subscription routes: %+v", v)
	}
	other := &studio.MeteredSpend{UTCDay: "2030-01-04", Routes: []studio.MeteredRoute{{ID: "example-other", Position: 0, HoldCode: "metered_not_allowed"}, {ID: "example-next", Position: 3, HoldCode: "later_code"}}}
	v := loopBilling(t, []studio.RouteBilling{{ID: "primary", Billing: "subscription"}}, other)
	if len(v.Rows) != 3 || v.Rows[0].Spend != nil || v.Rows[1].Label != "example-other" || v.Rows[1].Spend.Held != "Not allowed in this loop" || v.Rows[2].Spend.Held != "later code" {
		t.Errorf("metered routes outside the order: %+v", v.Rows)
	}
}

func TestLoopBillingSaysAtLeastOnlyAsTheCoreAllows(t *testing.T) {
	for name, c := range map[string]struct {
		amount studio.MeteredAmount
		want   string
	}{
		"plain":           {studio.MeteredAmount{}, "an estimated $1.50"},
		"unknown":         {studio.MeteredAmount{TurnsUnknown: 1}, "at least an estimated $1.50"},
		"cleared":         {studio.MeteredAmount{TurnsCleared: 1}, "at least an estimated $1.50"},
		"no price basis":  {studio.MeteredAmount{TurnsPriceNotReported: 1}, "at least an estimated $1.50"},
		"counted in full": {studio.MeteredAmount{TurnsUnknown: 1, TurnsPriceGuessed: 1, TurnsVersionNotChecked: 1}, "an estimated $1.50"},
		"total in full":   {studio.MeteredAmount{TurnsRunning: 1, TurnsTotalNotConfirmed: 1}, "an estimated $1.50"},
	} {
		c.amount.EstimatedSpentUSD = amount(1.5)
		v := loopBilling(t, nil, &studio.MeteredSpend{MeteredAmount: c.amount})
		if v.Total.Text != c.want {
			t.Errorf("%s: %q", name, v.Total.Text)
		}
	}
}
