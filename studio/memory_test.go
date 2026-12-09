package studio

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestQueryIsCutOnARuneBoundary(t *testing.T) {
	long := strings.Repeat("é", 150)
	q := parseMemoryQuery(url.Values{"q": {long}}).q
	if !utf8.ValidString(q) || len(q) > maxQuery || len(q) != 200 {
		t.Errorf("query of %d bytes, valid %v; want 200 valid bytes", len(q), utf8.ValidString(q))
	}
	q = parseMemoryQuery(url.Values{"q": {"a" + long}}).q
	if !utf8.ValidString(q) || len(q) != 199 {
		t.Errorf("query of %d bytes, valid %v; want 199 valid bytes", len(q), utf8.ValidString(q))
	}
	if q := parseMemoryQuery(url.Values{"q": {"route\xff order"}}).q; q != "route order" {
		t.Errorf("query %q, want invalid bytes dropped", q)
	}
}

func TestRecordIDMustMatchItsGrammar(t *testing.T) {
	for id, want := range map[string]string{
		"route-order-example-batch": "route-order-example-batch",
		"../secret":                 "",
		"a/b":                       "",
		".hidden":                   "",
		strings.Repeat("a", 129):    "",
	} {
		if got := parseMemoryQuery(url.Values{"record": {id}}).record; got != want {
			t.Errorf("record %q parsed as %q, want %q", id, got, want)
		}
	}
}

func TestProjectQueryMustMatchGrammar(t *testing.T) {
	for raw, want := range map[string]string{
		"example-alpha":          "example-alpha",
		"../secret":              "",
		"a/b":                    "",
		".hidden":                "",
		strings.Repeat("a", 129): "",
	} {
		if got := parseMemoryQuery(url.Values{"project": {raw}}).project; got != want {
			t.Errorf("project %q parsed as %q, want %q", raw, got, want)
		}
	}
	if got := parseMemoryQuery(url.Values{"slug": {"example-beta"}}).project; got != "example-beta" {
		t.Errorf("slug fallback parsed as %q, want example-beta", got)
	}
}

type multiProjectMemoryBackend struct {
	stores []MemoryStoreOption
	due    []DueItem
	claim  string
}

func (b multiProjectMemoryBackend) Info(context.Context, string) (json.RawMessage, error) {
	return json.Marshal(Info{SchemaVersion: 2, Changes: "off"})
}

func (b multiProjectMemoryBackend) Snapshot(context.Context) (json.RawMessage, error) {
	return json.Marshal(Snapshot{SchemaVersion: 2, ReadAt: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC), Complete: true, NeedsYou: []Need{}, Loops: []Loop{}, Accounts: AccountsPart{State: "available", Complete: true, Items: []Account{}}})
}

func (b multiProjectMemoryBackend) Subscribe(context.Context) (<-chan json.RawMessage, error) {
	ch := make(chan json.RawMessage)
	close(ch)
	return ch, nil
}

func (b multiProjectMemoryBackend) Prepare(context.Context, string, string, json.RawMessage, string) (json.RawMessage, error) {
	return nil, errors.New("unused")
}

func (b multiProjectMemoryBackend) Confirm(context.Context, string, string, json.RawMessage, string) (json.RawMessage, error) {
	return nil, errors.New("unused")
}

func (b multiProjectMemoryBackend) pick(project string) (MemoryStoreOption, error) {
	if len(b.stores) == 0 {
		return MemoryStoreOption{}, errors.New("No memory store is named.")
	}
	if project == "" {
		return b.stores[0], nil
	}
	for _, st := range b.stores {
		if st.Slug == project {
			return st, nil
		}
	}
	return MemoryStoreOption{}, errors.New("No such memory store.")
}

func (b multiProjectMemoryBackend) MemoryIndex(ctx context.Context) (json.RawMessage, error) {
	return b.MemoryIndexFor(ctx, "")
}

func (b multiProjectMemoryBackend) MemoryRecall(ctx context.Context, q string) (json.RawMessage, error) {
	return b.MemoryRecallFor(ctx, "", q)
}

func (b multiProjectMemoryBackend) MemoryDue(ctx context.Context) (json.RawMessage, error) {
	return b.MemoryDueFor(ctx, "")
}

func (b multiProjectMemoryBackend) MemoryDecisions(ctx context.Context) (json.RawMessage, error) {
	return b.MemoryDecisionsFor(ctx, "")
}

func (b multiProjectMemoryBackend) MemoryRecord(ctx context.Context, id string) (json.RawMessage, error) {
	return b.MemoryRecordFor(ctx, "", id)
}

func (b multiProjectMemoryBackend) MemoryIndexFor(_ context.Context, project string) (json.RawMessage, error) {
	st, err := b.pick(project)
	if err != nil {
		return nil, err
	}
	return json.Marshal(MemoryIndex{
		SchemaVersion: 2,
		ReadAt:        time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC),
		Store:         MemoryStore{Slug: st.Slug, Name: st.Name, Records: 1, Reach: "loopback"},
		Stores:        b.stores,
		File:          "MEMORY.md",
		Entries:       []IndexEntry{{ID: st.Slug + "-note", Title: st.Name + " entry", Line: "Summary for " + st.Name}},
	})
}

func (b multiProjectMemoryBackend) MemoryRecallFor(_ context.Context, project, q string) (json.RawMessage, error) {
	st, err := b.pick(project)
	if err != nil {
		return nil, err
	}
	return json.Marshal(MemoryRecall{
		SchemaVersion: 2,
		Query:         q,
		Results:       []RecallResult{{ID: st.Slug + "-note", Title: st.Name + " result", Kind: "note", Status: "current", Summary: "Matched in " + st.Name, File: "note.md", RecordedAt: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC)}},
	})
}

func (b multiProjectMemoryBackend) MemoryDueFor(_ context.Context, project string) (json.RawMessage, error) {
	if _, err := b.pick(project); err != nil {
		return nil, err
	}
	items := b.due
	if items == nil {
		items = []DueItem{}
	}
	return json.Marshal(MemoryDue{SchemaVersion: 2, ReadAt: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC), Items: items})
}

func (b multiProjectMemoryBackend) MemoryDecisionsFor(_ context.Context, project string) (json.RawMessage, error) {
	if _, err := b.pick(project); err != nil {
		return nil, err
	}
	return json.Marshal(MemoryDecisions{SchemaVersion: 2, Items: []DecisionItem{}})
}

func (b multiProjectMemoryBackend) MemoryRecordFor(_ context.Context, project, id string) (json.RawMessage, error) {
	st, err := b.pick(project)
	if err != nil {
		return nil, err
	}
	if id != st.Slug+"-note" {
		return nil, errors.New("No such record.")
	}
	claim := b.claim
	if claim == "" {
		claim = "Claim from " + st.Name
	}
	return json.Marshal(MemoryRecord{
		SchemaVersion: 2,
		ID:            id,
		Kind:          "note",
		Status:        "current",
		Title:         st.Name + " entry",
		Claim:         claim,
		Provenance:    Provenance{Source: "memory note", RecordedAt: time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC), File: "note.md", Digest: "sha256:0000000000000000000000000000000000000000000000000000000000000000"},
		Supersedes:    []RecordRef{},
		SupersededBy:  []RecordRef{},
		Related:       []RecordRef{},
	})
}

func TestMultiProjectMemorySelectorAndSingleStoreControl(t *testing.T) {
	multi := New(multiProjectMemoryBackend{stores: []MemoryStoreOption{{Slug: "alpha", Name: "alpha"}, {Slug: "beta", Name: "beta"}}})
	rec := httptest.NewRecorder()
	multi.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/memory", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `class="mem-stores"`) || !strings.Contains(body, `href="memory?project=beta"`) || !strings.Contains(body, `name="project" value="alpha"`) || !strings.Contains(body, "alpha entry") {
		t.Fatalf("multi-project default view:\n%s", body)
	}
	rec = httptest.NewRecorder()
	multi.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/memory?project=beta&q=route", nil))
	body = rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, `name="project" value="beta"`) || !strings.Contains(body, "beta result") || !strings.Contains(body, "Claim from beta") || !strings.Contains(body, `project=beta&amp;q=route&amp;record=beta-note`) {
		t.Fatalf("multi-project beta search view:\n%s", body)
	}
	single := New(multiProjectMemoryBackend{stores: []MemoryStoreOption{{Slug: "solo", Name: "solo"}}})
	rec = httptest.NewRecorder()
	single.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/memory", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `class="mem-stores"`) {
		t.Fatalf("single-store view should not render store switcher:\n%s", rec.Body.String())
	}
}

func TestDueHeaderCountMatchesRenderedItems(t *testing.T) {
	upcomingOnly := New(multiProjectMemoryBackend{
		stores: []MemoryStoreOption{{Slug: "alpha", Name: "alpha"}},
		due: []DueItem{
			{ID: "lane-obligation", Title: "Check lane obligation", State: "upcoming", Label: "in 1d", Trigger: "tomorrow", Actions: []string{"resolve", "defer"}},
		},
	})
	rec := httptest.NewRecorder()
	upcomingOnly.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/memory", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	if !strings.Contains(body, `<h2 id="h-due">Due <span class="count-badge">1</span></h2>`) {
		t.Fatalf("expected Due count badge 1 without attn for 1 upcoming item:\n%s", body)
	}
	if !strings.Contains(body, `data-due="lane-obligation"`) {
		t.Fatalf("expected lane-obligation due item rendered:\n%s", body)
	}

	mixed := New(multiProjectMemoryBackend{
		stores: []MemoryStoreOption{{Slug: "alpha", Name: "alpha"}},
		due: []DueItem{
			{ID: "due-now", Title: "Act now", State: "due", Label: "Due now", Trigger: "now", Actions: []string{"resolve"}},
			{ID: "later", Title: "Check later", State: "upcoming", Label: "in 2d", Trigger: "in 2d", Actions: []string{"defer"}},
		},
	})
	rec = httptest.NewRecorder()
	mixed.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/memory", nil))
	body = rec.Body.String()
	if !strings.Contains(body, `<h2 id="h-due">Due <span class="count-badge attn">2</span></h2>`) {
		t.Fatalf("expected Due count badge 2 with attn for mixed due items:\n%s", body)
	}
}

func TestMemoryRecordFragmentParagraphsEscapingAndSelection(t *testing.T) {
	h := New(multiProjectMemoryBackend{
		stores: []MemoryStoreOption{{Slug: "alpha", Name: "alpha"}},
		claim:  "First paragraph with <b>literal</b>.\nLine two.\n\nSecond paragraph <script>alert(1)</script>.",
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/memory?project=alpha&record=alpha-note", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	for _, want := range []string{
		`class="section-head compact"`,
		`No decisions recorded.`,
		`class="index-item selected" data-record="alpha-note"`,
		`aria-current="true"`,
		`<p>First paragraph with &lt;b&gt;literal&lt;/b&gt;.`,
		`<p>Second paragraph &lt;script&gt;alert(1)&lt;/script&gt;.</p>`,
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("memory page missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, `class="mem-two"`) || strings.Contains(body, `<script>alert(1)</script>`) {
		t.Fatalf("memory page had forbidden markup:\n%s", body)
	}

	frag := httptest.NewRecorder()
	h.ServeHTTP(frag, httptest.NewRequest(http.MethodGet, "/memory/record?project=alpha&record=alpha-note", nil))
	fragBody := frag.Body.String()
	if frag.Code != http.StatusOK || !strings.Contains(fragBody, `<aside class="mem-r"`) || !strings.Contains(fragBody, `data-record-id="alpha-note"`) || strings.Contains(fragBody, "<html") {
		t.Fatalf("unexpected memory record fragment:\n%s", fragBody)
	}

	emptyFrag := httptest.NewRecorder()
	h.ServeHTTP(emptyFrag, httptest.NewRequest(http.MethodGet, "/memory/record", nil))
	if emptyFrag.Code != http.StatusOK || !strings.Contains(emptyFrag.Body.String(), "Search, or pick a decision or an index entry") {
		t.Fatalf("unexpected empty memory record fragment:\n%s", emptyFrag.Body.String())
	}
}
