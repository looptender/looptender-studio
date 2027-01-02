package fixturecore

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
)

type menuLoginClient struct {
	t   *testing.T
	url string
}

func (m menuLoginClient) settings() studio.SettingsDoc {
	m.t.Helper()
	resp, err := http.Get(m.url + "/settings")
	if err != nil {
		m.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		m.t.Fatalf("GET /settings = %d %s %v", resp.StatusCode, raw, err)
	}
	valid(m.t, "settingsDoc")(raw, nil)
	var doc studio.SettingsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		m.t.Fatal(err)
	}
	return doc
}

func (m menuLoginClient) post(path, body, form string) (int, studio.ChangeReply) {
	m.t.Helper()
	req, _ := http.NewRequest(http.MethodPost, m.url+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Keepgoing-Form", form)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		m.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		m.t.Fatal(err)
	}
	var out studio.ChangeReply
	if resp.StatusCode == http.StatusOK {
		valid(m.t, "changeReply")(raw, nil)
		if err := json.Unmarshal(raw, &out); err != nil {
			m.t.Fatal(err)
		}
	}
	return resp.StatusCode, out
}

func (m menuLoginClient) change(prepare, confirm string) studio.ChangeReply {
	m.t.Helper()
	status, prep := m.post("/settings/prepare", prepare, "form-session-1")
	if status != http.StatusOK || prep.Preview == nil {
		m.t.Fatalf("prepare %s = %d %+v", prepare, status, prep)
	}
	status, done := m.post("/settings/confirm", confirm, prep.Preview.Form)
	if status != http.StatusOK || done.Result == nil {
		m.t.Fatalf("confirm %s = %d %+v", confirm, status, done)
	}
	return done
}

func newMenuLoginClient(t *testing.T) (*Core, menuLoginClient) {
	c := New(nil)
	ts := httptest.NewServer(c.API())
	t.Cleanup(ts.Close)
	return c, menuLoginClient{t: t, url: ts.URL}
}

func TestMenuLoginIsAbsentUntilTheCoreOffersIt(t *testing.T) {
	c, m := newMenuLoginClient(t)
	if got := m.settings().MenuLogin; got != nil {
		t.Fatalf("menuLogin = %+v, want none", got)
	}
	for _, body := range []string{`{"action":"set_menu_start_at_login","enabled":true}`, `{"action":"answer_menu_start_at_login_not_now"}`} {
		status, reply := m.post("/settings/prepare", body, "form-session-1")
		if status != http.StatusOK || reply.Result == nil || reply.Result.Outcome != "refused" || reply.Preview != nil {
			t.Fatalf("prepare %s without the setting = %d %+v", body, status, reply)
		}
	}
	if c.SetMenuLogin("sometimes") {
		t.Fatal("an unknown state was accepted")
	}
	if !c.SetMenuLogin("unasked") {
		t.Fatal("unasked was refused")
	}
	got := m.settings().MenuLogin
	if got == nil || !got.Offered || got.StartAtLogin || got.Asked || got.Problem != "" {
		t.Fatalf("menuLogin = %+v, want offered, off and not asked", got)
	}
	c.Reset()
	if got := m.settings().MenuLogin; got != nil {
		t.Fatalf("menuLogin after reset = %+v, want none", got)
	}
}

func TestMenuLoginAnswersAreReviewedAndSaved(t *testing.T) {
	c, m := newMenuLoginClient(t)
	c.SetMenuLogin("unasked")
	done := m.change(`{"action":"answer_menu_start_at_login_not_now"}`, `{"action":"answer_menu_start_at_login_not_now"}`)
	if done.Result.Outcome != "done" {
		t.Fatalf("not now = %+v", done.Result)
	}
	if got := m.settings().MenuLogin; got == nil || !got.Asked || got.StartAtLogin {
		t.Fatalf("after not now menuLogin = %+v, want asked and off", got)
	}
	done = m.change(`{"action":"set_menu_start_at_login","enabled":true}`, `{"action":"set_menu_start_at_login"}`)
	if done.Result.Outcome != "done" {
		t.Fatalf("turn on = %+v", done.Result)
	}
	if got := m.settings().MenuLogin; got == nil || !got.Asked || !got.StartAtLogin {
		t.Fatalf("after turn on menuLogin = %+v, want asked and on", got)
	}
	done = m.change(`{"action":"set_menu_start_at_login","enabled":false}`, `{"action":"set_menu_start_at_login"}`)
	if got := m.settings().MenuLogin; done.Result.Outcome != "done" || got == nil || got.StartAtLogin {
		t.Fatalf("after turn off = %+v, menuLogin = %+v", done.Result, got)
	}
}

func TestMenuLoginRefusesWhatItCannotDo(t *testing.T) {
	c, m := newMenuLoginClient(t)
	c.SetMenuLogin("unasked")
	for _, body := range []string{
		`{"action":"set_menu_start_at_login"}`,
		`{"action":"set_menu_start_at_login","kind":"needs_you","enabled":true}`,
		`{"action":"answer_menu_start_at_login_not_now","enabled":true}`,
		`{"action":"answer_menu_start_at_login_not_now","kind":"needs_you"}`,
	} {
		if status, _ := m.post("/settings/prepare", body, "form-session-1"); status != http.StatusBadRequest {
			t.Fatalf("prepare %s = %d, want 400", body, status)
		}
	}

	status, prep := m.post("/settings/prepare", `{"action":"set_menu_start_at_login","enabled":true}`, "form-session-1")
	if status != http.StatusOK || prep.Preview == nil {
		t.Fatalf("prepare = %d %+v", status, prep)
	}
	c.SetMenuLogin("off")
	status, stale := m.post("/settings/confirm", `{"action":"set_menu_start_at_login"}`, prep.Preview.Form)
	if status != http.StatusOK || stale.Result == nil || stale.Result.Outcome != "review_again" {
		t.Fatalf("confirm after a change = %d %+v", status, stale)
	}
	if got := m.settings().MenuLogin; got == nil || got.StartAtLogin {
		t.Fatalf("a stale review changed the setting: %+v", got)
	}

	c.SetMenuLogin("unreadable")
	if got := m.settings().MenuLogin; got == nil || got.Problem == "" || got.StartAtLogin {
		t.Fatalf("unreadable menuLogin = %+v", got)
	}
	status, reply := m.post("/settings/prepare", `{"action":"set_menu_start_at_login","enabled":true}`, "form-session-1")
	if status != http.StatusOK || reply.Result == nil || reply.Result.Outcome != "refused" {
		t.Fatalf("prepare with an unreadable setting = %d %+v", status, reply)
	}

	c.SetMenuLogin("unasked")
	c.SetPerson(false)
	if status, _ := m.post("/settings/prepare", `{"action":"set_menu_start_at_login","enabled":true}`, "form-session-1"); status != http.StatusForbidden {
		t.Fatalf("prepare from an agent's session = %d, want 403", status)
	}
	c.SetPerson(true)
	c.SetChanges("remote")
	if status, _ := m.post("/settings/prepare", `{"action":"answer_menu_start_at_login_not_now"}`, "form-session-1"); status != http.StatusForbidden {
		t.Fatalf("prepare from a remote session = %d, want 403", status)
	}
}
