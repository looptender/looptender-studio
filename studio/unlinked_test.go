package studio_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const (
	noStoreNamed   = "No memory store is named."
	noSuchStore    = "No such memory store."
	storeUnread    = "The memory store cannot be read."
	noSharedFile   = "No shared rules file."
	sharedUnread   = "The shared rules file cannot be read safely."
	noLane         = "No such lane."
	memoryListRows = `class="index-card"`
)

type linkedStores struct {
	*fixturecore.Core
	slugs []string
	say   map[string]string
}

func newLinkedStores(slugs ...string) *linkedStores {
	return &linkedStores{Core: fixturecore.New(nil), slugs: slugs, say: map[string]string{}}
}

func (b *linkedStores) pick(read, project string) (string, error) {
	if text := b.say[read]; text != "" {
		return "", errors.New(text)
	}
	if len(b.slugs) == 0 {
		return "", errors.New(noStoreNamed)
	}
	if project == "" {
		project = b.slugs[0]
	}
	if !slices.Contains(b.slugs, project) {
		return "", errors.New(noSuchStore)
	}
	if text := b.say[project]; text != "" {
		return "", errors.New(text)
	}
	return project, nil
}

func (b *linkedStores) MemoryIndexFor(ctx context.Context, project string) (json.RawMessage, error) {
	slug, err := b.pick("index", project)
	if err != nil {
		return nil, err
	}
	raw, err := b.Core.MemoryIndex(ctx)
	var idx studio.MemoryIndex
	if err != nil || json.Unmarshal(raw, &idx) != nil {
		return nil, err
	}
	idx.Store.Slug, idx.Store.Name = slug, slug
	idx.Entries[0].Title = "Entry of " + slug
	return json.Marshal(idx)
}

func (b *linkedStores) MemoryDueFor(ctx context.Context, project string) (json.RawMessage, error) {
	if _, err := b.pick("due", project); err != nil {
		return nil, err
	}
	return b.Core.MemoryDue(ctx)
}

func (b *linkedStores) MemoryDecisionsFor(ctx context.Context, project string) (json.RawMessage, error) {
	if _, err := b.pick("decisions", project); err != nil {
		return nil, err
	}
	return b.Core.MemoryDecisions(ctx)
}

func (b *linkedStores) MemoryRecallFor(ctx context.Context, project, q string) (json.RawMessage, error) {
	if _, err := b.pick("recall", project); err != nil {
		return nil, err
	}
	return b.Core.MemoryRecall(ctx, q)
}

func (b *linkedStores) MemoryRecordFor(ctx context.Context, project, id string) (json.RawMessage, error) {
	if _, err := b.pick("record", project); err != nil {
		return nil, err
	}
	return b.Core.MemoryRecord(ctx, id)
}

func (b *linkedStores) MemoryImports(ctx context.Context, project string) (json.RawMessage, error) {
	if _, err := b.pick("imports", project); err != nil {
		return nil, err
	}
	return b.Core.MemoryImports(ctx, project)
}

func (b *linkedStores) MemoryDue(ctx context.Context) (json.RawMessage, error) {
	return b.MemoryDueFor(ctx, "")
}

func (b *linkedStores) MemoryShared(ctx context.Context) (json.RawMessage, error) {
	if text := b.say["shared"]; text != "" {
		return nil, errors.New(text)
	}
	return b.Core.MemoryShared(ctx)
}

var keptLists = []string{memoryListRows, "decision-link", `class="due-title"`, `class="import-title"`}
var faults = []string{"Not current", tryAgain, "error-line", `role="alert"`}

func TestUnlinkedStoreShowsNothingKept(t *testing.T) {
	for _, c := range []struct {
		name, path string
		left       []string
		line       string
		link       bool
	}{
		{"the only store", "/memory", nil, "There is no memory store.", false},
		{"the only store, by name", "/memory?project=example-a", nil, "There is no memory store.", false},
		{"one of two stores", "/memory?project=example-a", []string{"example-b"}, "There is no memory store named example-a.", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newLinkedStores("example-a", "example-b")
			h := studio.New(b)
			wantPage(t, served(t, h, c.path), keptLists, faults)
			b.slugs = c.left
			body := served(t, h, c.path)
			wantPage(t, body, []string{c.line}, slices.Concat(keptLists, faults, []string{"Entry of example-a", "No decisions recorded", "Nothing is due", "The index is empty", `id="memory-q"`}))
			if got := strings.Contains(body, `href="memory">Open Memory</a>`); got != c.link {
				t.Errorf("link to the other stores: %t, want %t", got, c.link)
			}
		})
	}
}

func TestUnlinkedStoreIsForgotten(t *testing.T) {
	b := newLinkedStores("example-a", "example-b")
	h := studio.New(b)
	for _, path := range []string{"/memory", "/memory?project=example-a", "/memory?project=example-b"} {
		served(t, h, path)
	}
	b.slugs = []string{"example-b"}
	served(t, h, "/memory?project=example-a")
	b.slugs = []string{"example-a", "example-b"}
	b.say["example-a"], b.say["example-b"] = storeUnread, storeUnread
	for _, path := range []string{"/memory", "/memory?project=example-a"} {
		wantPage(t, served(t, h, path), []string{"Can't read memory.", storeUnread, tryAgain}, slices.Concat(keptLists, []string{"Not current", "Entry of example-a"}))
	}
	wantPage(t, served(t, h, "/memory?project=example-b"), append(slices.Clone(keptLists), "Not current", "Entry of example-b"), nil)

	b.slugs = nil
	served(t, h, "/memory")
	b.slugs = []string{"example-a", "example-b"}
	wantPage(t, served(t, h, "/memory?project=example-b"), []string{"Can't read memory."}, slices.Concat(keptLists, []string{"Not current"}))
}

func TestDefaultStoreThatWasUnlinkedIsNotKeptWhenTheNextOneFails(t *testing.T) {
	b := newLinkedStores("example-a", "example-b")
	h := studio.New(b)
	served(t, h, "/memory")
	b.slugs, b.say["example-b"] = []string{"example-b"}, storeUnread
	wantPage(t, served(t, h, "/memory"), []string{"Can't read memory.", storeUnread, tryAgain}, slices.Concat(keptLists, []string{"Not current", "Entry of example-a"}))
}

func TestStoreThatCannotBeReadKeepsTheLastGoodLists(t *testing.T) {
	b := newLinkedStores("example-a", "example-b")
	h := studio.New(b)
	for _, path := range []string{"/memory", "/memory?project=example-a"} {
		served(t, h, path)
		b.say["example-a"] = storeUnread
		wantPage(t, served(t, h, path), append(slices.Clone(keptLists), "Not current", tryAgain, storeUnread), []string{"There is no memory store"})
		b.say["example-a"] = ""
	}
}

func TestStoreUnlinkedBetweenTwoReads(t *testing.T) {
	for read, path := range map[string]string{
		"imports": "/memory", "decisions": "/memory", "due": "/memory", "recall": "/memory?q=example", "record": "/memory?record=route-order-example-batch",
	} {
		t.Run(read, func(t *testing.T) {
			b := newLinkedStores("example-a", "example-b")
			h := studio.New(b)
			served(t, h, path)
			b.say[read] = noSuchStore
			wantPage(t, served(t, h, path), []string{"There is no memory store named example-a."}, slices.Concat(keptLists, faults))
			b.say = map[string]string{"example-a": storeUnread}
			wantPage(t, served(t, h, path), []string{"Can't read memory."}, append(slices.Clone(keptLists), "Not current"))
		})
	}
}

func TestRecordOfAnUnlinkedStoreIsNotAFailedRead(t *testing.T) {
	b := newLinkedStores("example-b")
	path := "/memory/record?project=example-a&record=route-order-example-batch"
	wantPage(t, page(t, b, path), []string{"There is no memory store named example-a."}, []string{tryAgain, "Can't read", "No record "})
}

func TestDueBadgeStaysHiddenWithoutAStore(t *testing.T) {
	b := newLinkedStores()
	for _, path := range []string{"/", "/memory", "/memory?project=example-a", "/memory?shared=1"} {
		wantPage(t, dueBadge(t, page(t, b, path)), []string{" hidden>"}, []string{"unknown"})
	}
	b.slugs = []string{"example-b"}
	wantPage(t, dueBadge(t, page(t, b, "/memory?project=example-a")), []string{"badge attn"}, []string{"unknown", " hidden>"})
}

func TestSharedRulesFileThatIsGoneShowsNothingKept(t *testing.T) {
	b := newLinkedStores("example-a")
	h := studio.New(b)
	path := "/memory?shared=1"
	wantPage(t, section(t, served(t, h, path), "h-shared"), []string{memoryListRows}, nil)
	b.say["shared"] = sharedUnread
	wantPage(t, section(t, served(t, h, path), "h-shared"), []string{memoryListRows, "Not current", sharedUnread, tryAgain}, nil)
	b.say["shared"] = noSharedFile
	wantPage(t, served(t, h, path), []string{"There is no shared rules file."}, slices.Concat(faults, []string{memoryListRows, "Pick a rule"}))
	wantPage(t, served(t, h, "/memory"), []string{"Entry of example-a"}, append(slices.Clone(faults), "shared=1"))
	b.say["shared"] = sharedUnread
	wantPage(t, section(t, served(t, h, path), "h-shared"), []string{"Can't read the shared rules.", tryAgain}, []string{memoryListRows, "Not current"})
}

func TestSharedRulesStayWithoutAStore(t *testing.T) {
	wantPage(t, page(t, newLinkedStores(), "/memory?shared=1"), []string{"There is no memory store.", memoryListRows}, faults)
}

type leavingLane struct {
	failingReads
	gone map[string]bool
}

func (b leavingLane) Snapshot(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.Snapshot(ctx)
	var snap studio.Snapshot
	if err != nil || !b.gone["snapshot"] || json.Unmarshal(raw, &snap) != nil {
		return raw, err
	}
	snap.Work.Items = nil
	return json.Marshal(snap)
}

func (b leavingLane) WorkLane(ctx context.Context, loop, lane string) (json.RawMessage, error) {
	if b.gone["lane"] {
		return nil, errors.New(noLane)
	}
	return b.failingReads.WorkLane(ctx, loop, lane)
}

func (b leavingLane) WorkReport(ctx context.Context, loop, lane string) (json.RawMessage, error) {
	if b.gone["report"] {
		return nil, errors.New(noLane)
	}
	return b.failingReads.WorkReport(ctx, loop, lane)
}

func TestReportOfALaneThatIsGoneIsForgotten(t *testing.T) {
	const text, notKept = `class="report-text"`, "Not current"
	for name, gone := range map[string][]string{
		"the lane record":            {"lane"},
		"the report read":            {"report"},
		"the list of work":           {"snapshot", "lane"},
		"a report that went missing": nil,
	} {
		t.Run(name, func(t *testing.T) {
			b := leavingLane{newFailingReads(), map[string]bool{}}
			path := reportPath(t, b)
			h := studio.New(b)
			wantPage(t, served(t, h, path), []string{text}, nil)
			for _, g := range gone {
				b.gone[g] = true
			}
			if gone == nil {
				b.reply["report-state"] = "missing"
			}
			body := served(t, h, path)
			wantPage(t, body, nil, []string{text, notKept, "Can't read report.md."})
			if said := strings.Contains(body, "Looptender has no record of this lane now."); said != (gone != nil && !b.gone["snapshot"]) {
				t.Errorf("says the lane is gone: %t", said)
			}
			clear(b.gone)
			delete(b.reply, "report-state")
			b.fail["report"] = true
			wantPage(t, served(t, h, path), []string{"Can't read report.md."}, []string{text, notKept})
		})
	}
}

func TestReportIsKeptWhenTheLaneIsOnlyLeftOutOfTheList(t *testing.T) {
	b := leavingLane{newFailingReads(), map[string]bool{}}
	path := reportPath(t, b)
	h := studio.New(b)
	served(t, h, path)
	b.gone["snapshot"] = true
	served(t, h, path)
	b.gone["snapshot"], b.fail["report"] = false, true
	wantPage(t, served(t, h, path), []string{`class="report-text"`, "Not current"}, nil)
}
