package studio_test

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

type failingReads struct {
	*failingMemory
}

func newFailingReads() failingReads { return failingReads{newFailingMemory()} }

func (b failingReads) Schedules(ctx context.Context, identifiers bool) (json.RawMessage, error) {
	raw, err := b.Core.Schedules(ctx, identifiers)
	return b.answer("schedules", raw, err)
}

func (b failingReads) Routes(ctx context.Context, identifiers bool) (json.RawMessage, error) {
	raw, err := b.Core.Routes(ctx, identifiers)
	return b.answer("routes", raw, err)
}

func (b failingReads) WorkReport(ctx context.Context, loop, lane string) (json.RawMessage, error) {
	raw, err := b.Core.WorkReport(ctx, loop, lane)
	return b.answer("report", raw, err)
}

func (b failingReads) WorkLane(ctx context.Context, loop, lane string) (json.RawMessage, error) {
	raw, err := b.Core.WorkLane(ctx, loop, lane)
	state, ok := b.reply["report-state"]
	if !ok || err != nil {
		return raw, err
	}
	var doc studio.LaneDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	doc.Report.State = state
	return json.Marshal(doc)
}

var reportLink = regexp.MustCompile(`href="(work\?[^"]*report=1[^"]*)"`)

func reportPath(t *testing.T, b studio.Backend) string {
	t.Helper()
	for _, lane := range []string{"k-api&lane=docs-page", "k-api&lane=router-timeouts", "k-site&lane=nav-fix"} {
		if m := reportLink.FindStringSubmatch(page(t, b, "/work?loop="+lane)); m != nil {
			return "/" + m[1]
		}
	}
	var snap studio.Snapshot
	raw, err := b.Snapshot(context.Background())
	if err != nil || json.Unmarshal(raw, &snap) != nil {
		t.Fatal("the fixture has no snapshot")
	}
	for _, it := range snap.Work.Items {
		for _, ln := range it.Lanes {
			if m := reportLink.FindStringSubmatch(page(t, b, "/work?loop="+it.Loop+"&lane="+ln.ID)); m != nil {
				return "/" + m[1]
			}
		}
	}
	t.Fatal("the fixture has no lane with a report")
	return ""
}

func TestReportThatFailsIsNotCalledMissing(t *testing.T) {
	b := newFailingReads()
	path := reportPath(t, b)
	b.fail["report"] = true
	none := []string{"No report.md", "Not current", `class="report-text"`}
	wantPage(t, page(t, b, path), []string{"Can't read report.md.", tryAgain}, none)

	b.reply["report-state"] = "unreadable"
	closed := strings.Replace(strings.Replace(path, "&report=1", "", 1), "report=1&", "", 1)
	wantPage(t, page(t, b, closed), []string{"Can't read report.md.", tryAgain}, append(none, "Open report.md"))

	b.reply["report-state"] = "missing"
	for _, p := range []string{path, closed} {
		wantPage(t, page(t, b, p), []string{"No report.md yet."}, []string{"Can't read report.md."})
	}
}

func TestReportThatWasReadStaysWhenARefreshFails(t *testing.T) {
	b, now := newFailingReads(), time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
	path := reportPath(t, b)
	h := studio.New(b, studio.WithClock(func() time.Time { return now }))
	wantPage(t, served(t, h, path), []string{`class="report-text"`}, []string{"Can't read report.md."})
	now, b.fail["report"] = now.Add(5*time.Minute), true
	wantPage(t, served(t, h, path), []string{"Can't read report.md. Not current; last read 5m ago.", tryAgain, `class="report-text"`}, nil)
}

func TestSchedulesAndRoutesKeepTheLastGoodListWhenARefreshFails(t *testing.T) {
	for _, c := range []struct{ read, line, row, hidden string }{
		{"schedules", "Can't read schedules.", `class="schedule-row"`, `data-schedules-root hidden`},
		{"routes", "Can't read routes.", `class="routes-loop-row"`, `data-routes-root hidden`},
	} {
		t.Run(c.read, func(t *testing.T) {
			b, now := newFailingReads(), time.Date(2030, 1, 2, 12, 0, 0, 0, time.UTC)
			b.fail[c.read] = true
			first := page(t, b, "/"+c.read)
			wantPage(t, first, []string{c.line, tryAgain, c.hidden}, []string{"Not current", c.row})

			b.fail[c.read] = false
			h := studio.New(b, studio.WithClock(func() time.Time { return now }))
			rows := strings.Count(served(t, h, "/"+c.read), c.row)
			if rows == 0 {
				t.Fatal("the fixture has no rows")
			}
			now, b.fail[c.read] = now.Add(5*time.Minute), true
			body := served(t, h, "/"+c.read)
			wantPage(t, body, []string{c.line + " Not current; last read 5m ago.", `data-read-age="300"`}, []string{c.hidden})
			if got := strings.Count(body, c.row); got != rows {
				t.Errorf("%d rows, want %d", got, rows)
			}
			b.fail[c.read], b.reply[c.read] = false, `{"schemaVersion":99}`
			wantPage(t, page(t, b, "/"+c.read), []string{c.line, unreadableReply}, []string{exampleFailure})
		})
	}
}

func dueBadge(t *testing.T, body string) string {
	t.Helper()
	at := strings.Index(body, `data-badge="due"`)
	if at < 0 {
		t.Fatal("no due badge")
	}
	start := strings.LastIndex(body[:at], "<span")
	return body[start : at+strings.Index(body[at:], "</a>")]
}

func TestDueBadgeSaysUnknownWhenDueItemsCannotBeRead(t *testing.T) {
	b := newFailingReads()
	b.fail["due"] = true
	for _, path := range []string{"/", "/work", "/memory", "/memory?shared=1"} {
		body := page(t, b, path)
		wantPage(t, dueBadge(t, body), []string{"badge unknown", ">?<", "due items could not be read"}, []string{"attn", "hidden>"})
		wantPage(t, body, []string{`data-due="unknown"`}, nil)
	}
	b.fail["due"], b.reply["due"] = false, `{"schemaVersion":2,"items":[]}`
	wantPage(t, dueBadge(t, page(t, b, "/")), []string{" hidden>"}, []string{"unknown", ">?<"})
	wantPage(t, dueBadge(t, page(t, fixturecore.New(nil), "/")), []string{"badge attn"}, []string{"unknown", " hidden>"})
	wantPage(t, dueBadge(t, page(t, noStore{fixturecore.New(nil)}, "/")), []string{" hidden>"}, []string{"unknown"})
}

type noStore struct{ *fixturecore.Core }

func (noStore) MemoryDue(context.Context) (json.RawMessage, error) {
	return nil, errors.New("No memory store is named.")
}
