package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type HostNoticeView struct {
	Level   string
	Class   string
	Title   string
	Message string
	Notices []string
}

type SettingsView struct {
	Available bool
	Error     string
	Host      *HostNotice
}

func buildHostNoticeView(h *HostNotice) *HostNoticeView {
	if h == nil || (h.Level != "warning" && h.Level != "critical") {
		return nil
	}
	class := "attn"
	title := "Host notice"
	fallback := "Host load or disk space needs attention."
	if h.Level == "critical" {
		class = "warn"
		title = "Host alert"
		fallback = "Host session or disk space is critical."
	}
	msg := strings.TrimSpace(h.Message)
	if msg == "" && len(h.Notices) > 0 {
		msg = strings.Join(h.Notices, " ")
	}
	if msg == "" {
		msg = fallback
	}
	return &HostNoticeView{
		Level:   h.Level,
		Class:   class,
		Title:   title,
		Message: msg,
		Notices: h.Notices,
	}
}

func buildSettings(ctx context.Context, b Backend, snap Snapshot) *SettingsView {
	v := &SettingsView{Available: true, Host: snap.Host}
	if sb, ok := b.(SettingsBackend); ok {
		raw, err := sb.Settings(ctx, false)
		if err == nil {
			var doc SettingsDoc
			if json.Unmarshal(raw, &doc) == nil && doc.SchemaVersion >= OldestSchemaVersion && doc.SchemaVersion <= SchemaVersion {
				h := doc.Host
				v.Host = &h
			}
		}
	}
	return v
}

func formatBytesShort(n uint64) string {
	const (
		kb = 1000
		mb = 1000 * kb
		gb = 1000 * mb
		tb = 1000 * gb
	)
	switch {
	case n >= tb:
		return fmt.Sprintf("%.1f TB", float64(n)/float64(tb))
	case n >= gb:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.0f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
