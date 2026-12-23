package studio_test

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const leftOutLine = "Records in example-project are not shown: they could not all be read."

var emptyClaims = []string{"No decisions recorded.", "Nothing found.", "Nothing is due.", "0 results", "No record ", "The index is empty.", " records</p>"}

func unreadCore(t *testing.T, value string) *fixturecore.Core {
	t.Helper()
	c := fixturecore.New(nil)
	if !c.SetMemoryUnread(value) {
		t.Fatalf("fixture does not know %q", value)
	}
	return c
}

func page(t *testing.T, b studio.Backend, path string) string {
	t.Helper()
	return html.UnescapeString(get(t, studio.New(b), path).Body.String())
}

func wantPage(t *testing.T, body string, wants, forbidden []string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	for _, bad := range forbidden {
		if strings.Contains(body, bad) {
			t.Errorf("page says %q", bad)
		}
	}
}

func TestMemorySaysOnceThatRecordsWereLeftOut(t *testing.T) {
	for value, reason := range map[string]string{"record": `"later.md" (unsupported_schema:`, "file": "(memory_scan_incomplete)"} {
		body := page(t, unreadCore(t, value), "/memory?q=zebra")
		wantPage(t, body, []string{
			leftOutLine,
			"<summary>Details</summary>",
			reason,
			" notes · records not shown",
			"0 notes for “zebra”",
			"Nothing found in notes; records were not searched.",
			`Decisions are not shown; <a href="#memory-unread">see above</a>.`,
			`Can't read due items. <a href="#memory-unread">See above.</a>`,
			`<h2 id="h-due">Due</h2>`,
		}, emptyClaims)
		for _, once := range []string{leftOutLine, reason} {
			if n := strings.Count(body, once); n != 1 {
				t.Errorf("%s: %q appears %d times, want once", value, once, n)
			}
		}
		if strings.Index(body, leftOutLine) > strings.Index(body, `<form class="search"`) {
			t.Error("the notice is below the search box")
		}
	}
}

func TestMemorySearchInNotesSaysRecordsWereNotSearched(t *testing.T) {
	body := page(t, unreadCore(t, "record"), "/memory?q=example.com")
	if !regexp.MustCompile(`[1-9]\d* notes? for “example.com” · records not searched`).MatchString(body) {
		t.Error("results from notes do not say that records were not searched")
	}
}

func TestMemoryRecordThatMayHaveBeenLeftOutIsNotCalledMissing(t *testing.T) {
	c := unreadCore(t, "record")
	for _, path := range []string{"/memory?record=route-order-example-batch", "/memory/record?record=route-order-example-batch"} {
		wantPage(t, page(t, c, path), []string{"Can't look up route-order-example-batch: this project's records are not shown"}, []string{"No record "})
	}
	wantPage(t, page(t, fixturecore.New(nil), "/memory/record?record=missing"), []string{"No record missing."}, nil)
}

func TestMemorySaysWhichFilesSearchAndTheIndexLeaveOut(t *testing.T) {
	large := unreadCore(t, "large")
	index := "2 memory files in example-project are past the search size limit and are not counted or listed."
	search := "3 memory files in example-project are past the search size limit and are not searched."
	body := page(t, large, "/memory?q=zebra")
	wantPage(t, body, []string{index, search, "Nothing found in the files that were searched.", " records</p>", "Re-check codex-a", "Calm by default"},
		[]string{leftOutLine, "Nothing found.", "records not shown", "Decisions are not shown"})
	if strings.Index(body, search) < strings.Index(body, `id="h-results"`) {
		t.Error("the search notice is not with the results")
	}
	wantPage(t, page(t, large, "/memory"), []string{index}, []string{search})
	wantPage(t, page(t, unreadCore(t, "both"), "/memory?q=zebra"), []string{leftOutLine, index, search, "Nothing found in notes; records were not searched."}, emptyClaims)
}

func TestMemoryWithoutUnreadIsAsBefore(t *testing.T) {
	wantPage(t, page(t, fixturecore.New(nil), "/memory?q=zebra"),
		[]string{" records</p>", "Nothing found.", "0 results for “zebra”", `<h2 id="h-due">Due <span class="count-badge attn">3</span></h2>`},
		[]string{"mem-unread", "memory-unread", "not shown"})
}

type unreadOverride struct {
	*fixturecore.Core
	index, decisions []studio.MemoryUnread
	dueError         string
}

func (b unreadOverride) MemoryIndex(ctx context.Context) (json.RawMessage, error) {
	return json.Marshal(studio.MemoryIndex{SchemaVersion: 2, Store: studio.MemoryStore{Name: "example-project", Reach: "loopback"}, File: "MEMORY.md", Entries: []studio.IndexEntry{}, Unread: b.index})
}

func (b unreadOverride) MemoryDecisions(context.Context) (json.RawMessage, error) {
	return json.Marshal(studio.MemoryDecisions{SchemaVersion: 2, Items: []studio.DecisionItem{}, Unread: b.decisions})
}

func (b unreadOverride) MemoryDue(ctx context.Context) (json.RawMessage, error) {
	if b.dueError != "" {
		return nil, errors.New(b.dueError)
	}
	return json.Marshal(studio.MemoryDue{SchemaVersion: 2, Items: []studio.DueItem{}})
}

func TestMemoryNoticeHoldsWhenTheDocumentsDisagree(t *testing.T) {
	out := []studio.MemoryUnread{{Code: "a_newer_code", Project: "example-project", RecordsLeftOut: true, Text: "Example reason."}}
	base := unreadOverride{Core: fixturecore.New(nil)}

	onlyDecisions := base
	onlyDecisions.decisions = out
	wantPage(t, page(t, onlyDecisions, "/memory"), []string{leftOutLine, "Example reason.", "Decisions are not shown", "No index entries to show"}, []string{"No decisions recorded.", "Nothing is due.", "The index is empty."})

	otherDueError := base
	otherDueError.index, otherDueError.dueError = out, "Example due failure."
	wantPage(t, page(t, otherDueError, "/memory"), []string{leftOutLine, "0 notes · records not shown", "Example due failure."}, nil)

	unknown := base
	unknown.index = []studio.MemoryUnread{{Code: "a_newer_code", Project: "example-project", Text: "Example <b>limit</b>."}}
	raw := get(t, studio.New(unknown), "/memory").Body.String()
	wantPage(t, raw, []string{"Some memory in example-project was not read.", "Example &lt;b&gt;limit&lt;/b&gt;.", "No decisions recorded.", "Nothing is due.", "0 records"}, []string{"The index is empty."})
}
