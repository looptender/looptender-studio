package studio

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

type AccountHoldView struct {
	Scope     string
	Provider  string
	Account   string
	Name      string
	Refused   string
	What      string
	Why       string
	Loops     string
	LoopNote  *Note
	Blocked   *Note
	CanClear  bool
	CanNarrow bool
	Clear     string
}

func buildAccountHolds(holds []AccountHold, now time.Time, notes *noteSet) []AccountHoldView {
	var out []AccountHoldView
	for _, h := range holds {
		provider := firstNonEmpty(h.ProviderName, h.Provider)
		account := firstNonEmpty(h.AccountLabel, h.Account)
		v := AccountHoldView{Scope: h.Scope, Provider: h.Provider, Account: h.Account, Refused: account, CanClear: slices.Contains(h.Can, "clear")}
		why := []string{"refused"}
		switch h.Scope {
		case "account":
			v.Name, v.What, v.Clear = account, "this "+provider+" account held", "clear_account_hold"
			if h.SetBy == "person" {
				why = append(why, "a person held only this account")
			} else {
				why[0] = "refused for a plan or billing reason"
			}
		case "provider":
			v.Name, v.What, v.Clear = provider, "every account held", "clear_provider_restriction"
			v.CanNarrow = h.Account != "" && slices.Contains(h.Can, "narrow")
			if account != "" {
				why[0] = "refused on " + account
				if h.SeveralRefused {
					why[0] += " and at least one other route"
				}
			}
			if !v.CanNarrow && h.NarrowBlocked != "" {
				v.Blocked = notes.note(h.NarrowBlocked)
			}
		default:
			continue
		}
		if h.Signal != "" {
			why = append(why, h.Signal)
		}
		v.Why = strings.Join(append(why, age(now, h.Since)+" ago"), " · ")
		v.Loops = strconv.Itoa(len(h.Loops)) + " loops waiting"
		if len(h.Loops) == 1 {
			v.Loops = "1 loop waiting"
		}
		if len(h.Loops) > 0 {
			v.LoopNote = notes.note(strings.Join(h.Loops, ", "))
		}
		out = append(out, v)
	}
	return out
}

func markHeldAccounts(accounts []AccountView, holds []AccountHoldView) {
	for i := range accounts {
		accounts[i].Held = accounts[i].ID != "" && slices.ContainsFunc(holds, func(h AccountHoldView) bool {
			return h.Scope == "account" && h.Account == accounts[i].ID
		})
	}
}
