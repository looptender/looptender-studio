package fixturecore

import (
	"slices"

	"github.com/looptender/looptender-studio/studio"
)

func (c *Core) defaultRoutesLocked() []studio.DefaultRoute {
	if c.standardMissing || c.standardEmpty {
		return nil
	}
	out := make([]studio.DefaultRoute, 0, len(c.standardRoutes))
	for i, rt := range c.standardRoutes {
		out = append(out, studio.DefaultRoute{Rank: i + 1, Account: rt.account, Provider: rt.provider, ProviderName: rt.providerName, Model: rt.model, Effort: rt.effort, Enter: rt.enter, Off: rt.disabled})
	}
	return out
}

func (c *Core) projectedRoutesLocked() []fixtureStandardRoute {
	rank := map[string]int{}
	for i, a := range c.accounts {
		rank[a.ID] = i
	}
	byProvider := map[string][]fixtureStandardRoute{}
	for _, rt := range c.standardRoutes {
		if _, ok := rank[rt.account]; ok {
			byProvider[rt.provider] = append(byProvider[rt.provider], rt)
		}
	}
	for _, routes := range byProvider {
		slices.SortStableFunc(routes, func(a, b fixtureStandardRoute) int { return rank[a.account] - rank[b.account] })
	}
	out := slices.Clone(c.standardRoutes)
	for i, rt := range out {
		if _, ok := rank[rt.account]; ok {
			out[i] = byProvider[rt.provider][0]
			byProvider[rt.provider] = byProvider[rt.provider][1:]
		}
	}
	return out
}

func (c *Core) projectRoutesLocked() {
	if !sameRouteOrder(c.standardRoutes, c.projectedRoutesLocked()) {
		c.standardRoutes = c.projectedRoutesLocked()
		c.routesRevision++
	}
}

func sameRouteOrder(a, b []fixtureStandardRoute) bool {
	return slices.EqualFunc(a, b, func(x, y fixtureStandardRoute) bool { return x.id == y.id })
}

func (c *Core) defaultRoutesDifferLocked() bool {
	return c.defaultRouteOrder && !c.standardMissing && !c.standardEmpty && !sameRouteOrder(c.standardRoutes, c.projectedRoutesLocked())
}

func (c *Core) DefaultRoutesDiffer() {
	c.mu.Lock()
	c.defaultRouteOrder = true
	first := slices.IndexFunc(c.standardRoutes, func(r fixtureStandardRoute) bool { return r.account == "acct-1" })
	second := slices.IndexFunc(c.standardRoutes, func(r fixtureStandardRoute) bool { return r.account == "acct-2" })
	if first >= 0 && second > first {
		c.standardRoutes[first], c.standardRoutes[second] = c.standardRoutes[second], c.standardRoutes[first]
		c.routesRevision++
	}
	c.mu.Unlock()
	c.broadcast()
}
