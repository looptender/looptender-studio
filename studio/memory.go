package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxQuery = 200

var recordID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type MemoryView struct {
	Available       bool
	NoStore         string
	OtherStores     bool
	Failed          *FailedRead
	Project         string
	Store           string
	Stores          []StoreTabView
	Records         int
	Reach           string
	Query           string
	Searched        bool
	Results         []ResultView
	SearchFailed    *FailedRead
	Due             []DueView
	DueFailed       *FailedRead
	DueLeftOut      bool
	DueUnknown      bool
	Decisions       []LinkView
	DecisionsFailed *FailedRead
	IndexFile       string
	Index           []LinkView
	IndexFailed     *FailedRead
	Record          *RecordView
	RecordError     string
	RecordFailed    *FailedRead
	SharedHref      string
	SharedOn        bool
	Shared          *SharedView
	SharedLink      *LinkView
	Imports         *ImportsView

	Unread       []UnreadView
	SearchUnread []UnreadView
	notesOnly    bool
}

type SharedView struct {
	Missing  bool
	Failed   *FailedRead
	Title    string
	File     string
	Revision string
	Meta     string
	Intro    []string
	Rules    []SharedRuleView
	Rule     *SharedRuleView
	Omitted  int
	Receipts []ReceiptView
	Unread   bool
	NoRecord bool
}

type SharedRuleView struct {
	Number     int
	Title      string
	Summary    string
	Href       string
	Selected   bool
	Paragraphs []string
}

type ReceiptView struct {
	Project string
	Detail  string
	Class   string
	Tip     string
}

type ClaimParagraph struct {
	Parts []ClaimPart
}

type ClaimPart struct {
	Text string
	Href string
}

type StoreTabView struct {
	Slug     string
	Name     string
	Href     string
	Selected bool
}

type ResultView struct {
	ID       string
	Href     string
	Title    string
	Summary  string
	Meta     string
	Status   string
	Selected bool
}

type DueView struct {
	ID      string
	Title   string
	Class   string
	Label   string
	Meta    string
	Actions []string
}

type LinkView struct {
	ID       string
	Href     string
	Title    string
	Date     string
	Line     string
	Selected bool
}

type RecordView struct {
	ID              string
	Kind            string
	Status          string
	Title           string
	Claim           string
	ClaimParagraphs []ClaimParagraph
	Words           string
	Provenance      []Cell
	Supersedes      []LinkView
	SupersededBy    []LinkView
	Related         []LinkView
}

type memoryQuery struct {
	project string
	q       string
	record  string
	shared  bool
	rule    int
}

func parseMemoryQuery(values url.Values) memoryQuery {
	project := strings.TrimSpace(values.Get("project"))
	if project == "" {
		project = strings.TrimSpace(values.Get("slug"))
	}
	if !recordID.MatchString(project) {
		project = ""
	}
	q := capQuery(strings.TrimSpace(strings.ToValidUTF8(values.Get("q"), "")))
	id := values.Get("record")
	if !recordID.MatchString(id) {
		id = ""
	}
	out := memoryQuery{project: project, q: q, record: id}
	if values.Get("shared") == "1" {
		out.shared = true
		if n, err := strconv.Atoi(values.Get("rule")); err == nil && n > 0 && n < 1000 {
			out.rule = n
		}
	}
	return out
}

func capQuery(q string) string {
	for len(q) > maxQuery {
		_, size := utf8.DecodeLastRuneInString(q)
		q = q[:len(q)-size]
	}
	return q
}

func memoryHref(project, q, id string) string {
	v := url.Values{}
	if project != "" {
		v.Set("project", project)
	}
	if q != "" {
		v.Set("q", q)
	}
	if id != "" {
		v.Set("record", id)
	}
	if len(v) == 0 {
		return "memory"
	}
	return "memory?" + v.Encode()
}

const sharedRulesToken = "shared/memory/RULES.md"

func sharedHref(project string, rule int) string {
	v := url.Values{}
	if project != "" {
		v.Set("project", project)
	}
	v.Set("shared", "1")
	if rule > 0 {
		v.Set("rule", strconv.Itoa(rule))
	}
	return "memory?" + v.Encode()
}

func decodeInto(into any) func(json.RawMessage, error) error {
	return func(raw json.RawMessage, err error) error {
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, into); err != nil {
			return fmt.Errorf("memory: %w", err)
		}
		return nil
	}
}

func dueCount(ctx context.Context, b Backend) (int, bool) {
	m, ok := b.(MemoryBackend)
	if !ok {
		return 0, false
	}
	raw, err := m.MemoryDue(ctx)
	due, err := decodeMemory(raw, err, func(d MemoryDue) bool { return d.Items != nil })
	if err != nil {
		return 0, !storeGone(err)
	}
	n := 0
	for _, d := range due.Items {
		if d.State == "due" {
			n++
		}
	}
	return n, false
}

type memoryOps struct {
	index     func(context.Context) (json.RawMessage, error)
	recall    func(context.Context, string) (json.RawMessage, error)
	due       func(context.Context) (json.RawMessage, error)
	decisions func(context.Context) (json.RawMessage, error)
	record    func(context.Context, string) (json.RawMessage, error)
}

func memoryOpsFor(b Backend, project string) (memoryOps, bool) {
	if mp, ok := b.(MemoryProjectBackend); ok {
		return memoryOps{
			index: func(ctx context.Context) (json.RawMessage, error) { return mp.MemoryIndexFor(ctx, project) },
			recall: func(ctx context.Context, q string) (json.RawMessage, error) {
				return mp.MemoryRecallFor(ctx, project, q)
			},
			due:       func(ctx context.Context) (json.RawMessage, error) { return mp.MemoryDueFor(ctx, project) },
			decisions: func(ctx context.Context) (json.RawMessage, error) { return mp.MemoryDecisionsFor(ctx, project) },
			record: func(ctx context.Context, id string) (json.RawMessage, error) {
				return mp.MemoryRecordFor(ctx, project, id)
			},
		}, true
	}
	if m, ok := b.(MemoryBackend); ok {
		return memoryOps{
			index:     m.MemoryIndex,
			recall:    m.MemoryRecall,
			due:       m.MemoryDue,
			decisions: m.MemoryDecisions,
			record:    m.MemoryRecord,
		}, true
	}
	return memoryOps{}, false
}

func buildMemory(ctx context.Context, b Backend, q memoryQuery, now time.Time, kept *keptReads) *MemoryView {
	m, ok := memoryOpsFor(b, q.project)
	if !ok {
		return &MemoryView{}
	}
	v := &MemoryView{Available: true, Project: q.project, Query: q.q}
	read := keptReader{kept: kept, now: now}
	raw, err := m.index(ctx)
	idx, failed := readKept(read, "index", q.project, raw, err,
		func(d MemoryIndex) bool { return d.Entries != nil },
		func(d MemoryIndex) bool { return len(d.Entries) > 0 })
	if named, ok := b.(MemoryProjectBackend); ok && q.project == "" && failed != nil && !storeGone(err) && idx.Store.Slug != "" {
		if _, err := named.MemoryIndexFor(ctx, idx.Store.Slug); storeGone(err) {
			kept.dropStore(idx.Store.Slug, answers(err, noMemoryStore))
			idx, failed.LastRead = MemoryIndex{}, ""
		} else {
			m, _ = memoryOpsFor(b, idx.Store.Slug)
		}
	}
	if storeGone(err) {
		v, idx, failed = v.withoutStore(err, kept), MemoryIndex{}, nil
	}
	v.Failed, v.IndexFailed = failed, failed
	if failed != nil {
		v.IndexFailed = v.showOnce(failed)
	}
	if v.NoStore == "" && (failed == nil || failed.LastRead != "") {
		v.Project = firstNonEmpty(idx.Store.Slug, q.project)
		v.Store, v.Records, v.Reach, v.IndexFile = idx.Store.Name, idx.Store.Records, idx.Store.Reach, idx.File
		v.addUnread(idx.Unread)
		v.notesOnly = v.RecordsLeftOut()
		for _, st := range idx.Stores {
			v.Stores = append(v.Stores, StoreTabView{
				Slug:     st.Slug,
				Name:     firstNonEmpty(st.Name, st.Slug),
				Href:     memoryHref(st.Slug, "", ""),
				Selected: st.Slug == v.Project,
			})
		}
		for _, e := range idx.Entries {
			v.Index = append(v.Index, LinkView{ID: e.ID, Href: memoryHref(v.Project, q.q, e.ID), Title: e.Title, Line: e.Line})
		}
		if idx.SharedRules != nil {
			v.SharedLink = &LinkView{Href: sharedHref(v.Project, 0), Title: idx.SharedRules.Title, Line: idx.SharedRules.Line}
		}
	}
	if sb, ok := b.(MemorySharedBackend); ok {
		raw, err := sb.MemoryShared(ctx)
		shared, failed := readKept(read, "shared", "", raw, err,
			func(d MemoryShared) bool { return d.Rules != nil },
			func(d MemoryShared) bool { return len(d.Rules) > 0 })
		missing := answers(err, noSharedRules)
		if missing {
			kept.drop("shared", "")
			failed, v.SharedLink = nil, nil
		}
		readable := !missing && (failed == nil || failed.LastRead != "")
		if readable {
			v.SharedOn = true
			v.SharedHref = sharedHref(v.Project, 0)
			if len(v.Stores) == 0 && v.Store != "" {
				v.Stores = []StoreTabView{{Slug: v.Project, Name: v.Store, Href: memoryHref(v.Project, "", ""), Selected: true}}
			}
		}
		if q.shared {
			v.Shared = &SharedView{Missing: missing}
			if readable {
				v.Shared = sharedView(shared, v.Project, q.rule, idx.Stores, now)
			}
			v.Shared.Failed = failed
			for i := range v.Stores {
				v.Stores[i].Selected = false
			}
			return v
		}
	}
	if v.NoStore != "" {
		return v
	}
	v.Imports, err = buildImports(ctx, b, v.Project, read)
	if storeGone(err) {
		return v.withoutStore(err, kept)
	}
	if v.Imports != nil {
		v.Imports.Failed = v.showOnce(v.Imports.Failed)
	}
	raw, err = m.decisions(ctx)
	if storeGone(err) {
		return v.withoutStore(err, kept)
	}
	decisions, decisionsFailed := readKept(read, "decisions", v.Project, raw, err,
		func(d MemoryDecisions) bool { return d.Items != nil },
		func(d MemoryDecisions) bool { return len(d.Items) > 0 })
	v.addUnread(decisions.Unread)
	raw, err = m.due(ctx)
	if storeGone(err) {
		return v.withoutStore(err, kept)
	}
	due, dueFailed := readKept(read, "due", v.Project, raw, err,
		func(d MemoryDue) bool { return d.Items != nil },
		func(d MemoryDue) bool { return len(d.Items) > 0 })
	if v.RecordsLeftOut() {
		if decisionsFailed != nil {
			decisions.Items, decisionsFailed.LastRead = nil, ""
		}
		if dueFailed != nil {
			due.Items, dueFailed.LastRead = nil, ""
		}
	}
	v.DueLeftOut = len(due.Items) == 0 && v.RecordsLeftOut()
	v.DueUnknown = v.DueLeftOut
	if dueFailed != nil {
		v.DueLeftOut = v.unreadSays(dueFailed.Reason)
		v.DueUnknown = true
	}
	due.Items = withoutDueActions(due.Items, dueFailed)
	v.DueFailed, v.DecisionsFailed = v.showOnce(dueFailed), v.showOnce(decisionsFailed)
	for _, d := range due.Items {
		v.Due = append(v.Due, dueView(d, now))
	}
	for _, d := range decisions.Items {
		v.Decisions = append(v.Decisions, LinkView{ID: d.ID, Href: memoryHref(v.Project, q.q, d.ID), Title: d.Title, Date: dateText(d.DecidedAt)})
	}
	selected := q.record
	if q.q != "" {
		v.Searched = true
		raw, err := m.recall(ctx, q.q)
		if storeGone(err) {
			return v.withoutStore(err, kept)
		}
		if recall, err := decodeMemory(raw, err, func(d MemoryRecall) bool { return d.Results != nil }); err != nil {
			v.SearchFailed = v.showOnce(&FailedRead{Reason: err.Error()})
		} else {
			v.addSearchUnread(recall.Unread)
			if selected == "" && len(recall.Results) > 0 {
				selected = recall.Results[0].ID
			}
			for _, r := range recall.Results {
				v.Results = append(v.Results, ResultView{
					ID:       r.ID,
					Href:     memoryHref(v.Project, q.q, r.ID),
					Title:    r.Title,
					Summary:  r.Summary,
					Meta:     joinNonEmpty(" · ", r.Kind, dateText(r.RecordedAt), r.File),
					Status:   r.Status,
					Selected: r.ID == selected,
				})
			}
		}
	}
	if selected != "" {
		for i := range v.Index {
			v.Index[i].Selected = v.Index[i].ID == selected
		}
		for i := range v.Decisions {
			v.Decisions[i].Selected = v.Decisions[i].ID == selected
		}
		if err := v.readRecord(ctx, m, selected, q.q, v.RecordsLeftOut); storeGone(err) {
			return v.withoutStore(err, kept)
		}
	}
	return v
}

func buildMemoryRecord(ctx context.Context, b Backend, q memoryQuery, kept *keptReads) *MemoryView {
	m, ok := memoryOpsFor(b, q.project)
	if !ok {
		return &MemoryView{}
	}
	v := &MemoryView{Available: true, Project: q.project, Query: q.q}
	if q.record != "" {
		if err := v.readRecord(ctx, m, q.record, q.q, func() bool { return recordsLeftOut(ctx, m) }); storeGone(err) {
			gone := v.withoutStore(err, kept)
			gone.RecordError = gone.NoStore
			return gone
		}
	}
	return v
}

func (v *MemoryView) readRecord(ctx context.Context, m memoryOps, id, query string, leftOut func() bool) error {
	raw, err := m.record(ctx, id)
	rec, err := decodeMemory(raw, err, func(d MemoryRecord) bool { return d.ID != "" })
	switch {
	case storeGone(err):
	case err == nil:
		v.Record = recordView(rec, v.Project, query)
	case leftOut():
		v.RecordError = "Can't look up " + id + ": this project's records are not shown because they could not all be read."
	case answers(err, noSuchRecord):
		v.RecordError = "No record " + id + "."
	default:
		v.RecordError = "Can't read " + id + "."
		v.RecordFailed = &FailedRead{Reason: err.Error()}
	}
	return err
}

func sharedView(d MemoryShared, project string, rule int, stores []MemoryStoreOption, now time.Time) *SharedView {
	v := &SharedView{Title: d.Title, File: d.File, Revision: d.Revision, Intro: splitParagraphs(d.Intro), Omitted: d.Omitted}
	revision := ""
	if d.Revision != "" {
		revision = "Rev " + d.Revision
	}
	modified := ""
	if !d.ModifiedAt.IsZero() {
		modified = "edited " + age(now, d.ModifiedAt) + " ago"
	}
	v.Meta = joinNonEmpty(" · ", revision, d.RevisedOn, modified)
	for _, r := range d.Rules {
		rv := SharedRuleView{Number: r.Number, Title: r.Title, Summary: r.Summary, Href: sharedHref(project, r.Number), Selected: r.Number == rule}
		if rv.Selected {
			rv.Paragraphs = splitParagraphs(r.Text)
			sel := rv
			v.Rule = &sel
		}
		v.Rules = append(v.Rules, rv)
	}
	if d.Receipts == nil {
		v.NoRecord = true
		return v
	}
	seen := map[string]bool{}
	for _, r := range d.Receipts.Projects {
		rc := ReceiptView{Project: r.Project, Detail: joinNonEmpty(" · ", "rev "+r.Revision, r.ReadOn), Class: "good", Tip: "Receipt for the current revision"}
		if d.Revision != "" && r.Revision != d.Revision {
			rc.Class = "older"
			rc.Tip = "Latest receipt is for revision " + r.Revision + ", not " + d.Revision
		}
		seen[receiptKey(r.Project)] = true
		v.Receipts = append(v.Receipts, rc)
	}
	for _, st := range stores {
		name := firstNonEmpty(st.Name, st.Slug)
		if seen[receiptKey(name)] || seen[receiptKey(st.Slug)] {
			continue
		}
		v.Receipts = append(v.Receipts, ReceiptView{Project: name, Detail: "no receipt", Class: "muted", Tip: "No receipt in " + d.Receipts.File})
	}
	return v
}

func receiptKey(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func claimParagraphs(text string, link string) []ClaimParagraph {
	var out []ClaimParagraph
	for _, p := range splitParagraphs(text) {
		var parts []ClaimPart
		rest := p
		for link != "" {
			before, after, ok := strings.Cut(rest, sharedRulesToken)
			if !ok {
				break
			}
			if before != "" {
				parts = append(parts, ClaimPart{Text: before})
			}
			parts = append(parts, ClaimPart{Text: "Shared rules", Href: link})
			rest = after
		}
		if rest != "" {
			parts = append(parts, ClaimPart{Text: rest})
		}
		out = append(out, ClaimParagraph{Parts: parts})
	}
	return out
}

func dueView(d DueItem, now time.Time) DueView {
	v := DueView{ID: d.ID, Title: d.Title, Label: d.Label, Class: "calm", Actions: d.Actions}
	if d.State == "due" {
		v.Class = "attn"
	}
	meta := d.Trigger
	if d.FiredAt != nil {
		meta = joinNonEmpty(" · ", meta, "fired "+age(now, *d.FiredAt)+" ago")
	}
	v.Meta = meta
	return v
}

func splitParagraphs(text string) []string {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	var out []string
	var buf []string
	flush := func() {
		if len(buf) == 0 {
			return
		}
		p := strings.TrimSpace(strings.Join(buf, "\n"))
		if p != "" {
			out = append(out, p)
		}
		buf = nil
	}
	for _, line := range strings.Split(normalized, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		buf = append(buf, strings.TrimRight(line, " \t"))
	}
	flush()
	return out
}

func recordView(r MemoryRecord, project, q string) *RecordView {
	links := func(refs []RecordRef) []LinkView {
		var out []LinkView
		for _, x := range refs {
			out = append(out, LinkView{ID: x.ID, Href: memoryHref(project, q, x.ID), Title: x.Title, Line: x.Summary})
		}
		return out
	}
	return &RecordView{
		ID:              r.ID,
		Kind:            r.Kind,
		Status:          r.Status,
		Title:           r.Title,
		Claim:           r.Claim,
		ClaimParagraphs: claimParagraphs(r.Claim, sharedLinkFor(r, project)),
		Words:           r.Words,
		Provenance: []Cell{
			{Label: "Source", Value: r.Provenance.Source},
			{Label: "Recorded", Value: r.Provenance.RecordedAt.UTC().Format("2006-01-02 15:04") + " UTC", Class: "mono"},
			{Label: "By", Value: r.Provenance.By},
			{Label: "File", Value: r.Provenance.File, Class: "mono"},
			{Label: "Digest", Value: r.Provenance.Digest, Class: "mono"},
		},
		Supersedes:   links(r.Supersedes),
		SupersededBy: links(r.SupersededBy),
		Related:      links(r.Related),
	}
}

func sharedLinkFor(r MemoryRecord, project string) string {
	if !r.SharedRules {
		return ""
	}
	return sharedHref(project, 0)
}

func dateText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

func (v *MemoryView) ResultsLine() string {
	if v.SearchFailed != nil {
		return "“" + v.Query + "”"
	}
	if !v.RecordsLeftOut() {
		return plural(len(v.Results), "result") + " for “" + v.Query + "”"
	}
	line := plural(len(v.Results), "note") + " for “" + v.Query + "”"
	if len(v.Results) > 0 {
		line += " · records not searched"
	}
	return line
}

func (v *MemoryView) DueNow() int {
	n := 0
	for _, d := range v.Due {
		if d.Class == "attn" {
			n++
		}
	}
	return n
}
