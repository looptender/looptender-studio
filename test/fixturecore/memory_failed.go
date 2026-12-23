package fixturecore

import (
	"net/http"
	"slices"
)

var memoryReads = []string{"index", "due", "imports", "recall", "decisions", "record", "shared"}

func (c *Core) SetMemoryFailed(value string) bool {
	if value != "" && value != "all" && !slices.Contains(memoryReads, value) {
		return false
	}
	c.mu.Lock()
	c.memoryFailed = value
	c.mu.Unlock()
	return true
}

func (c *Core) memoryFailure(read string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.memoryGone(read); err != nil {
		return err
	}
	if c.memoryFailed == "all" || c.memoryFailed == read {
		return &Refusal{Status: http.StatusInternalServerError, Text: "The memory store cannot be read."}
	}
	return nil
}
