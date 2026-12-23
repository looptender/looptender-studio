package fixturecore

import (
	"net/http"

	"github.com/looptender/looptender-studio/studio"
)

const (
	laneBriefLimit = 256 << 10
	laneLogLimit   = 8 << 20
)

var (
	errNoReport     = &Refusal{Status: http.StatusNotFound, Text: "This lane has no report.md yet."}
	errReportUnread = &Refusal{Status: http.StatusServiceUnavailable, Text: "This lane's report.md cannot be read."}
	errEventsUnread = &Refusal{Status: http.StatusServiceUnavailable, Text: "This lane's event log could not be read."}
)

func (c *Core) SetLaneFiles(value string) bool {
	switch value {
	case "", "brief-unreadable", "brief-too-large", "report-unreadable", "report-gone",
		"transcript-unreadable", "transcript-too-large", "transcript-damaged", "diff-unavailable":
	default:
		return false
	}
	c.mu.Lock()
	c.laneFiles = value
	c.mu.Unlock()
	return true
}

func (c *Core) setLaneFileStatesLocked(doc *studio.LaneDoc) {
	unread := func(f *studio.LaneFile, bytes int64) {
		*f = studio.LaneFile{State: "unreadable", File: f.File, Bytes: bytes}
	}
	switch c.laneFiles {
	case "brief-unreadable":
		unread(&doc.Brief, 0)
	case "brief-too-large":
		unread(&doc.Brief, laneBriefLimit+1)
	case "report-unreadable":
		unread(&doc.Report, 0)
	case "transcript-unreadable":
		unread(&doc.Transcript, 0)
	case "transcript-too-large":
		unread(&doc.Transcript, laneLogLimit+1)
	}
}

func (c *Core) reportFailureLocked() error {
	switch c.laneFiles {
	case "report-unreadable":
		return errReportUnread
	case "report-gone":
		return errNoReport
	}
	return nil
}

func (c *Core) transcriptUnreadableLocked() bool {
	return c.laneFiles == "transcript-unreadable" || c.laneFiles == "transcript-too-large"
}

func (c *Core) eventsUnreadLocked() bool {
	return c.transcriptUnreadableLocked() || c.laneFiles == "transcript-damaged"
}

func (c *Core) prepareActionFailureLocked(action string) error {
	if c.transcriptUnreadableLocked() || (c.eventsUnreadLocked() && (action == "approve" || action == "deny")) {
		return errEventsUnread
	}
	return nil
}

func (c *Core) confirmActionFailureLocked() error {
	if c.eventsUnreadLocked() {
		return &Refusal{Status: http.StatusInternalServerError, Text: errEventsUnread.Text}
	}
	return nil
}

func (c *Core) withoutWorktreeLocked(doc studio.LaneDiffDoc) studio.LaneDiffDoc {
	if c.laneFiles != "diff-unavailable" {
		return doc
	}
	return studio.LaneDiffDoc{
		SchemaVersion: doc.SchemaVersion,
		ReadAt:        doc.ReadAt,
		Loop:          doc.Loop,
		Lane:          doc.Lane,
		Header:        doc.Header,
		Branch:        doc.Branch,
		Base:          doc.Base,
		Files:         []studio.LaneDiffFile{},
		PR:            doc.PR,
		DiffError:     "worktree unavailable",
	}
}
