package fixturecore

import (
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/looptender/looptender-studio/studio"
)

const deviceNameLength = 120

func (c *Core) SetDevice(name string) bool {
	if utf8.RuneCountInString(name) > deviceNameLength {
		return false
	}
	c.mu.Lock()
	c.device = name
	c.mu.Unlock()
	c.broadcast()
	return true
}

func (c *Core) deviceLocked() string {
	if c.changes == "remote" {
		return ""
	}
	return c.device
}

func (c *Core) snapshotRead(r *http.Request) (json.RawMessage, error) {
	raw, err := c.Snapshot(r.Context())
	if err != nil || r.URL.Query().Get("identifiers") == "1" {
		return raw, err
	}
	return withoutDevice(raw)
}

func withoutDevice(raw json.RawMessage) (json.RawMessage, error) {
	var snap studio.Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	snap.Device = ""
	return json.Marshal(snap)
}
