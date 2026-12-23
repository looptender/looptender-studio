package fixturecore

import (
	"net/http"

	"github.com/looptender/looptender-studio/studio"
)

const (
	memoryProject       = "example-project"
	memoryRecordsOut    = "Decisions, due items, search and the record count leave out all of this project's records, because an unread record could replace one of them."
	memoryLargeForIndex = "2 memory files in " + memoryProject + " not counted or listed (byte_limit: larger than search reads)."
	memoryLargeForFind  = "3 memory files in " + memoryProject + " not searched (byte_limit: larger than search reads)."
)

var memoryRefusals = map[string]studio.MemoryUnread{
	"record": {Code: "unsupported_schema", Project: memoryProject, Files: 14, RefusedFiles: 1, File: "later.md", RecordsLeftOut: true,
		Text: "Records in " + memoryProject + " are not shown: 1 of its 14 record files cannot be read, \"later.md\" (unsupported_schema: a record uses a record version this build does not read; a newer Looptender may read it). " + memoryRecordsOut},
	"file": {Code: "memory_scan_incomplete", Project: memoryProject, Files: 1, RecordsLeftOut: true,
		Text: "Records in " + memoryProject + " are not shown: 1 memory file or folder could not be read (memory_scan_incomplete). " + memoryRecordsOut},
}

func (c *Core) SetMemoryUnread(value string) bool {
	switch value {
	case "", "record", "file", "large", "both":
	default:
		return false
	}
	c.mu.Lock()
	c.memoryUnread = value
	c.mu.Unlock()
	return true
}

func (c *Core) memoryUnreadValue() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.memoryUnread
}

func (c *Core) memoryRecordsRefused() (studio.MemoryUnread, bool) {
	value := c.memoryUnreadValue()
	if value == "both" {
		value = "record"
	}
	u, ok := memoryRefusals[value]
	return u, ok
}

func (c *Core) memoryRefusedNotices() []studio.MemoryUnread {
	if u, ok := c.memoryRecordsRefused(); ok {
		return []studio.MemoryUnread{u}
	}
	return nil
}

func (c *Core) memoryNotices(files int, text string) []studio.MemoryUnread {
	out := c.memoryRefusedNotices()
	if value := c.memoryUnreadValue(); value == "large" || value == "both" {
		out = append(out, studio.MemoryUnread{Code: "byte_limit", Project: memoryProject, Files: files, Text: text})
	}
	return out
}

func (c *Core) memoryRefusal(otherwise string) error {
	if u, ok := c.memoryRecordsRefused(); ok {
		return &Refusal{Status: http.StatusNotFound, Text: u.Text}
	}
	return &Refusal{Status: http.StatusNotFound, Text: otherwise}
}

func (c *Core) readableMemory() []memoryRecord {
	if _, refused := c.memoryRecordsRefused(); !refused {
		return memoryRecords
	}
	var notes []memoryRecord
	for _, m := range memoryRecords {
		if m.record.Kind != "decision" {
			notes = append(notes, m)
		}
	}
	return notes
}

func (c *Core) readableRefs(refs []studio.RecordRef) []studio.RecordRef {
	out := []studio.RecordRef{}
	for _, m := range c.readableMemory() {
		for _, r := range refs {
			if r.ID == m.record.ID {
				out = append(out, r)
			}
		}
	}
	return out
}
