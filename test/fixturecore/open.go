package fixturecore

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

const (
	openSession    = "00000000-0000-4000-8000-0000000000aa"
	openPersonNote = "A person has this loop's session open; Hand back in Studio or looptender open --hand-back returns it."
	openPersonOnly = "Only a person's local Studio session can open a loop's session, pause a loop for it or hand it back. Nothing was changed."
	openRule       = "Turns you take continue the same saved session, so the loop's next wake resumes it with them. If you start a new session or fork this one, the loop does not follow: it keeps resuming the saved ID."
	openRunning    = "A turn is running now, so this way is withheld: it lets you type into the session. Wait for the turn to end."
	openNotHeld    = "Withheld until the loop is held, so it does not wake this session while you have it open. Pause it first."
	openSetup      = "The first time this config folder is used in a terminal, Claude Code may show its first-run setup (theme and welcome screens) before the session. Finishing it does not change the login."
	openOtherLogin = "Withheld: this session was saved under its own CLAUDE_CONFIG_DIR, and Claude desktop reads one config folder for the whole app. In a person's test on 2026-12-12 it opened a different conversation for such a session; a session in the default folder opened correctly. Use the terminal command."
	openUntried    = "Documented by the provider; whether agy accepts the ACP session ID the loop saves has not been tried."
	openTriedCodex = "A person opened a loop's saved session this way, on the default Codex home, on 2026-12-12. The app shows a message box, so it can continue the session."
)

var openWayIDs = []string{"claude-code-terminal", "claude-desktop", "codex-app", "codex-terminal", "antigravity-terminal", "grok-build-terminal"}

type fixtureOpen struct {
	session  studio.Session
	withheld map[string]string
	awaiting bool
}

func fixtureSession(key, kind, turn, hold string, personOpen bool) *fixtureOpen {
	s := studio.Session{Key: key, ID: openSession, State: "saved", Turn: turn, Held: hold != "" || personOpen, Hold: hold, PersonOpen: personOpen, Rule: openRule}
	if personOpen {
		s.Hold = "paused"
	}
	s.CanPause = !s.Held
	o := &fixtureOpen{withheld: map[string]string{}}
	switch kind {
	case "codex":
		s.Provider = "codex"
		s.Ways = []studio.OpenWay{
			{ID: "codex-app", Label: "Codex app", Kind: "app", Command: "open codex://threads/" + openSession, DefaultLoginOnly: true, Tried: true, Evidence: openTriedCodex, Doc: "https://learn.chatgpt.com/docs/reference/commands"},
			{ID: "codex-terminal", Label: "Codex in a terminal", Kind: "terminal", Command: "cd ~/work/example-batch && env -u CODEX_HOME codex resume " + openSession, Evidence: "Documented by the provider; nobody has yet opened a loop's saved session this way.", Doc: "https://learn.chatgpt.com/docs/developer-commands?surface=cli"},
		}
	case "antigravity":
		s.Provider = "antigravity"
		s.Ways = []studio.OpenWay{
			{ID: "antigravity-terminal", Label: "Antigravity CLI", Kind: "terminal", Command: "cd ~/work/example-paused && agy --conversation " + openSession, Evidence: openUntried, Doc: "https://antigravity.google/docs/cli/reference/"},
		}
	case "claude-own-folder":
		s.Provider = "claude-code"
		s.Ways = []studio.OpenWay{
			{ID: "claude-code-terminal", Label: "Claude Code in a terminal", Kind: "terminal", Command: "cd ~/work/example-held && CLAUDE_CONFIG_DIR=~/accounts/example-b claude --resume " + openSession, Tried: true, Evidence: "A person resumed a loop's saved session this way, under the loop's own config folder, on 2026-12-12.", Setup: openSetup, Doc: "https://code.claude.com/docs/en/sessions"},
			{ID: "claude-desktop", Label: "Claude desktop", Kind: "app", DefaultLoginOnly: true, Tried: true, Evidence: "A person opened a command-line session from the default config folder this way on 2026-12-12.", Doc: "https://code.claude.com/docs/en/desktop#coming-from-the-cli"},
		}
		o.withheld["claude-desktop"] = openOtherLogin
	}
	o.session = s
	o.settle()
	return o
}

func (o *fixtureOpen) settle() {
	s := &o.session
	for i := range s.Ways {
		w := &s.Ways[i]
		w.Allowed, w.Launch, w.Note, w.Withheld = false, false, "", false
		switch {
		case o.withheld[w.ID] != "":
			w.Note, w.Withheld, w.Command = o.withheld[w.ID], true, ""
		case s.Turn == "running":
			w.Note = openRunning
		case !s.Held:
			w.Note = openNotHeld
		default:
			w.Allowed = true
		}
		w.Launch = w.Allowed && w.Kind == "app"
	}
}

func (c *Core) LoopSession(_ context.Context, key string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o := c.sessions[key]
	if o == nil {
		return json.RawMessage("null"), nil
	}
	return json.Marshal(o.session)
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
	o := c.sessions[key]
	if o == nil {
		return refused("refused", "Looptender has no way to open a session of this agent. Nothing was opened.", false)
	}
	s := o.session
	now := c.now().UTC()
	c.nextForm++
	token := "review-" + strconv.Itoa(c.nextForm)
	c.pending[token] = pending{key: key, action: action, route: way, revision: c.revisions[key], expires: now.Add(2 * time.Minute)}
	switch action {
	case "open_pause":
		if s.Held {
			delete(c.pending, token)
			return refused("refused", "This loop is already "+s.Hold+", so nothing was changed. Open its session on that hold; lifting it is up to whoever set it.", false)
		}
		return reply(studio.ChangeReply{Preview: &studio.Preview{
			Action: action, Key: key, Title: "Pause " + loop.InternalName + " to open its session?", Confirm: "Pause", Form: token, ExpiresAt: now.Add(2 * time.Minute),
			Lines: [][]studio.TextPart{
				{{T: "Pauses " + loop.InternalName + " with a note that you have its session open, so it does not wake meanwhile."}},
				{{T: "A running turn is not stopped. Opening is offered once it ends."}},
				{{T: "Hand back lifts only this pause. Any hold set while you have the session stays."}},
			},
		}})
	case "open_hand_back":
		if !s.PersonOpen {
			delete(c.pending, token)
			return refused("refused", "This loop is not paused for a person with its session open, so there is nothing to hand back. Nothing was changed.", false)
		}
		return reply(studio.ChangeReply{Preview: &studio.Preview{
			Action: action, Key: key, Title: "Hand " + loop.InternalName + "'s session back?", Confirm: "Hand back", Form: token, ExpiresAt: now.Add(2 * time.Minute),
			Lines: [][]studio.TextPart{
				{{T: "Lifts the pause you added to open " + loop.InternalName + "'s session, so the loop can wake it again."}},
				{{T: "Nothing else changes: a hold set while you had the session stays."}},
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
	lines := [][]studio.TextPart{{{T: "Opens " + loop.InternalName + "'s session in " + w.Label + " on this computer, where you can type into it."}}}
	if w.DefaultLoginOnly {
		lines = append(lines, []studio.TextPart{{T: "Default login only: the app reads the default config folder, which is where this session was saved."}})
	}
	if s.PersonOpen {
		lines = append(lines, []studio.TextPart{{T: "Hand the session back when you are done."}})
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
	o := c.sessions[key]
	if o == nil {
		return refused("refused", "Looptender has no way to open a session of this agent. Nothing was opened.", false)
	}
	switch action {
	case "open_pause":
		if o.session.Held {
			return refused("refused", "This loop is already "+o.session.Hold+", so nothing was changed.", false)
		}
		o.session.Held, o.session.Hold, o.session.PersonOpen, o.session.CanPause = true, "paused", true, false
		o.settle()
		loop.State, loop.Phrase, loop.Reason, loop.Can = "paused", "Paused", openPersonNote, []string{"resume", "stop"}
		c.revisions[key]++
		return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: loop.InternalName + " is paused for you. Opening is offered once no turn is running."}})
	case "open_hand_back":
		if !o.session.PersonOpen {
			return refused("refused", "This loop is not paused for a person with its session open, so there is nothing to hand back. Nothing was changed.", false)
		}
		text := "Handed " + loop.InternalName + "'s session back; only your pause was lifted."
		if o.awaiting {
			o.session.Held, o.session.Hold, o.session.PersonOpen, o.session.CanPause = true, "awaiting user", false, false
			loop.State, loop.Phrase, loop.Can = "waiting_for_you", "Waiting for you", []string{"resume", "stop"}
			text += " It is still awaiting user: a hold set before or while you had the session stays until whoever set it lifts it."
		} else {
			o.session.Held, o.session.Hold, o.session.PersonOpen, o.session.CanPause = false, "", false, true
			loop.State, loop.Phrase, loop.Reason, loop.NeedsYou, loop.Can = "supervising", "Supervising", "Handed back by a person.", false, []string{"pause", "stop"}
		}
		o.settle()
		c.revisions[key]++
		return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: text}})
	}
	for _, w := range o.session.Ways {
		if w.ID == way && w.Launch {
			c.opened = append(c.opened, key+"/"+way)
			return reply(studio.ChangeReply{Result: &studio.Result{Outcome: "done", Text: "Opened " + loop.InternalName + "'s session in " + w.Label + "."}})
		}
	}
	return refused("refused", "That way is not offered for this loop's session now. Nothing was opened.", false)
}

func (c *Core) EndTurn(key string) error {
	c.mu.Lock()
	o := c.sessions[key]
	if o == nil {
		c.mu.Unlock()
		return errors.New("no session")
	}
	o.session.Turn = "not_running"
	o.settle()
	c.revisions[key]++
	c.mu.Unlock()
	c.broadcast()
	return nil
}

func (c *Core) AwaitUser(key, note string) error {
	c.mu.Lock()
	o := c.sessions[key]
	i := c.loopIndex(key)
	if o == nil || i < 0 {
		c.mu.Unlock()
		return errors.New("no session")
	}
	o.awaiting = true
	o.session.Held, o.session.CanPause = true, false
	if o.session.PersonOpen {
		o.session.Hold = "paused, awaiting user"
	} else {
		o.session.Hold = "awaiting user"
	}
	o.settle()
	l := &c.loops[i]
	l.State, l.Phrase, l.Reason, l.NeedsYou = "waiting_for_you", "Waiting for you", note, true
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
