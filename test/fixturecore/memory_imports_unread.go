package fixturecore

import (
	"slices"
	"strings"

	"github.com/looptender/looptender-studio/studio"
)

const importMemoryUnread = "Nothing was changed: some project memory could not be read, so what you accept cannot be checked against it; make every file and folder in project memory readable, then review again."

var importUnread = map[string]studio.MemoryUnread{
	"memory_scan_incomplete": {Code: "memory_scan_incomplete", Project: memoryProject, Files: 1,
		Text: "Comparison incomplete (memory_scan_incomplete): 1 memory file or folder could not be read. Overlaps, duplicates and conflicts there are not found, and a reference to a record there counts as unknown. Nothing can be accepted until all of project memory can be read; rejecting still works."},
	"byte_limit": {Code: "byte_limit", Project: memoryProject, Files: 2,
		Text: "Comparison incomplete (byte_limit): 2 memory files not searched for overlaps, larger than search reads."},
	"file_limit": {Code: "file_limit", Project: memoryProject, Files: 3,
		Text: "Comparison incomplete (file_limit): 3 memory files past the first 512 not searched for overlaps."},
}

func (c *Core) SetMemoryImportsUnread(value string) bool {
	var codes []string
	if value != "" {
		codes = strings.Split(value, ",")
	}
	for _, code := range codes {
		if _, ok := importUnread[code]; !ok {
			return false
		}
	}
	c.mu.Lock()
	c.importsUnread = codes
	c.mu.Unlock()
	return true
}

func (c *Core) importNotices() []studio.MemoryUnread {
	var out []studio.MemoryUnread
	for _, code := range c.importsUnread {
		out = append(out, importUnread[code])
	}
	return out
}

func (c *Core) importUnreadText() string {
	var lines []string
	for _, u := range c.importNotices() {
		lines = append(lines, u.Text)
	}
	return strings.Join(lines, "\n")
}

func (c *Core) importAcceptRefused(action string) bool {
	return (action == "accept" || action == "accept-remaining") && slices.Contains(c.importsUnread, "memory_scan_incomplete")
}
