package fixturecore

import "github.com/looptender/looptender-studio/studio"

const billedLoop = "k-api"

const (
	fixtureCeilingHold = "spend_ceiling: metered route example-gateway has spent an estimated $5.00 of its $5.00 daily ceiling (UTC 2030-01-04)"
	fixtureUnreadHold  = "spend_unknown: the example spend record is not valid JSON"
)

func (c *Core) SetRouteBilling(value string) bool {
	switch value {
	case "", "metered", "at-least", "at-limit", "unreadable", "local", "older":
	default:
		return false
	}
	c.mu.Lock()
	c.routeBilling = value
	c.mu.Unlock()
	c.broadcast()
	return true
}

func (c *Core) billLocked(l *studio.Loop) {
	if c.routeBilling == "older" {
		return
	}
	l.RouteBilling = []studio.RouteBilling{{ID: "primary", Billing: "subscription"}}
	if l.Key != billedLoop {
		return
	}
	switch c.routeBilling {
	case "":
		l.RouteBilling = append(l.RouteBilling, studio.RouteBilling{ID: "codex-headless", Position: 1, Billing: "subscription"})
	case "local":
		l.RouteBilling = append(l.RouteBilling, studio.RouteBilling{ID: "example-local", Position: 1, Billing: "local"})
	default:
		l.RouteBilling = append(l.RouteBilling, studio.RouteBilling{ID: "example-gateway", Position: 1, Billing: "metered"}, studio.RouteBilling{ID: "example-local", Position: 2, Billing: "local"})
		l.Metered = c.meteredLocked()
	}
}

func (c *Core) meteredLocked() *studio.MeteredSpend {
	route := studio.MeteredRoute{ID: "example-gateway", Position: 1, MeteredAmount: studio.MeteredAmount{DailyCeilingUSD: 5}}
	loop := studio.MeteredAmount{DailyCeilingUSD: 10}
	out := &studio.MeteredSpend{UTCDay: c.now().UTC().Format("2006-01-02")}
	spent := func(amount float64) {
		route.EstimatedSpentUSD, loop.EstimatedSpentUSD = &amount, &amount
	}
	switch c.routeBilling {
	case "metered":
		spent(3.2)
	case "at-least":
		spent(3.2)
		route.TurnsRunning, loop.TurnsRunning = 1, 1
		route.TurnsPriceGuessed, loop.TurnsPriceGuessed = 2, 2
		out.TurnsToAnswer = []studio.MeteredTurn{{Route: "example-gateway", At: c.now().UTC(), Running: true}}
	case "at-limit":
		spent(5)
		route.HoldCode, route.Hold = "spend_ceiling", fixtureCeilingHold
	case "unreadable":
		out.SpendUnreadable = true
		route.HoldCode, route.Hold = "spend_unknown", fixtureUnreadHold
	}
	out.MeteredAmount, out.Routes = loop, []studio.MeteredRoute{route}
	return out
}

func withoutRouteIDs(l *studio.Loop) {
	for i := range l.RouteBilling {
		l.RouteBilling[i].ID = ""
	}
	if l.Metered == nil {
		return
	}
	for i := range l.Metered.Routes {
		l.Metered.Routes[i].ID, l.Metered.Routes[i].Hold = "", ""
	}
	for i := range l.Metered.TurnsToAnswer {
		l.Metered.TurnsToAnswer[i].Route = ""
	}
}
