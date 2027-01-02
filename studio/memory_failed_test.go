package studio_test

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const (
	exampleFailure  = "Example read failure."
	unreadableReply = "The answer is in a form this Studio does not read."
	tryAgain        = ">Try again</a>"
)

type failingMemory struct {
	*fixturecore.Core
	fail  map[string]bool
	reply map[string]string
	slug  string
}

func newFailingMemory() *failingMemory {
	return &failingMemory{Core: fixturecore.New(nil), fail: map[string]bool{}, reply: map[string]string{}}
}

func (b *failingMemory) answer(name string, raw json.RawMessage, err error) (json.RawMessage, error) {
	if b.fail[name] {
		return nil, errors.New(exampleFailure)
	}
	if reply, ok := b.reply[name]; ok {
		return json.RawMessage(reply), nil
	}
	return raw, err
}

func (b *failingMemory) MemoryIndex(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.MemoryIndex(ctx)
	if b.slug != "" && err == nil {
		var idx studio.MemoryIndex
		if err := json.Unmarshal(raw, &idx); err != nil {
			return nil, err
		}
		idx.Store.Slug = b.slug
		raw, err = json.Marshal(idx)
	}
	return b.answer("index", raw, err)
}

func (b *failingMemory) MemoryDue(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.MemoryDue(ctx)
	return b.answer("due", raw, err)
}

func (b *failingMemory) MemoryDecisions(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.MemoryDecisions(ctx)
	return b.answer("decisions", raw, err)
}

func (b *failingMemory) MemoryImports(ctx context.Context, project string) (json.RawMessage, error) {
	raw, err := b.Core.MemoryImports(ctx, project)
	return b.answer("imports", raw, err)
}

func (b *failingMemory) MemoryShared(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.MemoryShared(ctx)
	return b.answer("shared", raw, err)
}

func (b *failingMemory) MemoryRecall(ctx context.Context, q string) (json.RawMessage, error) {
	raw, err := b.Core.MemoryRecall(ctx, q)
	return b.answer("recall", raw, err)
}

func (b *failingMemory) MemoryRecord(ctx context.Context, id string) (json.RawMessage, error) {
	raw, err := b.Core.MemoryRecord(ctx, id)
	return b.answer("record", raw, err)
}

func served(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	return html.UnescapeString(get(t, h, path).Body.String())
}

func section(t *testing.T, body, id string) string {
	t.Helper()
	at := strings.Index(body, `aria-labelledby="`+id+`"`)
	if at < 0 {
		t.Fatalf("page lacks the section %s", id)
	}
	out, _, ok := strings.Cut(body[at:], "</section>")
	if !ok {
		t.Fatalf("section %s does not end", id)
	}
	return out
}

func TestMemoryDecisionsThatFailAreNotCalledNone(t *testing.T) {
	for name, reply := range map[string]string{
		"refused":           "",
		"not JSON":          "<html>",
		"null":              "null",
		"no list":           `{"schemaVersion":2}`,
		"a null list":       `{"schemaVersion":2,"items":null}`,
		"a newer document":  `{"schemaVersion":99,"items":[]}`,
		"a list of numbers": `{"schemaVersion":2,"items":[1]}`,
	} {
		t.Run(name, func(t *testing.T) {
			b, reason := newFailingMemory(), exampleFailure
			if reply == "" {
				b.fail["decisions"] = true
			} else {
				b.reply["decisions"], reason = reply, unreadableReply
			}
			body := section(t, page(t, b, "/memory"), "h-decisions")
			wantPage(t, body, []string{`<p class="error-line" role="alert">Can't read decisions.`, reason, tryAgain}, []string{"No decisions recorded.", "Not current"})
		})
	}
	b := newFailingMemory()
	b.reply["decisions"] = `{"schemaVersion":2,"items":[]}`
	wantPage(t, section(t, page(t, b, "/memory"), "h-decisions"), []string{"No decisions recorded."}, []string{"error-line", tryAgain})
}

func TestMemoryListsThatFailAreNotCalledEmpty(t *testing.T) {
	for _, c := range []struct{ read, path, section, line, none, count string }{
		{"index", "/memory", "h-index", "Can't read the index.", "The index is empty.", " records</p>"},
		{"due", "/memory", "h-due", "Can't read due items.", "Nothing is due.", "count-badge"},
		{"imports", "/memory", "h-imports", "Can't read imports.", "Nothing to review.", "count-badge"},
		{"recall", "/memory?q=zebra", "h-results", "Search failed.", "Nothing found", "0 results"},
		{"shared", "/memory?shared=1", "h-shared", "Can't read the shared rules.", "No numbered rules", "No receipts record"},
	} {
		t.Run(c.read, func(t *testing.T) {
			b := newFailingMemory()
			b.fail[c.read] = true
			wantPage(t, section(t, page(t, b, c.path), c.section), []string{c.line, tryAgain}, []string{c.none, c.count, "Not current"})
		})
	}
}

func TestMemoryRecordThatFailsIsNotCalledMissing(t *testing.T) {
	b := newFailingMemory()
	b.fail["record"] = true
	for _, path := range []string{"/memory?record=route-order-example-batch", "/memory/record?record=route-order-example-batch"} {
		wantPage(t, page(t, b, path), []string{"Can't read route-order-example-batch.", exampleFailure, tryAgain}, []string{"No record "})
	}
}

func TestMemoryKeepsTheLastGoodListsWhenARefreshFails(t *testing.T) {
	for _, c := range []struct{ read, path, section, kept string }{
		{"index", "/memory", "h-index", `class="index-card"`},
		{"due", "/memory", "h-due", `class="due-title"`},
		{"decisions", "/memory", "h-decisions", `class="decision-link"`},
		{"imports", "/memory", "h-imports", `class="import-title"`},
		{"shared", "/memory?shared=1", "h-shared", `class="index-card"`},
	} {
		t.Run(c.read, func(t *testing.T) {
			b := newFailingMemory()
			now := time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
			h := studio.New(b, studio.WithClock(func() time.Time { return now }))
			before := section(t, served(t, h, c.path), c.section)
			rows := strings.Count(before, c.kept)
			if rows == 0 {
				t.Fatalf("the fixture has no %s", c.kept)
			}
			wantPage(t, before, nil, []string{"error-line", "Not current"})

			now = now.Add(5 * time.Minute)
			b.fail[c.read] = true
			after := section(t, served(t, h, c.path), c.section)
			wantPage(t, after, []string{"Not current; last read 5m ago.", tryAgain}, nil)
			wantPage(t, served(t, h, c.path), []string{exampleFailure}, nil)
			if got := strings.Count(after, c.kept); got != rows {
				t.Errorf("%d rows after the failure, want %d", got, rows)
			}

			b.fail[c.read] = false
			wantPage(t, section(t, served(t, h, c.path), c.section), nil, []string{"error-line", "Not current"})
		})
	}
}

func TestMemoryImportsThatAreNotCurrentOfferNoReview(t *testing.T) {
	b := newFailingMemory()
	h := studio.New(b)
	wantPage(t, section(t, served(t, h, "/memory"), "h-imports"), []string{"data-import-item", "data-import-actions", "data-import-loop"}, nil)
	b.fail["imports"] = true
	wantPage(t, section(t, served(t, h, "/memory"), "h-imports"), []string{`class="import-title"`, "Changes need a new read.", tryAgain}, []string{"data-import-item", "data-import-actions", "data-import-loop", "accept and reject ask you to confirm"})
}

func TestMemoryDueItemsThatAreNotCurrentOfferNoActions(t *testing.T) {
	b := newFailingMemory()
	h := studio.New(b)
	actions := []string{"due-actions", "How to resolve", "How to defer", "popovertarget", "Read-only in Studio"}
	due := func() string { return section(t, served(t, h, "/memory"), "h-due") }
	const wait = "Changes need a new read."
	wantPage(t, due(), actions, []string{wait})
	for _, reply := range []string{"", "<html>"} {
		if b.fail["due"] = reply == ""; reply != "" {
			b.reply["due"] = reply
		}
		wantPage(t, due(), []string{`class="due-title"`, "Not current; last read", wait, tryAgain}, actions)
		if n := strings.Count(due(), wait); n != 1 {
			t.Errorf("the reason is given %d times, want once", n)
		}
	}
	b.fail["due"] = false
	delete(b.reply, "due")
	wantPage(t, due(), actions, []string{wait, "Not current"})

	first := newFailingMemory()
	first.fail["due"] = true
	wantPage(t, section(t, page(t, first, "/memory"), "h-due"), []string{"Can't read due items.", tryAgain}, append(actions, wait))

	b.reply["due"] = `{"schemaVersion":2,"items":[{"id":"example-item","title":"Example item","state":"due","label":"Due now","trigger":"now","actions":["example"]}]}`
	wantPage(t, due(), []string{">example</button>", "This item is read-only in Studio."}, []string{"example…"})

	b.reply["due"] = `{"schemaVersion":2,"items":[{"id":"example-item","title":"Example item","state":"due","label":"Due now","trigger":"now","actions":[]}]}`
	due()
	b.fail["due"] = true
	wantPage(t, due(), []string{"Example item", "Not current"}, append(actions, wait))
}

func TestMemoryKeepsNothingAcrossProjectsOrAfterAnEmptyAnswer(t *testing.T) {
	b := newFailingMemory()
	h := studio.New(b)
	b.slug = "example-a"
	served(t, h, "/memory")
	b.slug, b.fail["decisions"] = "example-b", true
	wantPage(t, section(t, served(t, h, "/memory"), "h-decisions"), []string{"Can't read decisions."}, []string{"decision-link", "Not current"})
	b.slug = "example-a"
	wantPage(t, section(t, served(t, h, "/memory"), "h-decisions"), []string{"decision-link", "Not current"}, nil)

	b.fail["decisions"], b.reply["decisions"] = false, `{"schemaVersion":2,"items":[]}`
	served(t, h, "/memory")
	b.fail["decisions"] = true
	wantPage(t, section(t, served(t, h, "/memory"), "h-decisions"), []string{"Can't read decisions."}, []string{"decision-link", "Not current", "No decisions recorded."})
}

func TestMemoryLeftOutRecordsAreNotReplacedByTheLastGoodList(t *testing.T) {
	c := fixturecore.New(nil)
	b := &failingMemory{Core: c, fail: map[string]bool{}, reply: map[string]string{}}
	h := studio.New(b)
	served(t, h, "/memory")
	c.SetMemoryUnread("record")
	b.fail["decisions"] = true
	body := served(t, h, "/memory")
	wantPage(t, body, []string{leftOutLine, `Can't read due items. <a href="#memory-unread">See above.</a>`}, []string{`class="due-title"`, "decision-link", "Not current"})
	wantPage(t, section(t, body, "h-decisions"), []string{"Can't read decisions.", exampleFailure}, []string{"No decisions recorded."})
}

func TestPagesDoNotSayNoneWhenTheirReadFailed(t *testing.T) {
	down := brokenReads{newFailingMemory()}
	for path, none := range map[string][]string{
		"/":          {"No accounts yet", "No loops yet", "No active loops"},
		"/accounts":  {"No accounts yet", "0 accounts"},
		"/work":      {`<p class="calm-line"></p>`},
		"/routes":    {"No standard routes configured", "No routes yet", "No registered loops", "0 standard routes"},
		"/schedules": {"No owned schedules configured"},
	} {
		wantPage(t, page(t, down, path), []string{`class="error-line" role="alert"`}, none)
	}
}

type brokenReads struct{ *failingMemory }

func (brokenReads) Snapshot(context.Context) (json.RawMessage, error) {
	return nil, errors.New(exampleFailure)
}

func (brokenReads) Routes(context.Context, bool) (json.RawMessage, error) {
	return nil, errors.New(exampleFailure)
}

func (brokenReads) Schedules(context.Context, bool) (json.RawMessage, error) {
	return nil, errors.New(exampleFailure)
}

type unreadableStandard struct{ *fixturecore.Core }

func (unreadableStandard) Routes(context.Context, bool) (json.RawMessage, error) {
	return json.Marshal(studio.RoutesDoc{SchemaVersion: 2, Loops: []studio.LoopRoutes{}, Standard: studio.StandardRoutes{State: "unreadable"}})
}

func TestUnreadableStandardRoutesAreNotCalledUnconfigured(t *testing.T) {
	wantPage(t, page(t, unreadableStandard{fixturecore.New(nil)}, "/routes"), []string{"The standard routes could not be read."}, []string{"No standard routes configured", "No routes yet"})
}
