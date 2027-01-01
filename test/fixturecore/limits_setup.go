package fixturecore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

type limitsStep struct {
	Account    string       `json:"account,omitempty"`
	Provider   string       `json:"provider"`
	Model      string       `json:"model"`
	Effort     string       `json:"effort,omitempty"`
	Kind       string       `json:"kind,omitempty"`
	Permission string       `json:"permission,omitempty"`
	SwitchAt   *float64     `json:"switchAt,omitempty"`
	Off        bool         `json:"off,omitempty"`
	Lanes      *limitsLanes `json:"lanes,omitempty"`
}

type limitsLanes struct {
	Keep   bool   `json:"keep,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
}

type limitsPending struct {
	back    map[string]string
	loops   []string
	changes map[string]string
	titles  map[string]string
	steps   []limitsStep
	checks  map[string]int
	expires time.Time
	check   bool
	usesAll bool
	follow  bool
	lists   map[string][]limitsStep
}

type limitsSavedList struct {
	steps   []limitsStep
	checked bool
	list    string
}

type limitsSeen struct {
	Key, Title, State, StateText, List string
	Now                                limitsStep
	Steps                              []limitsSeenStep
}

type limitsSeenStep struct {
	Provider, Model, Effort, AccountLabel string
}

type limitsAccount struct {
	id, label, provider, providerName string
	models                            []string
}

var limitsAccounts = []limitsAccount{
	{"acct-claude-a", "claude-a", "claude-code", "Claude Code", []string{"claude-fable-5-2", "claude-opus-5-6", "claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}},
	{"acct-claude-b", "claude-b", "claude-code", "Claude Code", []string{"claude-opus-5-6", "claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"}},
	{"acct-codex-a", "codex-a", "codex", "Codex", []string{"gpt-6.3-astra", "gpt-5.3-codex"}},
}

func (l limitsSeen) list() []limitsStep {
	out := []limitsStep{}
	for _, s := range l.Steps {
		step := limitsStep{Provider: s.Provider, Model: s.Model, Effort: s.Effort}
		for _, a := range limitsAccounts {
			if a.label == s.AccountLabel {
				step.Account = a.id
			}
		}
		out = append(out, step)
	}
	return out
}

var limitsNames = map[string]string{
	"claude-fable-5-2": "Fable 5.2", "claude-opus-5-6": "Opus 5.6", "claude-opus-5-5": "Opus 5.5", "claude-sonnet-5-5": "Sonnet 5.5", "claude-haiku-5-5": "Haiku 5.5",
	"gpt-6.3-astra": "GPT-6.3-Astra", "gpt-5.3-codex": "GPT-5.3-Codex",
}

func (s limitsStep) name() string {
	if name := limitsNames[s.Model]; name != "" {
		return name
	}
	return s.Model
}

func (s limitsStep) words() string {
	return strings.TrimSpace(s.name() + " " + s.Effort)
}

func usedSteps(now limitsStep, steps []limitsStep) []limitsStep {
	var out []limitsStep
	for _, s := range steps {
		if !s.Off && s.words() != now.words() {
			out = append(out, s)
		}
	}
	return out
}

func alreadyOn(now limitsStep, steps []limitsStep) string {
	next := usedSteps(now, steps)
	if len(next) == 0 {
		return "Already on " + now.name() + ", so nothing takes over."
	}
	if next[0].Provider == "codex" {
		return "Already on " + now.name() + ", so next is Codex."
	}
	return "Already on " + now.name() + ", so next is " + next[0].words() + "."
}

func (s limitsStep) said() string {
	if s.Provider == "codex" {
		return "Codex " + s.words()
	}
	return s.words()
}

func (c *Core) SetLimitsSetup(value string) bool {
	if !slices.Contains([]string{"", "refused", "unknown", "changed", "check-failed", "older", "busy", "default-refused", "usual", "default-fixed", "early", "default-missing", "own-fixed", "back", "before-back"}, value) {
		return false
	}
	c.mu.Lock()
	c.limitsSetup = value
	if value == "early" {
		c.limitsSaved["k-docs"] = &limitsSavedList{list: "own", steps: []limitsStep{
			{Account: "acct-codex-a", Provider: "codex", Model: "gpt-5.3-codex", Effort: "high", SwitchAt: limitsShare(0.8)},
			{Account: "acct-claude-b", Provider: "claude-code", Model: "claude-haiku-5-5"},
		}}
	}
	c.mu.Unlock()
	return true
}

func limitsRefusal(status int, code, text string) error {
	raw, _ := json.Marshal(fields{"error": text, "code": code})
	return &Refusal{Status: status, Text: string(raw)}
}

func joinSteps(steps []limitsStep) string {
	var words []string
	for _, s := range steps {
		if !s.Off {
			words = append(words, s.said())
		}
	}
	return strings.Join(words, ", then ")
}

func limitsNamesLine(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func (c *Core) seenLoops() (map[string]limitsSeen, error) {
	raw, err := c.limitsPlanDoc(true)
	if err != nil {
		return nil, err
	}
	var doc struct{ Loops []limitsSeen }
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	out := map[string]limitsSeen{}
	for _, l := range doc.Loops {
		out[l.Key] = l
	}
	return out, nil
}

func (s limitsStep) shown(identifiers bool) fields {
	out := fields{"provider": s.Provider, "model": s.Model, "modelName": s.name()}
	for _, a := range limitsAccounts {
		if a.provider == s.Provider {
			out["providerName"] = a.providerName
		}
		if a.id == s.Account {
			out["accountLabel"] = a.label
		}
	}
	for name, value := range map[string]string{"effort": s.Effort, "kind": s.Kind, "permission": s.Permission} {
		if value != "" {
			out[name] = value
		}
	}
	if identifiers && s.Account != "" {
		out["account"] = s.Account
	}
	if s.Off {
		out["off"] = true
	}
	if s.Lanes != nil {
		out["lanes"] = s.Lanes
	}
	if s.SwitchAt != nil && *s.SwitchAt > 0 {
		out["switchAt"] = *s.SwitchAt
	}
	return out
}

func limitsWithKind(steps []limitsStep) []limitsStep {
	out := slices.Clone(steps)
	for i := range out {
		if out[i].Kind == "" {
			out[i].Kind = map[bool]string{true: "new_conversation", false: "same_conversation"}[out[i].Provider == "codex"]
		}
	}
	return out
}

func limitsAccountName(id string) string {
	for _, a := range limitsAccounts {
		if a.id == id {
			return a.label
		}
	}
	return "its usual account"
}

func limitsStepChanges(had, steps []limitsStep) []string {
	words := map[string]string{"accept-edits": "edits files only", "auto": "has auto permission", "full": "has full permission"}
	out := []string{}
	for i, s := range steps {
		at := slices.IndexFunc(had, func(o limitsStep) bool { return o.Provider == s.Provider && o.Model == s.Model })
		if at < 0 {
			continue
		}
		if had[at].Account != s.Account {
			out = append(out, fmt.Sprintf("Step %d goes to %s. It was on %s.", i+1, limitsAccountName(s.Account), limitsAccountName(had[at].Account)))
		}
		if s.Permission != "" && s.Permission != had[at].Permission {
			out = append(out, fmt.Sprintf("Step %d %s.", i+1, words[s.Permission]))
		}
		share := func(v *float64) float64 {
			if v == nil {
				return 0
			}
			return *v
		}
		was, now := share(had[at].SwitchAt), share(s.SwitchAt)
		percent := func(v float64) string { return strconv.FormatFloat(math.Round(v*1000)/10, 'f', -1, 64) + "%" }
		switch {
		case s.SwitchAt == nil || was == now:
		case now == 0:
			out = append(out, fmt.Sprintf("Step %d no longer moves on early. It did at %s used.", i+1, percent(was)))
		case was == 0:
			out = append(out, fmt.Sprintf("Step %d moves on early, at %s used.", i+1, percent(now)))
		default:
			out = append(out, fmt.Sprintf("Step %d moves on early, at %s used. It was %s.", i+1, percent(now), percent(was)))
		}
	}
	return out
}

const backWhy = "It cannot go back by itself, because which provider it starts on is not recorded, so that model cannot be checked."
const backFix = "Add loop.provider to its configuration."

func (c *Core) backChoice(l limitsSeen) (string, bool, bool) {
	blocked := c.limitsSetup == "back" && l.Key == "k-mobile"
	if by := c.limitsBack[l.Key]; by != "" {
		return by, true, !blocked
	}
	if l.List == "none" || blocked || c.limitsSetup == "back" && l.Key == "k-api" {
		return "person", false, !blocked
	}
	return "automatic", true, true
}

func (c *Core) previewBack(row fields, l limitsSeen, asked string, pending *limitsPending) {
	if c.limitsSetup == "before-back" || row["change"] == "refused" {
		return
	}
	by, chosen, can := c.backChoice(l)
	if !can && asked == "automatic" {
		row["change"], row["text"] = "refused", backWhy+" "+backFix
		return
	}
	next := by
	if asked != "" {
		next = asked
	} else if !chosen && can && l.List == "none" {
		next = "automatic"
	}
	text := "Stays where it moved until a person moves it back."
	if next == "automatic" {
		text = "Goes back to " + l.Now.words() + " by itself once its limit has reset."
	} else if !can {
		text += " " + backWhy + " " + backFix
	} else if !chosen && asked == "" {
		text += " Nobody has chosen that yet."
	}
	back := fields{"after": next, "text": text}
	if len(l.Steps) > 0 {
		back["before"] = by
	}
	row["goBack"] = back
	if next != by || asked != "" && !chosen {
		row["change"] = "changed"
		row["changes"] = append(row["changes"].([]string), text)
		if pending.back == nil {
			pending.back = map[string]string{}
		}
		pending.back[l.Key] = next
	}
}

func (c *Core) limitsSetupDoc(identifiers bool) (json.RawMessage, error) {
	seen, err := c.seenLoops()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limitsSetup == "older" {
		return nil, &Refusal{Status: http.StatusNotFound, Text: "404 page not found"}
	}
	if !c.person || c.changes == "remote" {
		return nil, limitsRefusal(http.StatusForbidden, "person", "Only a person's local Studio session can change fallbacks.")
	}
	show := func(steps []limitsStep) []any {
		out := []any{}
		for _, s := range steps {
			out = append(out, s.shown(identifiers))
		}
		return out
	}
	standard := c.limitsDefaultSteps()
	loops, accounts := []any{}, []any{}
	for _, l := range seen {
		steps, list := l.list(), l.List
		if saved := c.limitsSaved[l.Key]; saved != nil {
			steps = saved.steps
			if saved.list != "" {
				list = saved.list
			}
		}
		if list == "default" {
			steps = limitsWithKind(steps)
		}
		loop := fields{"key": l.Key, "title": l.Title, "stateText": l.StateText, "list": list, "can": l.State != "watched", "steps": show(steps)}
		if identifiers && l.State != "watched" {
			loop["permission"] = l.Now.Permission
		}
		if c.limitsSetup == "own-fixed" && l.Key == "k-docs" {
			loop["can"], loop["text"] = false, "Step 2 goes to another existing conversation, which can only be changed with looptender fallbacks."
		}
		if l.State == "watched" {
			loop["text"] = "Looptender can see this session but cannot move it."
		}
		if loop["can"] == true && c.limitsSetup != "before-back" {
			by, chosen, can := c.backChoice(l)
			back := fields{"by": by, "chosen": chosen, "can": can}
			if !can {
				back["text"] = backWhy + " " + backFix
			}
			loop["goBack"] = back
		}
		loops = append(loops, loop)
	}
	slices.SortFunc(loops, func(a, b any) int {
		return strings.Compare(a.(fields)["title"].(string), b.(fields)["title"].(string))
	})
	loops = append(loops,
		fields{"key": "k-old", "title": "Example old · Coordinator", "stateText": "Off", "list": "none", "can": true, "steps": []any{}},
		fields{"key": "k-past", "title": "Example past · Coordinator", "stateText": "Archived", "list": "none", "can": false, "text": "It is archived, or another coordinator carries on its work.", "steps": []any{}},
	)
	for _, a := range limitsAccounts {
		models := []any{}
		for _, id := range a.models {
			efforts := []string{"low", "medium", "high"}
			if strings.Contains(id, "haiku") {
				efforts = []string{}
			}
			models = append(models, fields{"id": id, "name": limitsNames[id], "efforts": efforts})
		}
		account := fields{"label": a.label, "provider": a.provider, "providerName": a.providerName, "models": models}
		if c.limitsSetup == "usual" && a.provider == "codex" {
			account["label"] = "Its usual account"
		} else if identifiers {
			account["account"] = a.id
		}
		if !identifiers {
			account["models"] = []any{}
		}
		accounts = append(accounts, account)
	}
	list := fields{"state": "ok", "can": true, "steps": show(limitsWithKind(standard))}
	if c.limitsSetup == "default-missing" && c.limitsDefault == nil {
		list["state"] = "missing"
	}
	if c.limitsSetup == "default-fixed" {
		list["can"], list["text"] = false, "The default list has a step that is paid by use, which can only be changed with looptender routes."
	}
	return json.Marshal(fields{"schemaVersion": 1, "readAt": c.now().UTC().Truncate(time.Second), "identifiers": identifiers, "default": list, "loops": loops, "accounts": accounts})
}

func limitsShare(share float64) *float64 { return &share }

func (c *Core) limitsDefaultSteps() []limitsStep {
	switch {
	case c.limitsDefault != nil:
		return c.limitsDefault
	case c.limitsSetup == "default-missing":
		return []limitsStep{}
	}
	steps := []limitsStep{
		{Account: "acct-codex-a", Provider: "codex", Model: "gpt-5.3-codex", Effort: "high", Permission: "full"},
		{Account: "acct-claude-b", Provider: "claude-code", Model: "claude-sonnet-5-5", Effort: "medium"},
	}
	if c.limitsSetup == "early" {
		steps[0].SwitchAt = limitsShare(0.855)
	}
	return steps
}

func (c *Core) prepareLimitsDefault(loops []string, seen map[string]limitsSeen, back string) (json.RawMessage, error) {
	steps := c.limitsDefaultSteps()
	if len(steps) == 0 {
		return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", "There is no default list yet. Nothing was changed.")
	}
	pending := limitsPending{loops: loops, changes: map[string]string{}, titles: map[string]string{}, checks: map[string]int{}, steps: steps, expires: c.now().Add(10 * time.Minute), follow: true}
	rows, can := []any{}, false
	for _, key := range loops {
		l, ok := seen[key]
		if !ok {
			return nil, limitsRefusal(http.StatusNotFound, "unknown_loop", "One of these coordinators is not here any more.")
		}
		list, had := l.list(), l.List
		if saved := c.limitsSaved[key]; saved != nil {
			list, had = saved.steps, saved.list
		}
		before, change := joinSteps(list), "changed"
		text := "Had " + before + ". It uses the default list from now on, and changes with it. Its own list stays on this device, unused."
		if before == "" {
			before, text = "No fallbacks", "Had no fallbacks. It uses the default list from now on, and changes with it."
		}
		if had == "default" {
			change, text = "same", "Had "+before+"."
		}
		row := fields{"key": key, "title": l.Title, "change": change, "before": before, "after": joinSteps(steps), "text": text, "changes": []string{}}
		c.previewBack(row, l, back, &pending)
		change = row["change"].(string)
		can = can || change == "changed"
		pending.changes[key], pending.titles[key], pending.checks[key] = change, l.Title, len(usedSteps(l.Now, steps))
		rows = append(rows, row)
	}
	reply := fields{"schemaVersion": 1, "preview": fields{
		"lead": joinSteps(steps), "notes": []string{}, "loops": rows, "can": can,
		"allows": []any{fields{"code": "new_conversation", "title": "Starts new conversations on Codex.", "text": "At most 3 per coordinator, an hour apart."}},
	}}
	if can {
		c.limitsSeq++
		id := fmt.Sprintf("limits-%d", c.limitsSeq)
		c.limitsPendings[id] = pending
		reply["confirmation"], reply["expiresAt"] = id, pending.expires
	}
	return json.Marshal(reply)
}

func (c *Core) prepareLimits(body json.RawMessage, form string) (json.RawMessage, error) {
	var req struct {
		Loops   []string     `json:"loops"`
		Steps   []limitsStep `json:"steps"`
		Default bool         `json:"default"`
		Follow  bool         `json:"useDefault"`
		GoBack  string       `json:"goBack"`
	}
	d := json.NewDecoder(bytes.NewReader(body))
	d.DisallowUnknownFields()
	if d.Decode(&req) != nil {
		return nil, limitsRefusal(http.StatusBadRequest, "not_understood", "This list could not be read. Nothing was changed.")
	}
	if req.GoBack != "" && (len(req.Loops) == 0 || req.GoBack != "automatic" && req.GoBack != "person") {
		return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", "Choose who takes a coordinator back.")
	}
	onlyBack := req.GoBack != "" && !req.Follow && len(req.Steps) == 0 && !req.Default
	if req.Follow && (req.Default || len(req.Steps) > 0) {
		return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", "Using the default list takes no steps. Nothing was changed.")
	}
	for i, s := range req.Steps {
		if s.SwitchAt != nil && (*s.SwitchAt < 0 || *s.SwitchAt > 1) {
			return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", fmt.Sprintf("Step %d: switching early takes a share between 0 and 1. Nothing was changed.", i+1))
		}
		if at := slices.IndexFunc(req.Steps, func(o limitsStep) bool {
			return o.Provider == s.Provider && o.Model == s.Model && o.Account == s.Account && o.Kind == s.Kind
		}); at < i {
			return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", fmt.Sprintf("Step %d is the same model as step %d, so it could not help. Leave one of them out. Nothing was changed.", i+1, at+1))
		}
	}
	for i := range req.Steps {
		if req.Steps[i].Account == "usual" {
			req.Steps[i].Account = ""
		}
	}
	if len(req.Loops) == 0 && !req.Default || len(req.Steps) == 0 && !req.Follow && !onlyBack {
		return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", "Choose at least one coordinator and one step. Nothing was changed.")
	}
	seen, err := c.seenLoops()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form {
		return nil, limitsRefusal(http.StatusForbidden, "session", "This page is out of date. Reload it.")
	}
	if req.Follow {
		return c.prepareLimitsDefault(req.Loops, seen, req.GoBack)
	}
	pending := limitsPending{loops: req.Loops, changes: map[string]string{}, titles: map[string]string{}, checks: map[string]int{}, steps: req.Steps, expires: c.now().Add(10 * time.Minute), usesAll: req.Default}
	rows, stays, more, can := []any{}, []string{}, []string{}, false
	asked := slices.ContainsFunc(req.Steps, func(s limitsStep) bool { return !s.Off && s.Permission == "full" })
	for i, key := range req.Loops {
		l, ok := seen[key]
		if !ok {
			return nil, limitsRefusal(http.StatusNotFound, "unknown_loop", "One of these coordinators is not here any more.")
		}
		before, after := joinSteps(l.list()), joinSteps(req.Steps)
		had := "Had " + before + "."
		if before == "" {
			had = "Had no fallbacks."
		}
		list := l.list()
		if saved := c.limitsSaved[key]; saved != nil {
			list = saved.steps
		} else if l.List == "default" {
			list = c.limitsDefaultSteps()
		}
		change, text, changes := "changed", had, limitsStepChanges(list, req.Steps)
		if before == "" {
			before = "No fallbacks"
		}
		switch {
		case l.State == "watched":
			change, text = "refused", "Looptender can see this session but cannot move it."
		case c.limitsSetup == "refused" && i == 0:
			change, text = "refused", "It is archived, or another coordinator carries on its work."
		case onlyBack && len(l.Steps) == 0:
			change, text = "refused", "Set its steps first."
		case onlyBack:
			after, change = before, "same"
		case before == after && l.List == "default":
			text = had + " It gets a list of its own and no longer follows the default list."
		case before == after && len(changes) == 0:
			change, text = "same", had
		case slices.ContainsFunc(req.Steps, func(s limitsStep) bool { return s.words() == l.Now.words() }):
			text = had + " " + alreadyOn(l.Now, req.Steps)
		}
		row := fields{"key": key, "title": l.Title, "change": change, "before": before, "after": after, "text": text, "changes": changes}
		c.previewBack(row, l, req.GoBack, &pending)
		change = row["change"].(string)
		pending.changes[key], pending.titles[key], pending.checks[key] = change, l.Title, len(usedSteps(l.Now, req.Steps))
		can = can || change == "changed"
		if change == "changed" && !onlyBack {
			switch name := strings.TrimSuffix(l.Title, " · Coordinator"); {
			case l.Now.Permission == "full":
				stays = append(stays, name)
			case asked:
				more = append(more, name)
			}
		}
		rows = append(rows, row)
	}
	allows := []any{}
	if slices.ContainsFunc(req.Steps, func(s limitsStep) bool { return s.Provider == "codex" }) {
		allows = append(allows, fields{"code": "new_conversation", "title": "Starts new conversations on Codex.", "text": "At most 3 per coordinator, an hour apart."})
	}
	if len(stays) > 0 {
		allows = append(allows, fields{"code": "full_permission", "title": "Full permission stays for " + limitsNamesLine(stays) + ":", "text": "any file, any command, without asking."})
	}
	if len(more) > 0 {
		allows = append(allows, fields{"code": "full_permission", "title": "Full permission, more than now, for " + limitsNamesLine(more) + ":", "text": "any file, any command, without asking."})
	}
	notes := []string{}
	for i, s := range req.Steps {
		switch {
		case s.Off:
			notes = append(notes, fmt.Sprintf("Step %d is off.", i+1))
		case s.Provider == "claude-code" || s.Lanes != nil && s.Lanes.Keep:
			notes = append(notes, fmt.Sprintf("Step %d: lanes stay on their own model at this step for now.", i+1))
		case s.Lanes != nil && s.Lanes.Model != "":
			notes = append(notes, fmt.Sprintf("Step %d: lanes go to %s.", i+1, limitsStep{Model: s.Lanes.Model, Effort: s.Lanes.Effort}.words()))
		default:
			notes = append(notes, fmt.Sprintf("Step %d: lanes go to it too.", i+1))
		}
	}
	followers, names, following := []string{}, []string{}, []any{}
	for _, l := range seen {
		if l.List == "default" && !slices.Contains(req.Loops, l.Key) {
			followers, names = append(followers, l.Title), append(names, strings.TrimSuffix(l.Title, " · Coordinator"))
		}
	}
	for _, title := range slices.Sorted(slices.Values(followers)) {
		for _, l := range seen {
			if l.Title == title && l.List == "default" {
				follower := fields{"key": l.Key, "title": title, "change": "changed", "before": joinSteps(l.list()), "after": joinSteps(req.Steps), "text": "Had " + joinSteps(l.list()) + ".", "changes": limitsStepChanges(c.limitsDefaultSteps(), req.Steps)}
				c.previewBack(follower, l, "", &pending)
				following = append(following, follower)
			}
		}
	}
	slices.Sort(followers)
	slices.Sort(names)
	text := "Changes the default list."
	switch len(names) {
	case 0:
	case 1:
		text = "Changes the default list, which " + names[0] + " also follows."
	default:
		text = "Changes the default list, which " + limitsNamesLine(names) + " also follow."
	}
	if len(req.Loops) == 0 && len(names) > 0 {
		text = limitsNamesLine(names) + " follow this list."
		if len(names) == 1 {
			text = names[0] + " follows this list."
		}
	}
	change := "changed"
	if problem := c.limitsDefaultProblem(req.Steps, seen, req.Loops); problem != "" {
		if req.Default && c.limitsSetup != "default-refused" {
			return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", problem+" Nothing was changed.")
		}
		change, text, pending.usesAll = "refused", problem, false
		for _, entry := range following {
			entry.(fields)["change"], entry.(fields)["text"] = "refused", "It runs Opus 5.5 now, which the new list leaves out. Keep that step, or move the coordinator first."
		}
	}
	reply := fields{"schemaVersion": 1, "preview": fields{
		"lead": joinSteps(req.Steps), "notes": notes, "loops": rows, "allows": allows, "can": can || pending.usesAll,
		"default": fields{"change": change, "text": text, "followers": followers, "loops": following, "before": joinSteps(c.limitsDefaultSteps()), "after": joinSteps(req.Steps), "changes": limitsStepChanges(c.limitsDefaultSteps(), req.Steps)},
	}}
	if onlyBack {
		delete(reply["preview"].(fields), "default")
	}
	if !can && !pending.usesAll {
		return json.Marshal(reply)
	}
	c.limitsSeq++
	id := fmt.Sprintf("limits-%d", c.limitsSeq)
	c.limitsPendings[id] = pending
	reply["confirmation"], reply["expiresAt"] = id, pending.expires
	return json.Marshal(reply)
}

func limitsSavedLine(results []any) string {
	count, parts := map[string]int{}, []string{}
	for _, r := range results {
		count[r.(fields)["outcome"].(string)]++
	}
	for _, x := range [][2]string{{"saved", "saved"}, {"unchanged", "already like this"}, {"refused", "not saved"}, {"unknown", "to look at"}} {
		if count[x[0]] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", count[x[0]], x[1]))
		}
	}
	return strings.Join(parts, ", ") + "."
}

func (c *Core) limitsDefaultProblem(steps []limitsStep, seen map[string]limitsSeen, chosen []string) string {
	if c.limitsSetup == "default-refused" {
		return "Example-site follows this list. It runs Opus 5.5 now, which the new list leaves out. Keep that step, or move the coordinator first."
	}
	reached := []limitsSeen{}
	for _, l := range seen {
		if l.State != "watched" && (l.List == "default" || slices.Contains(chosen, l.Key)) {
			reached = append(reached, l)
		}
	}
	slices.SortFunc(reached, func(a, b limitsSeen) int { return strings.Compare(a.Title, b.Title) })
	for i, s := range steps {
		if s.Provider != "codex" {
			continue
		}
		if s.Lanes != nil && s.Lanes.Keep {
			return fmt.Sprintf("Step %d: the default list cannot say that lanes keep their own model there. Set it on each coordinator.", i+1)
		}
		for _, l := range reached {
			if s.Permission == "" && l.Now.Permission != reached[0].Now.Permission {
				return fmt.Sprintf("Step %d: %s and %s have different permissions now, and the default list holds one. Choose one for this step.", i+1, strings.TrimSuffix(reached[0].Title, " · Coordinator"), strings.TrimSuffix(l.Title, " · Coordinator"))
			}
		}
	}
	return ""
}

func (c *Core) takeLimits(body json.RawMessage, form string, check bool) (limitsPending, error) {
	var req struct{ Confirmation string }
	_ = json.Unmarshal(body, &req)
	p, ok := c.limitsPendings[req.Confirmation]
	delete(c.limitsPendings, req.Confirmation)
	if form != c.form {
		return p, limitsRefusal(http.StatusForbidden, "session", "This page is out of date. Reload it.")
	}
	if !ok || p.check != check || c.now().After(p.expires) {
		return p, limitsRefusal(http.StatusConflict, "expired", "This review expired or was already used. Review again; nothing was changed.")
	}
	return p, nil
}

func (c *Core) confirmLimits(body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.takeLimits(body, form, false)
	if err != nil {
		return nil, err
	}
	if c.limitsSetup == "changed" {
		c.limitsSetup = ""
		return nil, limitsRefusal(http.StatusConflict, "changed", "Something changed since this review. Nothing was changed; review again.")
	}
	if c.limitsSetup == "busy" {
		c.limitsSetup = ""
		return nil, limitsRefusal(http.StatusConflict, "busy", "The list of coordinators is changing. Nothing was changed; try again in a moment.")
	}
	results, saved, requests := []any{}, []string{}, 0
	if p.usesAll {
		c.limitsDefault = p.steps
		results = append(results, fields{"title": "Default list", "outcome": "saved", "text": "Saved."})
	}
	for i, key := range p.loops {
		outcome, text := "saved", "Saved. Not checked yet."
		switch {
		case p.changes[key] == "refused":
			outcome, text = "refused", "Not saved."
		case p.changes[key] == "same":
			outcome, text = "unchanged", "No change."
		case c.limitsSetup == "unknown" && i == 0:
			outcome, text = "unknown", "Looptender cannot tell whether this was saved. Look at the list before trying again."
		default:
			if by := p.back[key]; by != "" {
				c.limitsBack[key] = by
			}
			if len(p.steps) == 0 {
				text = "Saved."
				break
			}
			saved = append(saved, key)
			requests += p.checks[key]
			c.limitsSaved[key] = &limitsSavedList{steps: p.steps, list: map[bool]string{true: "default", false: "own"}[p.follow]}
		}
		results = append(results, fields{"key": key, "title": p.titles[key], "outcome": outcome, "text": text})
	}
	out := fields{"schemaVersion": 1, "results": results, "summary": limitsSavedLine(results)}
	if len(saved) > 0 {
		out["check"] = fields{"loops": saved, "requests": requests, "text": fmt.Sprintf("Only a checked step is used. Each coordinator checks its own steps: %d small real requests in all.", requests)}
	}
	return json.Marshal(out)
}

func (c *Core) prepareLimitsCheck(body json.RawMessage, form string) (json.RawMessage, error) {
	var req struct{ Loops []string }
	_ = json.Unmarshal(body, &req)
	seen, err := c.seenLoops()
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if form != c.form || len(req.Loops) == 0 {
		return nil, limitsRefusal(http.StatusForbidden, "session", "This page is out of date. Reload it.")
	}
	titles, lists, requests := map[string]string{}, map[string][]limitsStep{}, 0
	for _, key := range req.Loops {
		titles[key], lists[key] = seen[key].Title, seen[key].list()
		requests += len(lists[key])
	}
	if requests == 0 {
		return nil, limitsRefusal(http.StatusUnprocessableEntity, "refused", "There is no step to check. Nothing was sent.")
	}
	text := fmt.Sprintf("Sends %d small real requests, one for each step. It uses a little of those accounts' usage.", requests)
	if requests == 1 {
		provider := "Claude"
		for _, list := range lists {
			if len(list) == 1 && list[0].Provider == "codex" {
				provider = "Codex"
			}
		}
		text = "Sends 1 small real request to " + provider + ". It uses a little of that account's usage."
	}
	c.limitsSeq++
	id := fmt.Sprintf("limits-%d", c.limitsSeq)
	c.limitsPendings[id] = limitsPending{loops: req.Loops, titles: titles, lists: lists, expires: c.now().Add(10 * time.Minute), check: true}
	return json.Marshal(fields{"schemaVersion": 1, "confirmation": id, "loops": req.Loops, "requests": requests, "text": text})
}

func (c *Core) confirmLimitsCheck(body json.RawMessage, form string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.takeLimits(body, form, true)
	if err != nil {
		return nil, err
	}
	results := []any{}
	for i, key := range p.loops {
		outcome, text := "passed", "Ready"
		if c.limitsSetup == "check-failed" && i == 0 {
			outcome, text = "failed", "Codex did not accept the model."
		} else if saved := c.limitsSaved[key]; saved != nil {
			saved.checked = true
		} else {
			c.limitsSaved[key] = &limitsSavedList{steps: p.lists[key], checked: true}
		}
		results = append(results, fields{"key": key, "title": p.titles[key], "outcome": outcome, "text": text})
	}
	return json.Marshal(fields{"results": results})
}

func (c *Core) applySavedLimits(now time.Time, loops []any) {
	for _, entry := range loops {
		loop := entry.(fields)
		saved := c.limitsSaved[loop["key"].(string)]
		if saved == nil && loop["list"] == "default" && c.limitsDefault != nil {
			saved = &limitsSavedList{steps: c.limitsDefault}
		}
		if saved == nil {
			continue
		}
		route := loop["now"].(fields)
		effort, _ := route["effort"].(string)
		used := usedSteps(limitsStep{Model: route["model"].(string), Effort: effort}, saved.steps)
		if len(used) == 0 {
			continue
		}
		steps := []any{}
		for i, s := range used {
			provider, kind, after := "Claude Code", "same_conversation", "model"
			if s.Provider == "codex" {
				provider, kind, after = "Codex", "new_conversation", "provider"
			}
			to := planRoute(s.Provider, provider, s.Model, limitsNames[s.Model], s.Effort, "claude-a")
			to["permission"], to["permissionText"] = route["permission"], route["permissionText"]
			if s.Permission == "full" {
				to["permission"], to["permissionText"] = "full", "Full"
			}
			steps = append(steps, planStep(now, i+1, to, kind, after, saved.checked))
		}
		loop["steps"] = steps
		if saved.list != "" {
			loop["list"] = saved.list
		}
		if loop["state"] == "held" {
			continue
		}
		loop["gaps"], loop["outcome"], loop["summary"] = []any{}, "next", "At a limit: "+used[0].said()+" takes over. Ready; checked 1m ago."
		if !saved.checked {
			loop["outcome"], loop["summary"] = "waits", "At a limit: it waits for the reset, because none of its fallbacks was checked."
			loop["gaps"] = []any{planGap("never_checked", "Step 1 has never been checked, and only a step that passed a check is used.", "check_now", "Check it now. A check is one small real request.", "")}
		}
	}
}
