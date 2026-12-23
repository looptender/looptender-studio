package studio

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
)

type SchedulesView struct {
	Available       bool
	Failed          *FailedRead
	ReadAge         string
	Identifiers     bool
	ExecutorLabel   string
	ExecutorClass   string
	LastPassAge     string
	CapsSummary     string
	RunningOnDevice bool
	Omitted         int
	Items           []ScheduleItemView
}

type ScheduleItemView struct {
	ID               string
	Name             string
	Enabled          bool
	StateLabel       string
	StateClass       string
	TriggerSummary   string
	TriggerDetail    string
	NextRunText      string
	NextRunBasis     string
	LastRunStatus    string
	LastRunClass     string
	LastRunTime      string
	TargetSummary    string
	TargetParts      []string
	TargetLoop       string
	TargetRoute      string
	TargetWorkdir    string
	TargetPromptFile string
	CapsText         string
	AtDailyCap       bool
	HoldReason       string
	HoldAction       string
	HoldOccurrenceID string
	RevisionChanged  bool
	CurrentRevision  string
	Revision         string
	DefinitionError  string
	CanEnable        bool
	CanDisable       bool
}

func buildSchedules(ctx context.Context, b Backend, read keptReader) *SchedulesView {
	v := &SchedulesView{}
	sb, ok := b.(SchedulesBackend)
	if !ok {
		v.Available = true
		v.ExecutorLabel = "Checking…"
		v.ExecutorClass = "muted"
		return v
	}
	raw, err := sb.Schedules(ctx, false)
	doc, failed := readKept(read, "schedules", "", raw, err,
		func(d SchedulesDoc) bool { return d.Schedules != nil },
		func(d SchedulesDoc) bool { return len(d.Schedules) > 0 })
	if failed == nil || failed.LastRead != "" {
		v = buildSchedulesFromDoc(doc, read.now)
	}
	v.Failed, v.ReadAge = failed.withoutDetail(), readAge(failed, len(doc.Schedules) > 0)
	return v
}

func buildSchedulesFromDoc(doc SchedulesDoc, now time.Time) *SchedulesView {
	v := &SchedulesView{
		Available:       true,
		Identifiers:     doc.Identifiers,
		RunningOnDevice: doc.Caps.RunningOnDevice,
		Omitted:         doc.Omitted,
	}
	switch doc.Executor {
	case "recent":
		v.ExecutorLabel = "Executor seen recently"
		v.ExecutorClass = "good"
	case "not_running":
		v.ExecutorLabel = "Executor not running"
		v.ExecutorClass = "warn"
	default:
		v.ExecutorLabel = "Executor never ran"
		v.ExecutorClass = "muted"
	}
	if doc.LastPass != nil {
		v.LastPassAge = age(now, *doc.LastPass) + " ago"
	}
	v.CapsSummary = strconv.Itoa(doc.Caps.MaxConcurrent) + " at a time · " +
		strconv.Itoa(doc.Caps.MinSpacingMinutes) + "m spacing · " +
		strconv.Itoa(doc.Caps.MaxPerDay) + "/day"
	for _, s := range doc.Schedules {
		v.Items = append(v.Items, buildScheduleItemView(s, now))
	}
	return v
}

func buildScheduleItemView(s ScheduleItem, now time.Time) ScheduleItemView {
	iv := ScheduleItemView{
		ID:               s.ID,
		Name:             firstNonEmpty(s.Name, s.ID),
		Enabled:          s.Enabled,
		TriggerSummary:   firstNonEmpty(s.Trigger.Summary, s.Trigger.Cron, s.Trigger.Every, dash),
		TargetSummary:    dash,
		NextRunBasis:     s.NextRunBasis,
		TargetLoop:       s.Target.Loop,
		TargetRoute:      s.Target.Route,
		TargetWorkdir:    s.Target.Workdir,
		TargetPromptFile: s.Target.PromptFile,
		CapsText:         runCount(s.Caps.RunsLast24h),
		AtDailyCap:       s.Caps.AtDailyCap,
		RevisionChanged:  s.RevisionChanged,
		CurrentRevision:  s.CurrentRevision,
		Revision:         s.Revision,
		DefinitionError:  s.DefinitionError,
		CanEnable:        slices.Contains(s.Can, "enable"),
		CanDisable:       slices.Contains(s.Can, "disable"),
	}
	if words := cadenceWords(s.Trigger); words != "" {
		iv.TriggerDetail = iv.TriggerSummary
		iv.TriggerSummary = words
	}
	switch s.State {
	case "enabled":
		iv.StateLabel = "Enabled"
		iv.StateClass = "good"
	case "running":
		iv.StateLabel = "Running"
		iv.StateClass = "good"
	case "held":
		iv.StateLabel = "Held"
		iv.StateClass = "warn"
	case "revision_changed":
		iv.StateLabel = "Revision changed"
		iv.StateClass = "attn"
	default:
		iv.StateLabel = "Disabled"
		iv.StateClass = "muted"
	}
	if s.NextRunAt != nil {
		iv.NextRunText = "in " + until(now, *s.NextRunAt)
	} else {
		switch s.NextRunBasis {
		case "disabled":
			iv.NextRunText = "Disabled"
		case "held":
			iv.NextRunText = "Held"
		case "revision_changed":
			iv.NextRunText = "Review revision"
		default:
			iv.NextRunText = dash
		}
	}
	if s.LastRun != nil {
		iv.LastRunStatus = words(s.LastRun.State)
		switch s.LastRun.State {
		case "succeeded", "reconciled":
			iv.LastRunClass = "good"
		case "failed", "unknown", "held":
			iv.LastRunClass = "warn"
		default:
			iv.LastRunClass = "muted"
		}
		ts := s.LastRun.RecordedAt
		if s.LastRun.EndedAt != nil {
			ts = *s.LastRun.EndedAt
		}
		iv.LastRunTime = age(now, ts) + " ago"
	} else {
		iv.LastRunStatus = "No runs yet"
		iv.LastRunClass = "muted"
	}
	targetParts := nonEmpty(
		firstNonEmpty(s.Target.ProviderName, s.Target.Provider),
		s.Target.Model,
		s.Target.Effort,
	)
	if len(targetParts) > 0 {
		iv.TargetSummary = strings.Join(targetParts, " · ")
	}
	iv.TargetParts = targetParts
	if s.Hold != nil {
		iv.HoldReason = firstNonEmpty(s.Hold.Reason, "Held ("+words(s.Hold.State)+").")
		iv.HoldAction = s.Hold.Action
		iv.HoldOccurrenceID = s.Hold.OccurrenceID
	}
	return iv
}

func runCount(n int) string {
	if n == 1 {
		return "1 run"
	}
	return strconv.Itoa(n) + " runs"
}

var cronDays = map[string]string{
	"*":   "Daily",
	"1-5": "Weekdays",
	"0,6": "Weekends",
	"6,0": "Weekends",
	"0":   "Sundays",
	"7":   "Sundays",
	"1":   "Mondays",
	"2":   "Tuesdays",
	"3":   "Wednesdays",
	"4":   "Thursdays",
	"5":   "Fridays",
	"6":   "Saturdays",
}

func cadenceWords(t ScheduleTrigger) string {
	if t.Cron == "" {
		if t.Every != "" {
			return "Every " + t.Every
		}
		return ""
	}
	f := strings.Fields(t.Cron)
	if len(f) != 5 || f[2] != "*" || f[3] != "*" {
		return ""
	}
	minute, errM := strconv.Atoi(f[0])
	hour, errH := strconv.Atoi(f[1])
	days, ok := cronDays[f[4]]
	if errM != nil || errH != nil || !ok || minute < 0 || minute > 59 || hour < 0 || hour > 23 {
		return ""
	}
	out := days + " " + twoDigits(hour) + ":" + twoDigits(minute)
	if t.Timezone != "" {
		out += " " + t.Timezone
	}
	return out
}

func twoDigits(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
