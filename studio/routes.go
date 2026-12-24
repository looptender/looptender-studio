package studio

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type RoutesView struct {
	Available         bool
	Failed            *FailedRead
	ReadAge           string
	Identifiers       bool
	TimingState       string
	TimingLabel       string
	TimingClass       string
	StandardState     string
	StandardLabel     string
	StandardClass     string
	StandardProblem   string
	StandardLink      string
	DefaultRouteOrder bool
	FollowersCount    int
	StandardRoutes    []StandardRouteView
	Loops             []LoopRoutesView
	Retired           int
	Omitted           int
}

type StandardRouteView struct {
	Rank         int
	Provider     string
	Model        string
	Effort       string
	AccountLabel string
	Enter        string
	SwitchAt     string
	Disabled     bool
}

type LoopRoutesView struct {
	Key           string
	Name          string
	InternalName  string
	Title         string
	Detail        string
	Group         string
	NewGroup      bool
	Mode          string
	ModeLabel     string
	ModeClass     string
	HandoffLabel  string
	FirstSummary  string
	FallbackCount int
	SendAllowance string
	TimingSummary string
	AtLimit       *AtLimitView
}

func buildRoutes(ctx context.Context, b Backend, loops []Loop, read keptReader) *RoutesView {
	v := &RoutesView{}
	rb, ok := b.(RoutesBackend)
	if !ok {
		v.Available = true
		v.TimingLabel = "Checking…"
		v.TimingClass = "muted"
		v.StandardLabel = "Checking…"
		v.StandardClass = "muted"
		return v
	}
	raw, err := rb.Routes(ctx, false)
	filled := func(d RoutesDoc) bool { return len(d.Loops)+len(d.Standard.Routes) > 0 }
	doc, failed := readKept(read, "routes", "", raw, err, func(d RoutesDoc) bool { return d.Loops != nil }, filled)
	if failed == nil || failed.LastRead != "" {
		v = buildRoutesFromDoc(doc)
		arrangeRouteLoops(v, loopDirectory(loops))
	}
	v.Failed, v.ReadAge = failed.withoutDetail(), readAge(failed, filled(doc))
	return v
}

func arrangeRouteLoops(v *RoutesView, d LoopDirectory) {
	byKey := map[string]LoopRoutesView{}
	for _, lv := range v.Loops {
		byKey[lv.Key] = lv
	}
	out := make([]LoopRoutesView, 0, len(v.Loops))
	for _, c := range d.Loops {
		lv, ok := byKey[c.Key]
		if !ok {
			continue
		}
		delete(byKey, c.Key)
		if c.Retired {
			v.Retired++
			continue
		}
		lv.Name, lv.Title, lv.InternalName, lv.Detail, lv.Group = c.CardTitle(), c.Title, c.Name, c.Detail, c.Group
		if c.AtLimit != nil && c.AtLimit.Text != "" {
			lv.AtLimit = &AtLimitView{Kind: c.AtLimit.Kind, Text: c.AtLimit.Text, Class: firstNonEmpty(atLimitClasses[c.AtLimit.Kind], "muted")}
			if c.AtLimit.Detail != "" {
				lv.AtLimit.Note = &Note{ID: "route-at-limit-" + c.Key, Text: c.AtLimit.Detail}
			}
		}
		out = append(out, lv)
	}
	for _, lv := range v.Loops {
		if _, ok := byKey[lv.Key]; ok {
			lv.Group = otherLoops
			out = append(out, lv)
		}
	}
	for i := range out {
		out[i].NewGroup = i == 0 || out[i].Group != out[i-1].Group
	}
	v.Loops = out
}

func formatSwitchAt(v *float64) string {
	if v == nil || *v <= 0 {
		return dash
	}
	return strconv.Itoa(int(math.Round(*v*100))) + "%"
}

func formatRouteLabel(providerName, provider, model, effort string) string {
	parts := nonEmpty(firstNonEmpty(providerName, provider), model)
	out := strings.Join(parts, " · ")
	if effort != "" {
		if out != "" {
			out += " (" + effort + ")"
		} else {
			out = effort
		}
	}
	return firstNonEmpty(out, dash)
}

func buildRoutesFromDoc(doc RoutesDoc) *RoutesView {
	v := &RoutesView{
		Available:         true,
		Identifiers:       doc.Identifiers,
		TimingState:       doc.TimingSwitch.State,
		StandardState:     doc.Standard.State,
		StandardProblem:   doc.Standard.Problem,
		DefaultRouteOrder: doc.Standard.DefaultRouteOrder,
		FollowersCount:    len(doc.Standard.Followers),
		Omitted:           doc.Omitted,
	}
	switch doc.TimingSwitch.State {
	case "on":
		v.TimingLabel = "Timing switch on"
		v.TimingClass = "good"
	case "off":
		v.TimingLabel = "Timing switch off"
		v.TimingClass = "muted"
	default:
		v.TimingLabel = "Timing switch unreadable"
		v.TimingClass = "warn"
	}
	switch doc.Standard.State {
	case "ok":
		v.StandardLabel = "Configured"
		v.StandardClass = "good"
		if len(doc.Standard.Routes) == 0 {
			v.StandardLabel, v.StandardClass = "Empty", "muted"
		}
	case "missing":
		v.StandardLabel = "Not configured"
		v.StandardClass = "muted"
		if v.DefaultRouteOrder {
			v.StandardLabel = "Empty"
		}
	default:
		v.StandardLabel = "Unreadable"
		v.StandardClass = "warn"
		v.StandardProblem = firstNonEmpty(v.StandardProblem, "The standard routes could not be read.")
	}
	v.StandardLink = standardLink(doc.Standard.State, doc.Standard.DefaultRouteOrder, len(doc.Standard.Routes))
	for _, rt := range doc.Standard.Routes {
		v.StandardRoutes = append(v.StandardRoutes, StandardRouteView{
			Rank:         rt.Rank,
			Provider:     firstNonEmpty(rt.ProviderName, rt.Provider),
			Model:        rt.Model,
			Effort:       rt.Effort,
			AccountLabel: firstNonEmpty(rt.AccountLabel, dash),
			Enter:        words(rt.Enter),
			SwitchAt:     formatSwitchAt(rt.SwitchAt),
			Disabled:     rt.Disabled,
		})
	}
	for _, lp := range doc.Loops {
		lv := LoopRoutesView{
			Key:           lp.Key,
			Name:          lp.Name,
			Mode:          lp.Mode,
			FallbackCount: len(lp.Routes),
			SendAllowance: dash,
			TimingSummary: dash,
		}
		switch lp.Mode {
		case "standard":
			lv.ModeLabel = "Following standard"
			lv.ModeClass = "good"
		case "own":
			lv.ModeLabel = "Own route list"
		default:
			lv.ModeLabel = "No fallbacks"
			lv.ModeClass = "muted"
		}
		if lp.Handoff == "on" {
			lv.HandoffLabel = "Handoff on"
		} else {
			lv.HandoffLabel = "Handoff off"
		}
		if lp.First != nil {
			lv.FirstSummary = formatRouteLabel(lp.First.ProviderName, lp.First.Provider, lp.First.Model, lp.First.Effort)
			if at := formatSwitchAt(lp.First.SwitchAt); at != dash {
				lv.FirstSummary += " · switch " + at
			}
		} else {
			lv.FirstSummary = dash
		}
		if lp.SendAllowance != nil {
			if lp.SendAllowance.Unreadable {
				lv.SendAllowance = "Unreadable"
			} else if lp.SendAllowance.Configured {
				lv.SendAllowance = fmt.Sprintf("%d / %d used (%d left)", lp.SendAllowance.Used, lp.SendAllowance.Max, lp.SendAllowance.Remaining)
			} else {
				lv.SendAllowance = fmt.Sprintf("%d used (no limit)", lp.SendAllowance.Used)
			}
		}
		if lp.Timing != nil {
			if lp.Timing.Active {
				lv.TimingSummary = fmt.Sprintf("Active · %s reserve", firstNonEmpty(lp.Timing.Reserve, "0%"))
			} else if lp.Timing.Reserve != "" {
				lv.TimingSummary = fmt.Sprintf("Off · %s reserve", lp.Timing.Reserve)
			} else {
				lv.TimingSummary = "Off"
			}
		}
		v.Loops = append(v.Loops, lv)
	}
	return v
}

func standardLink(state string, linked bool, routes int) string {
	switch {
	case !linked:
		return ""
	case state == "ok" && routes > 0:
		return "Linked to account order"
	case state == "ok" || state == "missing":
		return "Linked to account order · nothing to order yet"
	}
	return "Linked to account order"
}
