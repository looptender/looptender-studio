package fixturecore

import "net/http"

var memoryMissing = map[string]string{
	"stores": "No memory store is named.",
	"store":  "No such memory store.",
	"shared": "No shared rules file.",
}

func (c *Core) SetMemoryMissing(value string) bool {
	if _, ok := memoryMissing[value]; value != "" && !ok {
		return false
	}
	c.mu.Lock()
	c.memoryMissing = value
	c.mu.Unlock()
	return true
}

func (c *Core) memoryGone(read string) error {
	if c.memoryMissing == "" || (c.memoryMissing == "shared") != (read == "shared") {
		return nil
	}
	return &Refusal{Status: http.StatusNotFound, Text: memoryMissing[c.memoryMissing]}
}
