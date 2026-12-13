package studio_test

import (
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestHoldNoteShowsInTheDrawerAndOnTheNeedsList(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	for _, path := range []string{"/?loop=k-site", "/work?loop=k-site"} {
		body := get(t, h, path).Body.String()
		if !strings.Contains(body, `<p class="hold-note-text clamped" dir="auto">Which pricing table should the launch page use: &lt;b&gt;the March draft&lt;/b&gt;`) {
			t.Errorf("%s: drawer lacks the escaped, clamped note", path)
		}
		if strings.Contains(body, "<b>the March draft</b>") {
			t.Errorf("%s: note markup was not escaped", path)
		}
		if !strings.Contains(body, `<details class="hold-note-more" id="hold-note-more-k-site"><summary id="hold-note-more-k-site-toggle"><span class="more-open">Show all</span>`) {
			t.Errorf("%s: a long note has no way to read all of it", path)
		}
		if !strings.Contains(body, `<span class="age">41h ago</span>`) || strings.Contains(body, "note from") {
			t.Errorf("%s: note age is not in the note header", path)
		}
	}
	for _, path := range []string{"/?loop=k-held", "/work?loop=k-held"} {
		body := get(t, h, path).Body.String()
		if !strings.Contains(body, `<p class="hold-note-text" data-hold-note-withheld>Note withheld <span class="hold-note-why">· shown only in Studio on the loop's own device, or with looptender status there</span></p>`) {
			t.Errorf("%s: withheld note is not stated", path)
		}
	}
	work := get(t, h, "/work?filter=needs").Body.String()
	if !strings.Contains(work, `<span class="row-note" data-row-note dir="auto">Which pricing table should the launch page use: &lt;b&gt;`) {
		t.Error("needs list does not show the note as the reason")
	}
	if !strings.Contains(work, `<span class="row-note withheld" data-row-note>Note withheld</span>`) {
		t.Error("needs list does not state a withheld note")
	}
	row := work[strings.Index(work, `data-key="k-site"`):]
	if header := row[:strings.Index(row, "</th>")]; strings.Contains(header, "data-row-note") {
		t.Error("the row note is inside the row header")
	}
	if body := get(t, h, "/?loop=k-api").Body.String(); strings.Contains(body, "data-hold-note") {
		t.Error("a loop without a hold shows a note block")
	}
}

func TestHoldNoteTextIsClippedAndShowsControls(t *testing.T) {
	long := strings.Repeat("word ", 100)
	for _, c := range []struct{ in, want string }{
		{"Safe to resume ‮pots‬ now", "Safe to resume �pots� now"},
		{"bell\x07 esc\x1b[31m c1\u0085 ok", "bell� esc�[31m c1� ok"},
		{"line one\r\nline two\tend", "line one\nline two\tend"},
		{"  ⁦isolate⁩  ", "�isolate�"},
	} {
		if got := studio.HoldNoteTextForTest(c.in); got != c.want {
			t.Errorf("%q: got %q, want %q", c.in, got, c.want)
		}
	}
	got := []rune(studio.HoldNoteTextForTest(long))
	if len(got) != 280 || got[len(got)-1] != '…' {
		t.Errorf("long note: %d runes, ends %q", len(got), string(got[len(got)-1]))
	}
}
