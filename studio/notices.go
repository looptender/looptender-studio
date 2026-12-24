package studio

import (
	"encoding/json"
	"time"
)

type Notice struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Severity  string    `json:"severity"`
	Loop      string    `json:"loop,omitempty"`
	Name      string    `json:"name,omitempty"`
	Text      string    `json:"text"`
	Since     time.Time `json:"since"`
	Group     string    `json:"group"`
	GroupText string    `json:"groupText"`
	EndText   string    `json:"endText,omitempty"`
}

type NoticesView struct {
	IDs      string
	Complete bool
}

func buildNotices(snap Snapshot) *NoticesView {
	if snap.Notices == nil {
		return nil
	}
	ids := make([]string, len(snap.Notices))
	for i, n := range snap.Notices {
		ids[i] = n.ID
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil
	}
	return &NoticesView{IDs: string(raw), Complete: snap.Complete}
}
