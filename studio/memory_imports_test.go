package studio

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type importsMemoryBackend struct {
	multiProjectMemoryBackend
	doc *MemoryImports
	err error
}

func (b importsMemoryBackend) MemoryImports(_ context.Context, project string) (json.RawMessage, error) {
	if b.err != nil {
		return nil, b.err
	}
	d := *b.doc
	d.Project = project
	return json.Marshal(d)
}

func renderMemory(t *testing.T, b Backend) string {
	t.Helper()
	rec := httptest.NewRecorder()
	New(b).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/memory?project=alpha", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	return rec.Body.String()
}

func TestImportedToReviewListsProposalsAndRunStates(t *testing.T) {
	base := multiProjectMemoryBackend{stores: []MemoryStoreOption{{Slug: "alpha", Name: "alpha"}}}
	doc := &MemoryImports{SchemaVersion: 2, ReadAt: time.Date(2030, 1, 4, 9, 0, 0, 0, time.UTC),
		Runs: []MemoryImportRun{
			{RunID: "20300104T090000Z", State: "to_review", Compacted: true, Proposals: 3, OK: 2, Rejected: 1, Remaining: 1},
			{RunID: "20300103T090000Z", State: "not_written"},
		},
		Items: []MemoryImportItem{
			{Run: "20300104T090000Z", Name: "decision-release-window.md", State: "to_review", Kind: "person_decision", Date: "2030-01-04", Claim: "Ship on Thursdays <only>", Words: "thursdays", Supersedes: []string{"release-tuesday"}, Overlaps: []string{"release.md"}},
			{Run: "20300104T090000Z", Name: "rule-changelog.md", State: "accepted", Kind: "fact", Claim: "Changelog voice"},
			{Run: "20300104T090000Z", Name: "fact-sandbox.md", State: "check_rejected", Reasons: []string{"secret_api_key"}},
		},
		Loops: []MemoryImportLoop{{Name: "example-api", CanRequest: false, Refusal: "an import is already pending for this project"}},
	}
	body := renderMemory(t, importsMemoryBackend{multiProjectMemoryBackend: base, doc: doc})
	for _, want := range []string{
		`id="h-imports">Imported, to review <span class="count-badge attn">1</span>`, `data-project="alpha"`, `data-import-reviewed="1"`,
		`data-import-name="decision-release-window.md"`, "Ship on Thursdays &lt;only&gt;", "Your words: “thursdays”",
		"supersedes release-tuesday", "Overlaps memory: release.md", "Decision",
		`data-import-name="fact-sandbox.md" data-import-rejected`, "Rejected by import check: secret_api_key",
		"this conversation was compacted", "not written",
		`data-import-loop="example-api" data-can-request="false"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(body, `data-import-name="rule-changelog.md"`) {
		t.Error("an accepted proposal is still listed")
	}
	if strings.Contains(body, "Ship on Thursdays <only>") {
		t.Error("claim not escaped")
	}
}

func TestImportedToReviewOnlyWithTheBackendAndShowsErrors(t *testing.T) {
	base := multiProjectMemoryBackend{stores: []MemoryStoreOption{{Slug: "alpha", Name: "alpha"}}}
	if body := renderMemory(t, base); strings.Contains(body, "h-imports") {
		t.Error("section shown without an imports backend")
	}
	body := renderMemory(t, importsMemoryBackend{multiProjectMemoryBackend: base, err: errors.New("Import state unreadable.")})
	if !strings.Contains(body, "Can't read imports.") || !strings.Contains(body, "Import state unreadable.") {
		t.Error("error not shown")
	}
	empty := &MemoryImports{SchemaVersion: 2, Runs: []MemoryImportRun{}, Items: []MemoryImportItem{}, Loops: []MemoryImportLoop{{Name: "example-api", CanRequest: true}}}
	body = renderMemory(t, importsMemoryBackend{multiProjectMemoryBackend: base, doc: empty})
	if !strings.Contains(body, "Nothing to review.") || !strings.Contains(body, `data-can-request="true"`) {
		t.Error("empty state")
	}
}

func TestImportedToReviewNamesWritingAndNotSentRuns(t *testing.T) {
	base := multiProjectMemoryBackend{stores: []MemoryStoreOption{{Slug: "alpha", Name: "alpha"}}}
	doc := &MemoryImports{SchemaVersion: 2, ReadAt: time.Date(2030, 1, 4, 9, 0, 0, 0, time.UTC),
		Runs:  []MemoryImportRun{{RunID: "20300104T090000Z", State: "writing"}, {RunID: "20300103T090000Z", State: "not_sent"}},
		Items: []MemoryImportItem{},
	}
	body := renderMemory(t, importsMemoryBackend{multiProjectMemoryBackend: base, doc: doc})
	for _, want := range []string{"Import 20300104T090000Z writing · the conversation has until its next wake to finish.", "Import 20300103T090000Z not sent · the loop moved to another conversation. Ask again from the one you want."} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, "not written") {
		t.Error("a run still being written was shown as not written")
	}
}
