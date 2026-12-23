package fixturecore

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
)

func TestLaneFilesAnswerByOneRule(t *testing.T) {
	const (
		ok     = http.StatusOK
		unread = http.StatusServiceUnavailable
		log    = "This lane's event log could not be read."
	)
	for _, tt := range []struct {
		files, brief, report, transcript              string
		bytes, log                                    bool
		opened, events, stream, reply, deny, boundary int
		text                                          string
	}{
		{files: "", brief: "available", report: "available", transcript: "available", opened: ok, events: ok, stream: ok, reply: ok, deny: http.StatusBadRequest, boundary: ok},
		{files: "brief-unreadable", brief: "unreadable", report: "available", transcript: "available", opened: ok, events: ok, stream: ok, reply: ok, deny: http.StatusBadRequest, boundary: ok},
		{files: "brief-too-large", brief: "unreadable", bytes: true, report: "available", transcript: "available", opened: ok, events: ok, stream: ok, reply: ok, deny: http.StatusBadRequest, boundary: ok},
		{files: "report-unreadable", brief: "available", report: "unreadable", transcript: "available", opened: unread, text: "This lane's report.md cannot be read.", events: ok, stream: ok, reply: ok, deny: http.StatusBadRequest, boundary: ok},
		{files: "report-gone", brief: "available", report: "available", transcript: "available", opened: http.StatusNotFound, text: "This lane has no report.md yet.", events: ok, stream: ok, reply: ok, deny: http.StatusBadRequest, boundary: ok},
		{files: "transcript-unreadable", brief: "available", report: "available", transcript: "unreadable", opened: ok, log: true, events: unread, stream: unread, reply: unread, deny: unread, boundary: unread},
		{files: "transcript-too-large", brief: "available", report: "available", transcript: "unreadable", bytes: true, opened: ok, log: true, events: unread, stream: unread, reply: unread, deny: unread, boundary: unread},
		{files: "transcript-damaged", brief: "available", report: "available", transcript: "available", opened: ok, log: true, events: unread, stream: ok, reply: ok, deny: unread, boundary: unread},
	} {
		t.Run(tt.files, func(t *testing.T) {
			c := New(nil)
			if !c.SetLaneFiles(tt.files) {
				t.Fatal("unknown setting")
			}
			srv := httptest.NewServer(c.API())
			defer srv.Close()
			lane := srv.URL + "/work/k-api/lanes/usage-reading"
			ask := func(name string, want int, text, method, path, body string) {
				t.Helper()
				req, err := http.NewRequestWithContext(t.Context(), method, lane+path, strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Keepgoing-Form", c.form)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != want {
					t.Errorf("%s = %d, want %d", name, resp.StatusCode, want)
				}
				if want != unread && want != http.StatusNotFound {
					return
				}
				if said, _ := io.ReadAll(resp.Body); strings.TrimSpace(string(said)) != text {
					t.Errorf("%s says %q, want %q", name, said, text)
				}
			}
			ask("report", tt.opened, tt.text, http.MethodGet, "/report", "")
			ask("events", tt.events, log, http.MethodGet, "/events", "")
			ask("stream", tt.stream, log, http.MethodGet, "/events/stream", "")
			ask("reply", tt.reply, log, http.MethodPost, "/prepare", `{"action":"reply","text":"Go on."}`)
			ask("deny", tt.deny, log, http.MethodPost, "/prepare", `{"action":"deny","requestId":"none"}`)
			ask("checkpoint", tt.boundary, log, http.MethodPost, "/checkpoint/prepare", `{"route":"claude-opus-a"}`)

			raw, err := c.WorkLane(ctx, "k-api", "usage-reading")
			valid(t, "laneDoc")(raw, err)
			var doc studio.LaneDoc
			if err := json.Unmarshal(raw, &doc); err != nil {
				t.Fatal(err)
			}
			if doc.Brief.State != tt.brief || doc.Report.State != tt.report || doc.Transcript.State != tt.transcript {
				t.Errorf("states = %s, %s, %s", doc.Brief.State, doc.Report.State, doc.Transcript.State)
			}
			for _, f := range []studio.LaneFile{doc.Brief, doc.Report, doc.Transcript} {
				if f.State == "unreadable" && (f.Bytes > 0) != tt.bytes {
					t.Errorf("%s has %d bytes", f.File, f.Bytes)
				}
			}
			if doc.Checkpoint.AtTurnBoundary == tt.log || (doc.Checkpoint.BoundaryReason == "event_log_unreadable") != tt.log {
				t.Errorf("checkpoint = %+v", doc.Checkpoint)
			}
		})
	}
	if New(nil).SetLaneFiles("other") {
		t.Error("an unknown setting was accepted")
	}
}

func TestDiffWithoutAWorktreeSaysNothingAboutChanges(t *testing.T) {
	c := New(nil)
	c.SetLaneFiles("diff-unavailable")
	for _, lane := range []string{"docs-page", "api-review"} {
		raw, err := c.WorkDiff(ctx, "k-api", lane)
		valid(t, "laneDiffDoc")(raw, err)
		var doc studio.LaneDiffDoc
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if doc.DiffError != "worktree unavailable" || doc.Dirty || doc.BaseResolved || doc.Diff != "" || len(doc.Files) != 0 || doc.Branch == "" {
			t.Errorf("%s: %+v", lane, doc)
		}
	}
}
