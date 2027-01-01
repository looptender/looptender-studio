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
	return withoutIdentifiers(raw)
}

func withoutIdentifiers(raw json.RawMessage) (json.RawMessage, error) {
	var snap studio.Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	snap.Device = ""
	withoutNoticeNames(snap.Notices)
	for i := range snap.Loops {
		withoutRouteIDs(&snap.Loops[i])
		if snap.Loops[i].CarryOn != nil {
			snap.Loops[i].CarryOn.Command = ""
		}
	}
	return json.Marshal(snap)
}
