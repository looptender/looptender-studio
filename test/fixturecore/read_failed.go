package fixturecore

import "net/http"

func (c *Core) SetReadFailed(value string) bool {
	switch value {
	case "", "schedules", "routes", "report":
	default:
		return false
	}
	c.mu.Lock()
	c.readFailed = value
	c.mu.Unlock()
	return true
}

func (c *Core) readFailure(read string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.readFailed == read {
		return &Refusal{Status: http.StatusInternalServerError, Text: "The example read failed."}
	}
	return nil
}
