package studio_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const (
	acceptRefusedMark = "data-import-accept-refused"
	partlyCompared    = "These proposals were compared with only part of the memory in example-project."
	nothingAccepted   = "Some memory in example-project could not be read, so nothing can be accepted until it can."
	rejectingWorks    = "rejecting still works."
)

func importsUnreadCore(t *testing.T, value string) *failingMemory {
	t.Helper()
	b := newFailingMemory()
	if !b.SetMemoryImportsUnread(value) {
		t.Fatalf("fixture does not know %q", value)
	}
	return b
}

func TestImportsSayWhenMemoryWasPartlyRead(t *testing.T) {
	for _, c := range []struct {
		code, line, text string
		refused          bool
	}{
		{"memory_scan_incomplete", nothingAccepted, "Comparison incomplete (memory_scan_incomplete): 1 memory file or folder could not be read.", true},
		{"byte_limit", "2 memory files in example-project are past the search size limit and are not searched for overlaps.", "Comparison incomplete (byte_limit): 2 memory files not searched for overlaps, larger than search reads.", false},
		{"file_limit", "3 memory files in example-project are past the search file limit and are not searched for overlaps.", "Comparison incomplete (file_limit): 3 memory files past the first 512 not searched for overlaps.", false},
	} {
		body := section(t, served(t, studio.New(importsUnreadCore(t, c.code)), "/memory"), "h-imports")
		wantPage(t, body, []string{c.line, "<summary>Details</summary>", c.text, "Ship the example release"}, []string{partlyCompared})
		if got := strings.Contains(body, acceptRefusedMark); got != c.refused {
			t.Errorf("%s: accept refused is %v, want %v", c.code, got, c.refused)
		}
		if got := strings.Contains(body, "accept and reject ask you to confirm"); got == c.refused {
			t.Errorf("%s: the heading offers accept: %v", c.code, got)
		}
	}
}

func TestImportsShowEveryUnreadEntry(t *testing.T) {
	body := section(t, served(t, studio.New(importsUnreadCore(t, "memory_scan_incomplete,byte_limit,file_limit")), "/memory"), "h-imports")
	wantPage(t, body, []string{acceptRefusedMark, "(memory_scan_incomplete)", "(byte_limit)", "(file_limit)"}, nil)
	if n := strings.Count(body, "data-memory-unread"); n != 3 {
		t.Errorf("%d notices, want 3", n)
	}
}

func TestImportsWithoutUnreadAreAsBefore(t *testing.T) {
	body := section(t, served(t, studio.New(newFailingMemory()), "/memory"), "h-imports")
	wantPage(t, body, []string{"accept and reject ask you to confirm"}, []string{"mem-unread", acceptRefusedMark})
}

func TestImportsNotCurrentDoNotSayRejectingWorks(t *testing.T) {
	b := importsUnreadCore(t, "memory_scan_incomplete,byte_limit")
	h := studio.New(b)
	wantPage(t, section(t, served(t, h, "/memory"), "h-imports"), []string{nothingAccepted, rejectingWorks}, nil)
	b.fail["imports"] = true
	wantPage(t, section(t, served(t, h, "/memory"), "h-imports"),
		[]string{"Not current; last read", "Changes need a new read.", partlyCompared, "2 memory files in example-project", "Ship the example release"},
		[]string{nothingAccepted, rejectingWorks, "ask you to confirm", "asks you to confirm", "data-import-item"})
}

type importsUnreadOverride struct {
	*fixturecore.Core
	unread []studio.MemoryUnread
}

func (b importsUnreadOverride) MemoryImports(ctx context.Context, project string) (json.RawMessage, error) {
	raw, err := b.Core.MemoryImports(ctx, project)
	if err != nil {
		return nil, err
	}
	var doc studio.MemoryImports
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	doc.Unread = b.unread
	return json.Marshal(doc)
}

func TestImportsUnreadCodeStudioDoesNotKnow(t *testing.T) {
	b := importsUnreadOverride{fixturecore.New(nil), []studio.MemoryUnread{{Code: "a_newer_code", Project: "example-project", Text: "Example <b>reason</b>."}}}
	raw := get(t, studio.New(b), "/memory").Body.String()
	wantPage(t, raw, []string{partlyCompared, "Example &lt;b&gt;reason&lt;/b&gt;."}, []string{acceptRefusedMark})
}
