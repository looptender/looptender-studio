package studio

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type BillingView struct {
	Unknown *Note
	Rows    []BillingRow
	Total   *SpendView
	Day     string
}

type BillingRow struct {
	Label string
	Basis string
	Class string
	Spend *SpendView
}

type SpendView struct {
	Text  string
	Class string
	Held  string
	Note  *Note
}

const (
	billingUnknownHint = "Looptender did not say how this loop's routes are billed."
	spendEstimateHint  = "Amounts are estimates, and Looptender cannot stop a bill. Set a spend cap with the provider too."
	spendUnreadHint    = "The spend record could not be read, so no metered turn starts."
	basisUnknown       = "Unknown"
	basisMetered       = "metered"
	basisSubscription  = "subscription"
)

var billingLabels = map[string]string{
	basisSubscription: "Subscription",
	basisMetered:      "Metered",
	"local":           "Local",
}

var spendHoldLabels = map[string]string{
	"spend_ceiling":        "Daily limit reached",
	"spend_unknown":        "A turn's cost is unknown",
	"spend_clock_behind":   "Device clock is behind the spend record",
	"metered_not_approved": "Not approved for this loop",
	"metered_not_allowed":  "Not allowed in this loop",
	"metered_no_ceiling":   "No daily limit set",
	"metered_own_budget":   "Sets its own budget cap",
}

func buildBilling(l Loop, notes *noteSet) *BillingView {
	onlySubscription := !slices.ContainsFunc(l.RouteBilling, func(b RouteBilling) bool { return b.Billing != basisSubscription })
	if len(l.RouteBilling) > 0 && onlySubscription && l.Metered == nil {
		return nil
	}
	v := &BillingView{}
	if len(l.RouteBilling) == 0 {
		v.Unknown = notes.note(billingUnknownHint)
	}
	var spends []MeteredRoute
	unreadable := false
	if l.Metered != nil {
		spends, unreadable = slices.Clone(l.Metered.Routes), l.Metered.SpendUnreadable
	}
	for _, b := range l.RouteBilling {
		row := BillingRow{Label: billingRouteLabel(b.ID, b.Position), Basis: billingLabels[b.Billing]}
		switch {
		case row.Basis == "":
			row.Basis, row.Class = basisUnknown, "muted"
		case b.Billing == basisMetered:
			at := slices.IndexFunc(spends, func(m MeteredRoute) bool { return sameBilledRoute(b, m) })
			if at < 0 {
				row.Spend = &SpendView{Text: "spend unknown", Class: "muted"}
				break
			}
			row.Spend = buildRouteSpend(spends[at], unreadable, notes)
			spends = slices.Delete(spends, at, at+1)
		}
		v.Rows = append(v.Rows, row)
	}
	for _, m := range spends {
		v.Rows = append(v.Rows, BillingRow{Label: billingRouteLabel(m.ID, m.Position), Basis: billingLabels[basisMetered], Spend: buildRouteSpend(m, unreadable, notes)})
	}
	if m := l.Metered; m != nil {
		v.Day = m.UTCDay
		hint := spendEstimateHint
		if unreadable {
			hint = spendUnreadHint
		}
		v.Total = &SpendView{Text: spendText(m.MeteredAmount, unreadable), Class: spendClass(m.MeteredAmount, unreadable), Note: notes.note(spendMarks(m.MeteredAmount), hint)}
	}
	return v
}

func sameBilledRoute(b RouteBilling, m MeteredRoute) bool {
	return b.Position == m.Position && (b.ID == m.ID || b.ID == "" || m.ID == "")
}

func billingRouteLabel(id string, position int) string {
	switch {
	case position == 0 && (id == "" || id == "primary"):
		return "First route"
	case id == "":
		return "Route " + strconv.Itoa(position+1)
	}
	return id
}

func buildRouteSpend(m MeteredRoute, unreadable bool, notes *noteSet) *SpendView {
	v := &SpendView{Text: spendText(m.MeteredAmount, unreadable), Class: spendClass(m.MeteredAmount, unreadable)}
	if m.HoldCode != "" {
		v.Held = firstNonEmpty(spendHoldLabels[m.HoldCode], words(m.HoldCode))
		if unreadable && m.HoldCode == "spend_unknown" {
			v.Held = "Spend record can't be read"
		}
	}
	reason := strings.TrimSpace(strings.TrimPrefix(m.Hold, m.HoldCode+":"))
	if reason != "" {
		reason = "No turn starts: " + strings.TrimSuffix(reason, ".") + "."
	}
	v.Note = notes.note(reason, spendMarks(m.MeteredAmount))
	return v
}

func spendClass(a MeteredAmount, unreadable bool) string {
	if unreadable || a.EstimatedSpentUSD == nil {
		return "muted"
	}
	return ""
}

func spendText(a MeteredAmount, unreadable bool) string {
	limit := ""
	if a.DailyCeilingUSD > 0 {
		limit = fmt.Sprintf("$%.2f", a.DailyCeilingUSD)
	}
	if unreadable || a.EstimatedSpentUSD == nil {
		text := "spend unknown"
		if unreadable {
			text = "spend could not be read"
		}
		if limit != "" {
			text += ", daily limit " + limit
		}
		return text
	}
	text := fmt.Sprintf("an estimated $%.2f", *a.EstimatedSpentUSD)
	if spendAtLeast(a) {
		text = "at least " + text
	}
	if limit != "" {
		text += " of " + limit
	}
	return text
}

func spendAtLeast(a MeteredAmount) bool {
	if a.TurnsVersionNotChecked+a.TurnsTotalNotConfirmed > 0 {
		return false
	}
	return a.TurnsUnknown+a.TurnsRunning+a.TurnsCleared+a.TurnsPriceGuessed+a.TurnsPriceNotReported > 0
}

func spendMarks(a MeteredAmount) string {
	var out []string
	for _, m := range []struct {
		turns int
		what  string
	}{
		{a.TurnsUnknown, "unknown"},
		{a.TurnsRunning, "running"},
		{a.TurnsCleared, "cleared without its cost"},
		{a.TurnsPriceGuessed, "priced by guess (may be under the real bill)"},
		{a.TurnsPriceNotReported, "with no price basis reported (may be under the real bill)"},
		{a.TurnsVersionNotChecked, "counted in full, version not checked (may be too high)"},
		{a.TurnsTotalNotConfirmed, "counted in full, running total not confirmed (may be too high)"},
	} {
		switch {
		case m.turns == 1:
			out = append(out, "1 turn "+m.what)
		case m.turns > 1:
			out = append(out, strconv.Itoa(m.turns)+" turns "+m.what)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.Join(out, "; ") + "."
}
