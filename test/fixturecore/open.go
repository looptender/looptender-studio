package fixturecore

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const (
	openSession    = "00000000-0000-4000-8000-0000000000aa"
	openPersonOnly = "Only a person's local Studio session can open a loop's session or pause a loop for it. Nothing was changed."
	openRule       = "Turns you take continue the same saved session, so the loop's next wake resumes it with them. If you start a new session or fork this one, the loop does not follow: it keeps resuming the saved ID."
	openRunning    = "A turn is running now, so this way is withheld: it lets you type into the session. Wait for the turn to end, or view only."
	openNotPaused  = "Pause the loop first, so it does not wake while you have the session open."
	openViewTurn   = "View only: a turn is running. Do not type in it until the loop is paused and the turn has ended."
	openViewIdle   = "View only until the loop is paused: the loop may wake this session while you look."
	openSetup      = "This Claude config folder has not been through Claude Code's first-run setup, so opening it shows that setup (theme and welcome screens) before the session. Finish it once; the login is not changed."
	openOtherLogin = "Withheld: this route keeps its sessions in its own CLAUDE_CONFIG_DIR, and Claude desktop reads one config folder for the whole app. In a person's test on 2026-12-12 it opened a different conversation for such a session; a session in the default folder opened correctly. Use the terminal command."
)

var openWayIDs = []string{"claude-code-terminal", "claude-desktop", "codex-app", "codex-terminal", "antigravity-terminal", "grok-build-terminal"}

func fixtureSession(kind, turn string, paused, personOpen bool) *studio.Session {
	s := &studio.Session{ID: openSession, State: "saved", Turn: turn, Paused: paused, PersonOpen: personOpen, Rule: openRule}
	switch kind {
	case "codex":
		s.Provider = "codex"
		s.Ways = []studio.OpenWay{
			{ID: "codex-app", Label: "Codex app", Kind: "app", Use: "view", Command: "open codex://threads/" + openSession, DefaultLoginOnly: true, Doc: "https://learn.chatgpt.com/docs/reference/commands"},
			{ID: "codex-terminal", Label: "Codex in a terminal", Kind: "terminal", Use: "continue", Command: "cd ~/work/example-batch && codex resume " + openSession, Doc: "https://learn.chatgpt.com/docs/developer-commands?surface=cli"},
		}
	case "antigravity":
		s.Provider = "antigravity"
		s.Ways = []studio.OpenWay{
			{ID: "antigravity-terminal", Label: "Antigravity CLI", Kind: "terminal", Use: "continue", Command: "cd ~/work/example-paused && agy --conversation " + openSession, Doc: "https://antigravity.google/docs/cli/reference/"},
		}
	case "claude-other-login":
		s.Provider = "claude-code"
		s.Ways = []studio.OpenWay{
			{ID: "claude-code-terminal", Label: "Claude Code in a terminal", Kind: "terminal", Use: "continue", Command: "cd ~/work/example-held && CLAUDE_CONFIG_DIR=~/accounts/example-b claude --resume " + openSession, Setup: openSetup, Doc: "https://code.claude.com/docs/en/sessions"},
			{ID: "claude-desktop", Label: "Claude desktop", Kind: "app", Use: "continue", Command: "cd ~/work/example-held && claude --desktop --resume " + openSession, DefaultLoginOnly: true, Setup: openSetup, Doc: "https://code.claude.com/docs/en/desktop#coming-from-the-cli"},
		}
	}
	settleWays(s)
	return s
}

func settleWays(s *studio.Session) {
	for i := range s.Ways {
		w := &s.Ways[i]
		w.Allowed, w.Launch, w.Note = false, false, ""
		switch {
		case w.ID == "claude-desktop":
			w.Note = openOtherLogin
		case w.Use == "view" && s.Turn == "running":
			w.Allowed, w.Note = true, openViewTurn
		case w.Use == "view" && !s.Paused:
			w.Allowed, w.Note = true, openViewIdle
		case w.Use == "view":
			w.Allowed = true
		case s.Turn == "running":
			w.Note = openRunning
		case !s.Paused:
			w.Note = openNotPaused
		default:
			w.Allowed = true
		}
		w.Launch = w.Allowed && w.Kind == "app"
	}
}

func (c *Core) prepareOpen(key, action, way string) ([]byte, error) {
	i := c.loopIndex(key)
	if i < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	if c.changes != "all" || !c.person {
		return refused("refused", openPersonOnly, false)
	}
	loop := c.loops[i]
	s := loop.Session
	if s == nil {
		return refused("refused", "Looptender has no way to open a session of this agent. Nothing was opened.", false)
	}
	now := c.now().UTC()
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = pending{key: key, action: action, route: way, revision: c.revisions[key], expires: now.Add(2 * time.Minute)}
	if action == "open_pause" {
		if s.PersonOpen {
			delete(c.pending, token)
			return refused("refused", "This loop is already paused for a person. Nothing was changed.", false)
		}
		return reply(studio.ChangeReply{Preview: &studio.Preview{
			Action: action, Key: key, Title: "Pause " + loop.InternalName + " to continue its session?", Confirm: "Pause", Form: token, ExpiresAt: now.Add(2 * time.Minute),
			Lines: [][]studio.TextPart{
				{{T: "Pauses " + loop.InternalName + " so it does not wake while you have its session open."}},
				{{T: "A running turn is not stopped. Continuing is offered once it ends."}},
				{{T: "This is an ordinary pause: resuming hands the session back, and only a person can resume."}},
			},
		}})
	}
	idx := slices.IndexFunc(s.Ways, func(w studio.OpenWay) bool { return w.ID == way })
	if idx < 0 {
		delete(c.pending, token)
		return refused("refused", "That way is not offered for this loop's session now. Nothing was opened.", false)
	}
	w := s.Ways[idx]
	switch {
	case !w.Allowed:
		delete(c.pending, token)
		return refused("refused", w.Note+" Nothing was opened.", false)
	case w.Kind != "app":
		delete(c.pending, token)
		return refused("refused", "Studio does not open a terminal; copy the command into one. Nothing was opened.", false)
	}
	lines := [][]studio.TextPart{{{T: "Opens " + loop.InternalName + "'s session in " + w.Label + " on this computer."}}}
	if w.DefaultLoginOnly {
		lines = append(lines, []studio.TextPart{{T: "Default login only: the app opens sessions of the login it is signed in with."}})
	}
	if w.Note != "" {
		lines = append(lines, []studio.TextPart{{T: w.Note}})
	}
	return reply(studio.ChangeReply{Preview: &studio.Preview{Action: action, Key: key, Title: "Open " + loop.InternalName + " in " + w.Label + "?", Lines: lines, Confirm: "Open", Form: token, ExpiresAt: now.Add(2 * time.Minute)}})
}

func (c *Core) confirmOpen(key, way, action string, p pending) ([]byte, error) {
	if p.key != key || p.action != action || p.route != way || c.now().After(p.expires) {
		return refused("review_again", "This review expired, was already used, or belongs to another page. Review again; nothing was changed.", true)
	}
	if !c.person {
		return refused("refused", openPersonOnly, false)
	}
	i := c.loopIndex(key)
	if i < 0 {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "No such loop."}
	}
	loop := &c.loops[i]
	if loop.Session == nil {
		return refused("refused", "Looptender has no way to open a session of this agent. Nothing was opened.", false)
	}
	if action == "open_pause" {
		s := *loop.Session
		s.Ways = slices.Clone(s.Ways)
		s.Paused, s.PersonOpen = true, true
		settleWays(&s)
		loop.Session = &s
		loop.State, loop.Phrase, loop.Reason, loop.Can = "paused", "Paused", "A person has this loop's session open; resume hands it back.", []string{"resume", "stop"}
		c.revisions[key]++
		return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: loop.InternalName + " is paused for you. Continuing is offered once no turn is running."}})
	}
	for _, w := range loop.Session.Ways {
		if w.ID == way && w.Launch {
			c.opened = append(c.opened, key+"/"+way)
			return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: "Opened " + loop.InternalName + "'s session in " + w.Label + "."}})
		}
	}
	return refused("refused", "That way is not offered for this loop's session now. Nothing was opened.", false)
}

func (c *Core) EndTurn(key string) error {
	c.mu.Lock()
	i := c.loopIndex(key)
	if i < 0 || c.loops[i].Session == nil {
		c.mu.Unlock()
		return errors.New("no session")
	}
	s := *c.loops[i].Session
	s.Ways = slices.Clone(s.Ways)
	s.Turn = "not_running"
	settleWays(&s)
	c.loops[i].Session = &s
	c.revisions[key]++
	c.mu.Unlock()
	c.broadcast()
	return nil
}

func (c *Core) Opened() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.opened)
}
