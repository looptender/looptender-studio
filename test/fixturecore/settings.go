package fixturecore

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type pendingSettings struct {
	action   string
	kind     string
	enabled  bool
	revision int
	expires  time.Time
}

type fixtureNotifyKindSpec struct {
	kind      string
	label     string
	defaultOn bool
}

var fixtureNoticeKinds = []fixtureNotifyKindSpec{
	{kind: "needs_you", label: "Needs you", defaultOn: true},
	{kind: "limit", label: "Usage limits", defaultOn: true},
	{kind: "supervisor_gone", label: "Supervisor stopped", defaultOn: true},
	{kind: "lane_failed", label: "Failed lanes", defaultOn: false},
	{kind: "hold", label: "Holds", defaultOn: false},
	{kind: "install", label: "Build updates", defaultOn: false},
	{kind: "disk", label: "Low disk space", defaultOn: false},
	{kind: "bound", label: "Loop bounds", defaultOn: false},
	{kind: "host", label: "Host load and session", defaultOn: true},
	{kind: "model_step", label: "Model step-down", defaultOn: false},
}

const fixtureMenuLoginQuestion = "Start the Looptender menu when you log in to this Mac?"

func (c *Core) SetMenuLogin(value string) bool {
	var next *studio.MenuLoginSettings
	switch value {
	case "":
	case "unasked":
		next = &studio.MenuLoginSettings{Offered: true}
	case "off":
		next = &studio.MenuLoginSettings{Offered: true, Asked: true}
	case "on":
		next = &studio.MenuLoginSettings{Offered: true, Asked: true, StartAtLogin: true}
	case "unreadable":
		next = &studio.MenuLoginSettings{Offered: true, Problem: "The Start at login setting cannot be read."}
	default:
		return false
	}
	c.mu.Lock()
	c.menuLogin = next
	c.settingsRevision++
	c.mu.Unlock()
	return true
}

func fixtureNoticeKindSpec(kind string) (fixtureNotifyKindSpec, bool) {
	for _, spec := range fixtureNoticeKinds {
		if spec.kind == kind {
			return spec, true
		}
	}
	return fixtureNotifyKindSpec{}, false
}

func initialNotifyKinds() map[string]bool {
	out := make(map[string]bool, len(fixtureNoticeKinds))
	for _, spec := range fixtureNoticeKinds {
		out[spec.kind] = spec.defaultOn
	}
	return out
}

func fixtureHostForLevel(level string) studio.HostNotice {
	load1 := 1.4
	perCore := 0.18
	memFree := 46
	switch level {
	case "warning":
		load1 = 7.2
		perCore = 0.90
		memFree = 18
		return studio.HostNotice{
			Level:   "warning",
			Message: "The computer running Looptender is busy: load 7.2 on 8 cores (0.9 per core), memory 18% free. Disk space is low (8.4 GB free of 500 GB).",
			Session: "available",
			Load: studio.HostLoad{
				Level:             "high",
				Load1:             &load1,
				Cores:             8,
				PerCore:           &perCore,
				MemoryFreePercent: &memFree,
				DeferAt:           "high",
				Deferred:          true,
				Message:           "load 7.2 on 8 cores (0.9 per core), memory 18% free",
			},
			Disk: studio.HostDisk{
				Level:          "low",
				AvailableBytes: 8_400_000_000,
				TotalBytes:     500_000_000_000,
				LowVolumes:     1,
				Message:        "8.4 GB free of 500 GB.",
			},
			Notices: []string{
				"The computer running Looptender is busy: load 7.2 on 8 cores (0.9 per core), memory 18% free.",
				"8.4 GB free of 500 GB.",
			},
		}
	case "critical":
		load1 = 11.4
		perCore = 1.43
		memFree = 7
		return studio.HostNotice{
			Level:   "critical",
			Message: "The volume holding loop state is nearly full (1.2 GB free of 500 GB).",
			Session: "available",
			Load: studio.HostLoad{
				Level:             "overloaded",
				Load1:             &load1,
				Cores:             8,
				PerCore:           &perCore,
				MemoryFreePercent: &memFree,
				DeferAt:           "high",
				Deferred:          true,
				Message:           "load 11.4 on 8 cores (1.4 per core), memory 7% free",
			},
			Disk: studio.HostDisk{
				Level:           "critical",
				AvailableBytes:  1_200_000_000,
				TotalBytes:      500_000_000_000,
				CriticalVolumes: 1,
				Message:         "1.2 GB free of 500 GB.",
			},
			Notices: []string{
				"The volume holding loop state is nearly full (1.2 GB free of 500 GB).",
			},
		}
	case "unknown":
		return studio.HostNotice{
			Level:   "unknown",
			Session: "unknown",
			Load:    studio.HostLoad{Level: "unknown"},
			Disk:    studio.HostDisk{Level: "unknown"},
			Notices: []string{},
		}
	default:
		return studio.HostNotice{
			Level:   "ok",
			Session: "available",
			Load: studio.HostLoad{
				Level:             "ok",
				Load1:             &load1,
				Cores:             8,
				PerCore:           &perCore,
				MemoryFreePercent: &memFree,
				DeferAt:           "high",
				Deferred:          false,
				Message:           "load 1.4 on 8 cores (0.2 per core), memory 46% free",
			},
			Disk: studio.HostDisk{
				Level:          "ok",
				AvailableBytes: 184_000_000_000,
				TotalBytes:     500_000_000_000,
				Message:        "184 GB free of 500 GB.",
			},
			Notices: []string{},
		}
	}
}

const fixtureTelegramUnreachable = "Telegram could not be reached or gave no usable answer since 2026-12-08 08:12 (last at 2026-12-08 08:58). The pairing and token were not refused; a notice from that time may not have arrived. Check the network connection of the computer running Looptender. The pairing needs no change."

func (c *Core) SetTelegramUnreachable(unreachable bool) {
	c.mu.Lock()
	c.telegramProblem = ""
	if unreachable {
		c.telegramProblem = fixtureTelegramUnreachable
	}
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) snapshotHostLocked() studio.HostNotice {
	host := c.host
	host.Notices = slices.Clone(c.host.Notices)
	if c.telegramProblem == "" {
		return host
	}
	host.Notices = append(host.Notices, c.telegramProblem)
	host.Message = strings.Join(host.Notices, " ")
	if host.Level != "critical" {
		host.Level = "warning"
	}
	return host
}

func (c *Core) SetHostLevel(level string) {
	c.mu.Lock()
	c.host = fixtureHostForLevel(level)
	c.mu.Unlock()
	c.broadcast()
}

func (c *Core) isNotifyQuietLocked() bool {
	for _, spec := range fixtureNoticeKinds {
		if spec.kind == "needs_you" {
			continue
		}
		if c.notifyKinds[spec.kind] {
			return false
		}
	}
	return true
}

func (c *Core) Settings(_ context.Context, identifiers bool) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now().UTC().Truncate(time.Second)
	remote := c.changes == "remote"
	canEdit := !remote && c.person && c.changes == "all"
	kinds := make([]studio.NotificationKind, 0, len(fixtureNoticeKinds))
	for _, spec := range fixtureNoticeKinds {
		kinds = append(kinds, studio.NotificationKind{
			Kind:      spec.kind,
			Label:     spec.label,
			Enabled:   c.notifyKinds[spec.kind],
			DefaultOn: spec.defaultOn,
		})
	}
	channels := []studio.NotificationChannel{
		{
			Name:    "Telegram",
			Preset:  "telegram",
			Scheme:  "telegram-bot",
			Scope:   "device",
			Mode:    "alerts",
			Enabled: true,
			Events:  []string{"alerts"},
		},
		{
			Name:    "Webhook",
			Preset:  "standard",
			Scheme:  "https",
			Scope:   "loop",
			Loop:    "example-api",
			Enabled: true,
			Events:  []string{"await_user", "limit"},
		},
	}
	disclosure := "Opening a Looptender lane can load its recorded transcript even with identifiers hidden. BB transcripts stay in BB."
	if remote || (c.person && c.changes != "off") {
		disclosure += " Studio can also load file paths, code changes, route and account details and quota readings before you select Diff & PR."
	}
	ident := studio.IdentifiersSettings{
		Shown:        identifiers,
		DefaultShown: false,
		CanRequest:   true,
		QueryParam:   "identifiers=1",
		AppliesTo:    []string{"api/v2/snapshot", "api/v2/events", "api/v2/skills", "api/v2/schedules", "api/v2/routes", "api/v2/routes/preview", "api/v2/approvals", "api/v2/away"},
		WithheldSummary: "Showing identifiers in this tab can reveal the device's name, schedule paths, route IDs, limit labels, handoff details and Away file names. Away question text requires a person’s session with identifiers enabled.\n\n" +
			"If you can edit routes, Studio requests route and account IDs even with identifiers hidden. " + disclosure,
	}
	if remote {
		ident = studio.IdentifiersSettings{
			Shown:           false,
			DefaultShown:    false,
			CanRequest:      false,
			AppliesTo:       []string{},
			WithheldSummary: "The option to show identifiers is unavailable in remote Studio sessions.\n\n" + disclosure,
		}
	}
	host := c.host
	host.Notices = slices.Clone(c.host.Notices)
	doc := studio.SettingsDoc{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        now,
		Remote:        remote,
		CanEdit:       canEdit,
		Host:          host,
		Notifications: studio.NotificationSummary{
			Browser:  c.notifyBrowser,
			Quiet:    c.isNotifyQuietLocked(),
			Menu:     studio.NotificationMenuState{Notifying: !c.menuQuiet, LastRunningAt: at(now.Add(-30 * time.Second))},
			Kinds:    kinds,
			Channels: channels,
			Problem:  c.telegramProblem,
		},
		Identifiers: ident,
	}
	if c.menuLogin != nil {
		login := *c.menuLogin
		login.CanTurnOff = login.Problem == "" && c.menuLoginOffAllowed()
		doc.MenuLogin = &login
	}
	return json.Marshal(doc)
}

func decodeSettingsActionRequest(body json.RawMessage, prepare bool) (studio.SettingsActionRequest, error) {
	var req studio.SettingsActionRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(new(any)) != io.EOF {
		return studio.SettingsActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
	switch req.Action {
	case "set_notification_kind":
		if prepare {
			if _, ok := fixtureNoticeKindSpec(req.Kind); !ok || req.Enabled == nil {
				return studio.SettingsActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
			}
		} else if req.Kind != "" || req.Enabled != nil {
			return studio.SettingsActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
		return req, nil
	case "set_browser_notifications", "set_quiet_notifications", "set_menu_start_at_login":
		if prepare {
			if req.Kind != "" || req.Enabled == nil {
				return studio.SettingsActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
			}
		} else if req.Kind != "" || req.Enabled != nil {
			return studio.SettingsActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
		return req, nil
	case "answer_menu_start_at_login_not_now":
		if req.Kind != "" || req.Enabled != nil {
			return studio.SettingsActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
		}
		return req, nil
	default:
		return studio.SettingsActionRequest{}, &Refusal{Status: http.StatusBadRequest, Text: "refused"}
	}
}

func (c *Core) checkSettingsEditGuard() error {
	if c.changes == "remote" || !c.person {
		return &Refusal{Status: http.StatusForbidden, Text: "Settings changes require a person's own local Studio session."}
	}
	if c.changes != "all" {
		return &Refusal{Status: http.StatusForbidden, Text: "refused: this Studio session only allows loop controls (pause, stop, resume); restart with looptender panel --allow-changes --studio for settings changes"}
	}
	return nil
}

func menuLoginOffRequest(body json.RawMessage) bool {
	req, err := decodeSettingsActionRequest(body, true)
	return err == nil && req.Action == "set_menu_start_at_login" && !*req.Enabled
}

func (c *Core) menuLoginOffAllowed() bool {
	return c.changes == "all" || c.changes == "controls"
}

func (c *Core) checkSettingsGuard(menuLoginOff bool) error {
	if !menuLoginOff {
		return c.checkSettingsEditGuard()
	}
	if !c.menuLoginOffAllowed() {
		return &Refusal{Status: http.StatusForbidden, Text: "Turning Start at login off needs a local Studio session that allows loop controls."}
	}
	return nil
}

func (c *Core) PrepareSettings(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.checkSettingsGuard(menuLoginOffRequest(body)); err != nil {
		return nil, err
	}
	if form != c.form {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "refused"}
	}
	req, err := decodeSettingsActionRequest(body, true)
	if err != nil {
		return nil, err
	}
	menuLogin := req.Action == "set_menu_start_at_login" || req.Action == "answer_menu_start_at_login_not_now"
	if menuLogin && c.menuLogin == nil {
		return refused("refused", "Start at login is offered on macOS, where the menu app is. Nothing was changed.", false)
	}
	if menuLogin && c.menuLogin.Problem != "" {
		return refused("refused", "The Start at login setting cannot be read. Nothing was changed.", false)
	}
	enabled := req.Enabled != nil && *req.Enabled
	var title, confirm string
	var lines [][]studio.TextPart
	switch req.Action {
	case "answer_menu_start_at_login_not_now":
		title = "Do not start the menu at login"
		confirm = "Not now"
		lines = [][]studio.TextPart{
			{{T: "The Looptender menu will not start when you log in, and you are not asked again."}},
			{{T: "You can turn it on later here or in the menu."}},
		}
	case "set_menu_start_at_login":
		if enabled {
			title = "Start the menu at login"
			confirm = "Turn on"
			lines = [][]studio.TextPart{
				{{T: fixtureMenuLoginQuestion}},
				{{T: "The menu adds itself to Login Items in System Settings the next time it runs."}},
			}
		} else {
			title = "Stop starting the menu at login"
			confirm = "Turn off"
			lines = [][]studio.TextPart{{{T: "The menu removes itself from Login Items in System Settings the next time it runs. Your loops keep running either way."}}}
		}
	case "set_notification_kind":
		spec, _ := fixtureNoticeKindSpec(req.Kind)
		if enabled {
			title = "Enable " + spec.label + " notices"
			confirm = "Enable"
			lines = [][]studio.TextPart{{{T: "Turn on " + spec.label + " notices in local Studio settings."}}}
		} else {
			title = "Mute " + spec.label + " notices"
			confirm = "Mute"
			lines = [][]studio.TextPart{{{T: "Turn off " + spec.label + " notices in local Studio settings."}}}
		}
	case "set_browser_notifications":
		if enabled {
			title = "Enable browser notifications"
			confirm = "Enable"
			lines = [][]studio.TextPart{{{T: "Allow browser notifications for enabled notice kinds in local Studio settings."}}}
		} else {
			title = "Disable browser notifications"
			confirm = "Disable"
			lines = [][]studio.TextPart{{{T: "Turn off browser notifications in local Studio settings."}}}
		}
	case "set_quiet_notifications":
		if enabled {
			title = "Enable quiet notifications"
			confirm = "Enable quiet mode"
			lines = [][]studio.TextPart{{{T: "Mute non-urgent notice kinds and keep only Needs you notices enabled."}}}
		} else {
			title = "Restore default notifications"
			confirm = "Restore defaults"
			lines = [][]studio.TextPart{{{T: "Restore the default notice kinds (Needs you, Usage limits, Supervisor stopped, Host load and session)."}}}
		}
	}
	c.nextForm++
	token := fmt.Sprintf("settings-form-%d", c.nextForm)
	expires := c.now().UTC().Truncate(time.Second).Add(2 * time.Minute)
	c.settingsForms[token] = pendingSettings{
		action:   req.Action,
		kind:     req.Kind,
		enabled:  enabled,
		revision: c.settingsRevision,
		expires:  expires,
	}
	return reply(studio.ChangeReply{
		Preview: &studio.Preview{
			Action:    req.Action,
			Key:       "settings",
			Title:     title,
			Lines:     lines,
			Confirm:   confirm,
			Form:      token,
			ExpiresAt: expires,
		},
	})
}

func (c *Core) ConfirmSettings(_ context.Context, _ string, body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	pending, found := c.settingsForms[form]
	if err := c.checkSettingsGuard(found && pending.action == "set_menu_start_at_login" && !pending.enabled); err != nil {
		return nil, err
	}
	req, err := decodeSettingsActionRequest(body, false)
	if err != nil {
		return nil, err
	}
	p, ok := c.settingsForms[form]
	delete(c.settingsForms, form)
	now := c.now().UTC().Truncate(time.Second)
	if !ok || now.After(p.expires) || p.action != req.Action {
		return refused("review_again", "This review has expired or was already used. Review again.", true)
	}
	if p.revision != c.settingsRevision {
		return refused("review_again", "Notification settings changed since this review was prepared. Review again.", true)
	}
	menuLogin := p.action == "set_menu_start_at_login" || p.action == "answer_menu_start_at_login_not_now"
	if menuLogin && (c.menuLogin == nil || c.menuLogin.Problem != "") {
		return refused("review_again", "The Start at login setting changed since this review was prepared. Review again.", true)
	}
	var text string
	switch p.action {
	case "answer_menu_start_at_login_not_now":
		c.menuLogin.Asked = true
		text = "Start at login is off."
	case "set_menu_start_at_login":
		c.menuLogin.Asked = true
		c.menuLogin.StartAtLogin = p.enabled
		if p.enabled {
			text = "Start at login is on. The menu adds itself to Login Items the next time it runs."
		} else {
			text = "Start at login is off."
		}
	case "set_notification_kind":
		spec, _ := fixtureNoticeKindSpec(p.kind)
		c.notifyKinds[p.kind] = p.enabled
		if p.enabled {
			text = spec.label + " notices are now enabled."
		} else {
			text = spec.label + " notices are now muted."
		}
	case "set_browser_notifications":
		c.notifyBrowser = p.enabled
		if p.enabled {
			text = "Browser notifications are now enabled."
		} else {
			text = "Browser notifications are now disabled."
		}
	case "set_quiet_notifications":
		for _, spec := range fixtureNoticeKinds {
			if p.enabled {
				c.notifyKinds[spec.kind] = spec.kind == "needs_you"
			} else {
				c.notifyKinds[spec.kind] = spec.defaultOn
			}
		}
		if p.enabled {
			text = "Quiet notifications are now enabled (only Needs you notices stay on)."
		} else {
			text = "Default notification kinds have been restored."
		}
	default:
		return refused("refused", "Unknown settings action. Nothing was changed.", false)
	}
	c.settingsRevision++
	return reply(studio.ChangeReply{
		Result: &studio.Result{Outcome: "done", Text: text},
	})
}
