package fixturecore

import (
	"fmt"
	"slices"
	"strings"

	"github.com/looptender/looptender-studio/studio"
)

const fixtureCeiling = "medium"

var (
	routeAddLevels = map[string][]string{
		"claude-code": {"low", "medium", "high", "xhigh", "max"},
		"codex":       {"minimal", "low", "medium", "high", "xhigh", "max", "ultra", "persistent"},
	}
	routeAddModels = map[string][]studio.MoveModel{
		"claude-code": {
			{ID: "claude-opus-5-5", Name: "Opus 5.5", Default: true, Efforts: []string{"low", "medium", "high", "max"}},
			{ID: "claude-sonnet-5-5", Name: "Sonnet 5.5", Efforts: []string{"low", "medium", "high"}},
		},
		"codex": {
			{ID: "example-codex-model", Name: "Example Codex", Default: true, Efforts: []string{"low", "medium", "high", "xhigh"}},
			{ID: "example-codex-small", Name: "Example Codex Small", Efforts: []string{"low", "medium"}},
			{ID: "example-codex-deep", Name: "Example Codex Deep", Efforts: []string{"high", "xhigh"}},
		},
	}
)

func (c *Core) SetRouteAddEfforts(value string) bool {
	switch value {
	case "", "older", "first", "no-models", "ceiling", "ceiling-unread":
	default:
		return false
	}
	c.mu.Lock()
	c.routeAddEfforts = value
	c.mu.Unlock()
	return true
}

func (c *Core) routeAddLevelsLocked(levels []string) []string {
	out := []string{}
	for _, level := range levels {
		if c.routeAddEfforts == "ceiling-unread" || (c.routeAddEfforts == "ceiling" && !slices.Contains([]string{"minimal", "low", "medium"}, level)) {
			continue
		}
		out = append(out, level)
	}
	return out
}

func (c *Core) routeAddEffortsLocked(identifiers bool) []studio.RouteAddEfforts {
	if c.routeAddEfforts == "older" {
		return nil
	}
	withModels := identifiers && c.routeAddEfforts != "no-models" && c.routeAddEfforts != "first"
	if identifiers && c.routeAddEfforts == "first" {
		c.routeAddEfforts = ""
	}
	var out []studio.RouteAddEfforts
	for _, a := range c.routeAddAccountsLocked(false) {
		if slices.ContainsFunc(out, func(e studio.RouteAddEfforts) bool { return e.Provider == a.Provider }) {
			continue
		}
		entry := studio.RouteAddEfforts{Provider: a.Provider, Efforts: c.routeAddLevelsLocked(routeAddLevels[a.Provider])}
		if withModels {
			for _, m := range routeAddModels[a.Provider] {
				m.Efforts = c.routeAddLevelsLocked(m.Efforts)
				entry.Models = append(entry.Models, m)
			}
		}
		out = append(out, entry)
	}
	return out
}

func (c *Core) routeAddEffortRefusalLocked(provider, providerName, effort string, ownList bool) string {
	if effort == "" {
		return ""
	}
	levels := routeAddLevels[provider]
	switch {
	case c.routeAddEfforts == "older" && ownList:
		return "A loop's own list takes a headless route with no effort. Nothing was changed."
	case c.routeAddEfforts == "older" && provider == "codex":
		return "Codex CLI routes have no effort override. Nothing was changed."
	case c.routeAddEfforts == "older":
		return ""
	case !slices.Contains(levels, effort):
		return fmt.Sprintf("%q is not an effort Looptender knows for a %s route; choose one of %s. Nothing was changed.", effort, providerName, strings.Join(levels, ", "))
	case c.routeAddEfforts == "ceiling-unread":
		return "owner effort ceiling (effort-ceiling.json): the file cannot be read, so the new route cannot be shown to be within it; a person replaces it with looptender effort-ceiling set LEVEL or clear. Nothing was changed."
	case c.routeAddEfforts == "ceiling" && (effort == "ultra" || effort == "persistent"):
		return fmt.Sprintf("owner effort ceiling (effort-ceiling.json): the new route runs effort %q, which is not on the scale minimal < low < medium < high < xhigh < max, so it cannot be shown to be at or below the ceiling %s. Nothing was changed.", effort, fixtureCeiling)
	case !slices.Contains(c.routeAddLevelsLocked(levels), effort):
		return fmt.Sprintf("owner effort ceiling (effort-ceiling.json): the new route runs effort %s, above the ceiling %s; lower its effort, or a person raises the ceiling. Nothing was changed.", effort, fixtureCeiling)
	}
	return ""
}
