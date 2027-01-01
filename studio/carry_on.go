package studio

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

type CarryOnView struct {
	Key       string
	State     string
	Before    string
	At        string
	AtText    string
	After     string
	ResetRow  bool
	Short     string
	Ready     bool
	HasBrief  bool
	CommandID string
}

var carryOnShort = map[string]string{
	"ready":        "Can carry on in a lane",
	"needs_setup":  "Lanes not set up to carry on",
	"routes_spent": "No lane route free to carry on",
}

func buildCarryOn(l Loop) *CarryOnView {
	c := l.CarryOn
	if c == nil {
		return nil
	}
	v := &CarryOnView{Key: l.Key, State: c.State, Before: c.Text, Short: carryOnShort[c.State], Ready: c.State == "ready", HasBrief: c.HasBrief}
	if c.ResetsAt != nil {
		at := c.ResetsAt.UTC()
		v.At, v.AtText = at.Format(time.RFC3339), at.Format("2 Jan 15:04 UTC")
		before, after, found := strings.Cut(c.Text, v.At)
		v.Before, v.After, v.ResetRow = before, after, !found
	}
	if v.Ready && c.Command != "" {
		sum := sha256.Sum256([]byte(c.Command))
		v.CommandID = hex.EncodeToString(sum[:6])
	}
	return v
}
