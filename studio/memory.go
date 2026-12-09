package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const maxQuery = 200

var recordID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

type MemoryView struct {
	Available   bool
	Error       string
	Project     string
	Store       string
	Stores      []StoreTabView
	Records     int
	Reach       string
	Query       string
	Searched    bool
	Results     []ResultView
	SearchError string
	Due         []DueView
	DueError    string
	Decisions   []LinkView
	IndexFile   string
	Index       []LinkView
	Record      *RecordView
	RecordError string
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
	ClaimParagraphs []string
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
	return memoryQuery{project: project, q: q, record: id}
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

func dueCount(ctx context.Context, b Backend) int {
	m, ok := b.(MemoryBackend)
	if !ok {
		return 0
	}
	var due MemoryDue
	if decodeInto(&due)(m.MemoryDue(ctx)) != nil {
		return 0
	}
	n := 0
	for _, d := range due.Items {
		if d.State == "due" {
			n++
		}
	}
	return n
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

func buildMemory(ctx context.Context, b Backend, q memoryQuery, now time.Time) *MemoryView {
	m, ok := memoryOpsFor(b, q.project)
	if !ok {
		return &MemoryView{}
	}
	v := &MemoryView{Available: true, Project: q.project, Query: q.q}
	var idx MemoryIndex
	if err := decodeInto(&idx)(m.index(ctx)); err != nil {
		v.Error = err.Error()
	} else {
		v.Project = firstNonEmpty(idx.Store.Slug, q.project)
		v.Store, v.Records, v.Reach, v.IndexFile = idx.Store.Name, idx.Store.Records, idx.Store.Reach, idx.File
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
	}
	var due MemoryDue
	if err := decodeInto(&due)(m.due(ctx)); err != nil {
		v.DueError = err.Error()
	} else {
		for _, d := range due.Items {
			v.Due = append(v.Due, dueView(d, now))
		}
	}
	var decisions MemoryDecisions
	if decodeInto(&decisions)(m.decisions(ctx)) == nil {
		for _, d := range decisions.Items {
			v.Decisions = append(v.Decisions, LinkView{ID: d.ID, Href: memoryHref(v.Project, q.q, d.ID), Title: d.Title, Date: dateText(d.DecidedAt)})
		}
	}
	selected := q.record
	if q.q != "" {
		v.Searched = true
		var recall MemoryRecall
		if err := decodeInto(&recall)(m.recall(ctx, q.q)); err != nil {
			v.SearchError = err.Error()
		} else {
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
		var rec MemoryRecord
		if err := decodeInto(&rec)(m.record(ctx, selected)); err != nil {
			v.RecordError = "No record " + selected + "."
		} else {
			v.Record = recordView(rec, v.Project, q.q)
		}
	}
	return v
}

func buildMemoryRecord(ctx context.Context, b Backend, q memoryQuery) *MemoryView {
	m, ok := memoryOpsFor(b, q.project)
	if !ok {
		return &MemoryView{}
	}
	v := &MemoryView{Available: true, Project: q.project, Query: q.q}
	if q.record != "" {
		var rec MemoryRecord
		if err := decodeInto(&rec)(m.record(ctx, q.record)); err != nil {
			v.RecordError = "No record " + q.record + "."
		} else {
			v.Record = recordView(rec, v.Project, q.q)
		}
	}
	return v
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
		ClaimParagraphs: splitParagraphs(r.Claim),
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

func dateText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02")
}

func (v *MemoryView) ResultsLine() string {
	return plural(len(v.Results), "result") + " for “" + v.Query + "”"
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
