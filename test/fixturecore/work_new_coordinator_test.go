package fixturecore

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func TestWorkNewCoordinatorOptionsPrepareConfirm(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	options := func() studio.WorkNewCoordinatorOptions {
		resp, err := http.Get(srv.URL + "/work/new/coordinator/options")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("options: %d %s", resp.StatusCode, raw)
		}
		valid(t, "workNewCoordinatorOptions")(raw, nil)
		var opts studio.WorkNewCoordinatorOptions
		if err := json.Unmarshal(raw, &opts); err != nil {
			t.Fatal(err)
		}
		return opts
	}
	post := func(path, body, form string) (int, studio.WorkNewCoordinatorReply) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", form)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var rep studio.WorkNewCoordinatorReply
		if resp.StatusCode == http.StatusOK {
			valid(t, "workNewCoordinatorReply")(raw, nil)
			if err := json.Unmarshal(raw, &rep); err != nil {
				t.Fatal(err)
			}
		}
		return resp.StatusCode, rep
	}
	prepare := func(body string) studio.WorkNewCoordinatorReply {
		code, rep := post("/work/new/coordinator/prepare", body, "form-session-1")
		if code != http.StatusOK {
			t.Fatalf("prepare %s: %d", body, code)
		}
		return rep
	}

	forget := func() {
		c.mu.Lock()
		c.coordinatorHomes = map[string]bool{}
		c.mu.Unlock()
	}
	opts := options()
	if len(opts.Projects) != 3 || len(opts.Routes) != 2 || opts.Hold != "" || opts.Launches.MaxPerDay != 6 {
		t.Fatalf("options: %+v", opts)
	}
	rep := prepare(`{"project":"/workspace/example-site","route":"claude-sonnet","agreement":"local","goal":"Ship the example site.","lanes":true,"talksTo":["k-api"],"report":"off","slice":""}`)
	if rep.Preview == nil || rep.Preview.Agreement != "local" || !rep.Preview.Lanes || len(rep.Preview.TalksTo) != 1 || !strings.Contains(rep.Preview.FirstMessage, "Ship the example site.") {
		t.Fatalf("preview: %+v %+v", rep.Preview, rep.Result)
	}
	code, done := post("/work/new/coordinator/confirm", `{"action":"launch_coordinator"}`, rep.Preview.Form)
	if code != http.StatusOK || done.Result == nil || done.Result.Outcome != "done" || done.Result.Loop != rep.Preview.Loop || !strings.Contains(done.Result.Text, "Its first turn is not confirmed yet") {
		t.Fatalf("confirm: %d %+v", code, done.Result)
	}
	if code, again := post("/work/new/coordinator/confirm", `{"action":"launch_coordinator"}`, rep.Preview.Form); code != http.StatusOK || again.Result == nil || again.Result.Outcome != "review_again" {
		t.Fatalf("reused review: %d %+v", code, again.Result)
	}
	if opts := options(); opts.Launches.Today != 3 {
		t.Fatalf("launch not counted: %+v", opts.Launches)
	}
	if again := prepare(`{"project":"/workspace/example-site","route":"claude-sonnet","agreement":"local"}`); again.Result == nil || again.Result.Field != "project" || !strings.Contains(again.Result.Text, "already exists, perhaps from an earlier launch") {
		t.Fatalf("second launch of the same loop: %+v", again.Result)
	}

	for want, body := range map[string]string{
		"project:submodules":           `{"project":"/workspace/example-submodules"}`,
		"project:each worktree":        `{"project":"/workspace/example-worktrees"}`,
		"project:filter driver":        `{"project":"/workspace/example-filter"}`,
		"project:partial clone":        `{"project":"/workspace/example-partial"}`,
		"project:cannot be found":      `{"project":"/workspace/elsewhere"}`,
		"project:full path":            `{"project":"example-app"}`,
		"slice:which slice":            `{"project":"/workspace/example-api"}`,
		"agreement:already has":        `{"project":"/workspace/example-api","agreement":"local","slice":"Docs only."}`,
		"agreement:confirms it":        `{"project":"/workspace/example-docs"}`,
		"route:not in the standard":    `{"project":"/workspace/example-app","route":"codex-high"}`,
		"report:Telegram is not set":   `{"project":"/workspace/example-app","report":"telegram"}`,
		"talksTo:no longer running":    `{"project":"/workspace/example-app","talksTo":["k-gone"]}`,
		"toolchains:presence check":    `{"project":"/workspace/example-app","toolchains":["cargo"]}`,
		"agreement:Standard or Local":  `{"project":"/workspace/example-app","agreement":"hands-off"}`,
		"project:uncommitted changes":  `{"project":"/workspace/example-dirty"}`,
		"project:borrows objects from": `{"project":"/workspace/example-alternates"}`,
	} {
		field, text, _ := strings.Cut(want, ":")
		rep := prepare(body)
		if rep.Result == nil || rep.Result.Outcome != "refused" || rep.Result.Field != field || !strings.Contains(rep.Result.Text, text) {
			t.Errorf("%s: %+v", want, rep.Result)
		}
	}

	for reason, text := range map[string]string{"busy": "nother coordinator launch is running on this device", "cap": "the most a day.", "record": "cannot be used, so no launch is counted"} {
		c.SetCoordinatorHold(reason)
		if opts := options(); opts.Hold == "" {
			t.Errorf("%s hold missing", reason)
		}
		rep := prepare(`{"project":"/workspace/example-app"}`)
		if rep.Result == nil || rep.Result.Outcome != "refused" || !strings.Contains(rep.Result.Text, text) || !strings.HasSuffix(rep.Result.Text, " Nothing was started.") {
			t.Errorf("%s prepare: %+v", reason, rep.Result)
		}
	}
	c.SetCoordinatorHold("")
	forget()
	ready := prepare(`{"project":"/workspace/example-app"}`)
	c.SetCoordinatorHold("busy")
	busyText := "Another coordinator launch is running on this device. Nothing was started."
	if rep := prepare(`{"project":"/workspace/example-app"}`); rep.Result == nil || rep.Result.Text != busyText {
		t.Errorf("busy prepare: %+v", rep.Result)
	}
	if _, res := post("/work/new/coordinator/confirm", `{"action":"launch_coordinator"}`, ready.Preview.Form); res.Result == nil || res.Result.Outcome != "refused" || res.Result.Text != busyText {
		t.Errorf("busy confirm: %+v", res.Result)
	}
	c.SetCoordinatorHold("")
	forget()
	ready = prepare(`{"project":"/workspace/example-app"}`)
	c.SetCoordinatorHold("lock")
	if opts := options(); opts.Hold != "" {
		t.Errorf("lock shows in options: %q", opts.Hold)
	}
	if _, res := post("/work/new/coordinator/confirm", `{"action":"launch_coordinator"}`, ready.Preview.Form); res.Result == nil || res.Result.Outcome != "refused" || !strings.HasPrefix(res.Result.Text, "The coordinator launch lock cannot be taken: ") {
		t.Errorf("lock confirm: %+v", res.Result)
	}
	c.SetCoordinatorHold("")
	c.SetCoordinatorChanged(true)
	forget()
	changed := prepare(`{"project":"/workspace/example-app"}`)
	if _, res := post("/work/new/coordinator/confirm", `{"action":"launch_coordinator"}`, changed.Preview.Form); res.Result == nil || res.Result.Outcome != "review_again" || !res.Result.Retry {
		t.Errorf("changed confirm: %+v", res.Result)
	}
	c.SetCoordinatorChanged(false)
	for field, body := range map[string]string{
		"goal":  `{"project":"/workspace/example-app","goal":"` + strings.Repeat("例", 101) + `"}`,
		"slice": `{"project":"/workspace/example-api","slice":"` + strings.Repeat("例", 67) + `"}`,
	} {
		rep := prepare(body)
		if rep.Result == nil || rep.Result.Field != field || !strings.Contains(rep.Result.Text, "bytes. Nothing was started.") {
			t.Errorf("%s bytes: %+v", field, rep.Result)
		}
	}

	for outcome, want := range map[string]string{"uncertain": "uncertain", "uncertain-unheld": "uncertain", "failed": "failed"} {
		c.SetCoordinatorOutcome(outcome)
		forget()
		rep := prepare(`{"project":"/workspace/example-app"}`)
		if rep.Preview == nil {
			t.Fatalf("%s: %+v", outcome, rep.Result)
		}
		_, res := post("/work/new/coordinator/confirm", `{"action":"launch_coordinator"}`, rep.Preview.Form)
		if res.Result == nil || res.Result.Outcome != want {
			t.Fatalf("%s: %+v", outcome, res.Result)
		}
		if outcome == "uncertain-unheld" && !strings.Contains(res.Result.Text, "so the loop is not held. Stop it with looptender stop -c ") {
			t.Fatalf("unheld text: %q", res.Result.Text)
		}
	}
	c.SetCoordinatorOutcome("")

	if code, _ := post("/work/new/coordinator/prepare", `{"project":"/workspace/example-app","extra":true}`, "form-session-1"); code != http.StatusBadRequest {
		t.Fatalf("unknown field = %d", code)
	}
	if code, _ := post("/work/new/coordinator/prepare", `{"project":"/workspace/example-app"}`, "form-other"); code != http.StatusForbidden {
		t.Fatalf("foreign form = %d", code)
	}
	c.SetPerson(false)
	if resp, _ := http.Get(srv.URL + "/work/new/coordinator/options"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-person options = %d", resp.StatusCode)
	}
	if code, _ := post("/work/new/coordinator/prepare", `{"project":"/workspace/example-app"}`, "form-session-1"); code != http.StatusForbidden {
		t.Fatalf("non-person prepare = %d", code)
	}
}

func TestWorkNewCoordinatorRunsOnAnAccount(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	ctx := context.Background()
	options := func() map[string]json.RawMessage {
		t.Helper()
		raw, err := c.WorkNewCoordinatorOptions(ctx)
		valid(t, "workNewCoordinatorOptions")(raw, err)
		doc := map[string]json.RawMessage{}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		return doc
	}
	prepare := func(runs string) studio.WorkNewCoordinatorReply {
		t.Helper()
		raw, err := c.PrepareWorkNewCoordinator(ctx, "", json.RawMessage(`{"project":"/workspace/example-app"`+runs+`}`), "form-session-1")
		valid(t, "workNewCoordinatorReply")(raw, err)
		var rep studio.WorkNewCoordinatorReply
		if err := json.Unmarshal(raw, &rep); err != nil {
			t.Fatal(err)
		}
		return rep
	}
	const account = `,"account":"acct-1","model":"claude-opus-5-5","effort":"medium"`
	c.SetCoordinatorRunsOn("accounts")
	if doc := options(); string(doc["routes"]) != "[]" || !strings.Contains(string(doc["accounts"]), `"id":"acct-2"`) {
		t.Fatalf("accounts without routes: %s %s", doc["routes"], doc["accounts"])
	}
	p := prepare(account).Preview
	if p == nil || p.Route != "" || p.Account != "acct-1" || p.Model != "claude-opus-5-5" || p.Effort != "medium" {
		t.Fatalf("account preview: %+v", p)
	}
	if got := p.Lines[2][0].T; got != "Starts one headless Claude Code session on claude-a (claude-opus-5-5, medium), for this coordinator only. The standard routes stay as they are." {
		t.Fatalf("review line: %q", got)
	}
	for runs, field := range map[string]string{
		"":                                   "route",
		`,"route":"claude-sonnet"` + account: "account",
		`,"account":"acct-9","model":"claude-opus-5-5","effort":"medium"`:      "account",
		`,"account":"acct-2","model":"claude-opus-5-5","effort":"medium"`:      "model",
		`,"account":"acct-1","model":"claude-opus-5-5","effort":"extravagant"`: "effort",
	} {
		if r := prepare(runs).Result; r == nil || r.Outcome != "refused" || r.Field != field {
			t.Errorf("%s: %+v, want field %s", runs, r, field)
		}
	}
	c.SetCoordinatorRunsOn("none")
	if doc := options(); string(doc["accounts"]) != "[]" || string(doc["unavailableAccounts"]) != "[]" {
		t.Errorf("no accounts must stay arrays: %s %s", doc["accounts"], doc["unavailableAccounts"])
	}
	for value, usable := range map[string]bool{"some-unavailable": true, "all-unavailable": false} {
		c.SetCoordinatorRunsOn(value)
		doc := options()
		if (string(doc["accounts"]) != "[]") != usable || !strings.Contains(string(doc["unavailableAccounts"]), `"reason":"Needs a review on Accounts."`) {
			t.Errorf("%s: %s %s", value, doc["accounts"], doc["unavailableAccounts"])
		}
	}
	c.SetCoordinatorRunsOn("older")
	if doc := options(); doc["accounts"] != nil || doc["unavailableAccounts"] != nil {
		t.Errorf("an older core sends accounts: %s %s", doc["accounts"], doc["unavailableAccounts"])
	}
	if p := prepare("").Preview; p == nil || p.Route != "claude-opus-high" || p.Account != "" {
		t.Errorf("default route: %+v", p)
	}
	if _, err := c.PrepareWorkNewCoordinator(ctx, "", json.RawMessage(`{"project":"/workspace/example-app"`+account+`}`), "form-session-1"); err == nil {
		t.Error("an older core takes an account")
	}
	if c.SetCoordinatorRunsOn("elsewhere") {
		t.Error("an unknown fixture value is taken")
	}
}
