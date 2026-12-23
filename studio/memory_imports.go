package studio

import (
	"context"
	"slices"
	"strings"
)

type ImportsView struct {
	Failed        *FailedRead
	Project       string
	Notices       []string
	Unread        []UnreadView
	AcceptRefused bool
	Items         []ImportItemView
	Reviewed      int
	ToReview      int
	Loops         []ImportLoopView
	Requested     bool
}

type ImportItemView struct {
	Run       string
	Name      string
	Kind      string
	Claim     string
	Words     string
	Meta      string
	Overlaps  string
	Reasons   string
	Rejected  bool
	Compacted bool
}

type ImportLoopView struct {
	Name       string
	CanRequest bool
	Refusal    string
}

var importKindLabels = map[string]string{
	"person_decision": "Decision",
	"fact":            "Rule",
	"work_artifact":   "Pointer",
	"lane_obligation": "Open work",
}

func buildImports(ctx context.Context, b Backend, project string, read keptReader) (*ImportsView, error) {
	ib, ok := b.(MemoryImportsBackend)
	if !ok {
		return nil, nil
	}
	raw, err := ib.MemoryImports(ctx, project)
	if storeGone(err) {
		return nil, err
	}
	doc, failed := readKept(read, "imports", project, raw, err,
		func(d MemoryImports) bool { return d.Items != nil && d.Runs != nil },
		func(d MemoryImports) bool { return importsToShow(d.Items) })
	v := &ImportsView{Project: firstNonEmpty(doc.Project, project), Failed: failed}
	if failed != nil {
		doc.Loops, doc.Runs = nil, nil
		if failed.LastRead != "" {
			failed.Waits = changesWait
		}
	}
	v.addUnread(doc.Unread)
	compacted := map[string]bool{}
	for _, r := range doc.Runs {
		compacted[r.RunID] = r.Compacted
		switch r.State {
		case "requested":
			v.Requested = true
			v.Notices = append(v.Notices, "Import "+r.RunID+" requested · waiting for the loop's next full wake.")
		case "writing":
			v.Requested = true
			v.Notices = append(v.Notices, "Import "+r.RunID+" writing · the conversation has until its next wake to finish.")
		case "not_sent":
			v.Notices = append(v.Notices, "Import "+r.RunID+" not sent · the loop moved to another conversation. Ask again from the one you want.")
		case "not_written":
			v.Notices = append(v.Notices, "Import "+r.RunID+" not written · the request was carried but no proposals were finished. Ask again to retry.")
		}
		if r.State == "to_review" && r.Compacted {
			v.Notices = append(v.Notices, "Import "+r.RunID+" · this conversation was compacted; older context may be missing.")
		}
	}
	for _, it := range doc.Items {
		switch it.State {
		case "accepted", "rejected":
			v.Reviewed++
			continue
		}
		iv := ImportItemView{
			Run:       it.Run,
			Name:      it.Name,
			Kind:      firstNonEmpty(importKindLabels[it.Kind], it.Kind, "Proposal"),
			Claim:     firstNonEmpty(it.Claim, it.Name),
			Words:     it.Words,
			Meta:      joinNonEmpty(" · ", it.Date, refsText("supersedes", it.Supersedes), refsText("conflicts with", it.ConflictsWith)),
			Rejected:  it.State == "check_rejected",
			Compacted: compacted[it.Run],
		}
		if len(it.Overlaps) > 0 {
			iv.Overlaps = "Overlaps memory: " + strings.Join(it.Overlaps, ", ")
		}
		if !iv.Rejected {
			v.ToReview++
		}
		if iv.Rejected {
			iv.Reasons = "Rejected by import check: " + strings.Join(it.Reasons, ", ")
		}
		v.Items = append(v.Items, iv)
	}
	for _, l := range doc.Loops {
		v.Loops = append(v.Loops, ImportLoopView{Name: l.Name, CanRequest: l.CanRequest, Refusal: l.Refusal})
	}
	return v, nil
}

func importsToShow(items []MemoryImportItem) bool {
	return slices.ContainsFunc(items, func(it MemoryImportItem) bool { return it.State != "accepted" && it.State != "rejected" })
}

func refsText(label string, ids []string) string {
	if len(ids) == 0 {
		return ""
	}
	return label + " " + strings.Join(ids, ", ")
}
