package fixturecore

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const unnamedLoop = "A loop"

type fixtureNotice struct {
	kind, severity, loop, name, text, groupText, endText string
}

var fixtureNotices = map[string]fixtureNotice{
	"asked":      {"needs_you", "urgent", "k-api", "Example API", "%s is asking you a question.", "{n} loops are asking you a question.", ""},
	"asked-docs": {"needs_you", "urgent", "k-docs", "Example Docs", "%s is asking you a question.", "{n} loops are asking you a question.", ""},
	"limit":      {"limit", "high", "k-api", "Example API", "%s stopped: usage limit.", "{n} loops stopped: usage limit.", ""},
	"lane":       {"lane_failed", "normal", "k-api", "Example API", "%s has a failed lane.", "{n} loops have a failed lane.", ""},
	"hold":       {"hold", "info", "k-docs", "Example Docs", "%s was held.", "{n} loops were held.", "%s is no longer held."},
	"host":       {"host", "normal", "", "", "The computer running Looptender is busy.", "The computer running Looptender is busy.", ""},
}

func (n fixtureNotice) at(since time.Time) studio.Notice {
	named := func(text string) string {
		if strings.Contains(text, "%s") {
			return fmt.Sprintf(text, n.name)
		}
		return text
	}
	subject := n.loop
	if subject == "" {
		subject = "computer"
	}
	group := n.kind + "." + strings.ReplaceAll(n.groupText, " ", "_")
	return studio.Notice{
		ID: fmt.Sprintf("%s.%s.%d", n.kind, subject, since.Unix()), Kind: n.kind, Severity: n.severity, Loop: n.loop, Name: n.name,
		Text: named(n.text), Since: since, Group: group, GroupText: n.groupText, EndText: named(n.endText),
	}
}

func (c *Core) SetNotices(value string, complete bool) bool {
	var next []studio.Notice
	c.mu.Lock()
	since := c.now().UTC().Truncate(time.Second)
	if value != "" {
		next = []studio.Notice{}
	}
	for _, name := range strings.Split(value, ",") {
		if name == "" || name == "none" {
			continue
		}
		spec, ok := fixtureNotices[name]
		if !ok {
			c.mu.Unlock()
			return false
		}
		n := spec.at(since)
		if i := slices.IndexFunc(c.notices, func(old studio.Notice) bool { return old.Kind == n.Kind && old.Loop == n.Loop }); i >= 0 {
			n = c.notices[i]
		}
		next = append(next, n)
	}
	c.notices, c.noticesIncomplete = next, !complete
	c.mu.Unlock()
	c.broadcast()
	return true
}

func (c *Core) SetMenuNotifying(on bool) {
	c.mu.Lock()
	c.menuQuiet = !on
	c.mu.Unlock()
}

func (c *Core) noticesLocked() []studio.Notice {
	out := slices.Clone(c.notices)
	if c.changes == "remote" {
		withoutNoticeNames(out)
	}
	return out
}

func withoutNoticeNames(notices []studio.Notice) {
	for i, n := range notices {
		if n.Name == "" {
			continue
		}
		notices[i].Name = ""
		notices[i].Text = strings.ReplaceAll(n.Text, n.Name, unnamedLoop)
		notices[i].EndText = strings.ReplaceAll(n.EndText, n.Name, unnamedLoop)
	}
}
