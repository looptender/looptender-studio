package studio_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestPageShowsTheFixtureFleet(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	rec := get(t, h, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{"example-site", "Resume…", "claude-a", "9%/h", "grok-a", "no reading", "Inactive 1 · archived 1"} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("content security policy %q", csp)
	}
}

func TestPageHasNoInlineScriptOrStyle(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/").Body.String()
	if strings.Contains(body, "style=") || strings.Contains(body, "<style") {
		t.Error("inline style would be blocked by the content security policy")
	}
	for _, tag := range strings.Split(body, "<script")[1:] {
		if !strings.Contains(strings.SplitN(tag, ">", 2)[0], "src=") {
			t.Error("inline script would be blocked by the content security policy")
		}
	}
}

func TestStudioServesNothingThatChanges(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		for _, path := range []string{"/", "/board", "/events", "/loops/k-site/confirm", "/api/v2/loops/k-site/confirm"} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(`{"action":"resume"}`)))
			if rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s = %d, want 405", method, path, rec.Code)
			}
		}
	}
}

func TestMountWithoutTrailingSlashRedirectsRelatively(t *testing.T) {
	rec := get(t, studio.New(fixturecore.New(nil)), "/")
	if rec.Code != http.StatusOK {
		t.Fatal(rec.Code)
	}
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/s/x/studio", nil)
	http.StripPrefix("/s/x/studio", studio.New(fixturecore.New(nil))).ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "studio/" {
		t.Errorf("got %d to %q, want 302 to studio/", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAssetsAreEmbedded(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	for path, kind := range map[string]string{"/assets/studio.css": "text/css", "/assets/tokens.css": "text/css", "/assets/studio.js": "javascript"} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), kind) {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	if rec := get(t, h, "/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset = %d", rec.Code)
	}
}

type brokenBackend struct {
	studio.Backend
	snapshot json.RawMessage
	err      error
}

func (b brokenBackend) Snapshot(context.Context) (json.RawMessage, error) { return b.snapshot, b.err }

func TestUnreadableCoreShowsAnErrorLine(t *testing.T) {
	cases := map[string]brokenBackend{
		"core error":   {err: errors.New("core is not running")},
		"other schema": {snapshot: json.RawMessage(`{"schemaVersion":2}`)},
		"not json":     {snapshot: json.RawMessage(`<html>`)},
	}
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			rec := get(t, studio.New(b), "/")
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `role="alert"`) {
				t.Errorf("status %d; want the page with an alert line", rec.Code)
			}
		})
	}
}

func readBoard(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	var data strings.Builder
	inBoard := false
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("stream ended: %v", err)
		}
		line = strings.TrimRight(line, "\n")
		switch {
		case line == "event: board":
			inBoard = true
		case inBoard && strings.HasPrefix(line, "data: "):
			data.WriteString(strings.TrimPrefix(line, "data: ") + "\n")
		case inBoard && line == "":
			return data.String()
		}
	}
}

func TestEventsSendTheBoardThenEachChange(t *testing.T) {
	core := fixturecore.New(nil)
	srv := httptest.NewServer(studio.New(core))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	r := bufio.NewReader(resp.Body)
	first := readBoard(t, r)
	if !strings.Contains(first, `data-key="k-site"`) {
		t.Fatal("first board lacks the waiting loop")
	}

	info, _ := core.Info(ctx, "")
	var i studio.Info
	_ = json.Unmarshal(info, &i)
	raw, err := core.Prepare(ctx, "", "k-site", json.RawMessage(`{"action":"resume"}`), i.Form)
	if err != nil {
		t.Fatal(err)
	}
	var prepared studio.ChangeReply
	_ = json.Unmarshal(raw, &prepared)
	if _, err := core.Confirm(ctx, "", "k-site", json.RawMessage(`{"action":"resume"}`), prepared.Preview.Form); err != nil {
		t.Fatal(err)
	}

	next := readBoard(t, r)
	if strings.Contains(next, `class="need" data-key="k-site"`) {
		t.Error("the board after the change still lists the resumed loop as needing you")
	}
	cancel()
	_, _ = io.Copy(io.Discard, r)
}

func diskFiles(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	for _, dir := range []string{"templates", "assets"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			data, err := os.ReadFile(dir + "/" + e.Name())
			if err != nil {
				t.Fatal(err)
			}
			files[dir+"/"+e.Name()] = &fstest.MapFile{Data: data}
		}
	}
	return files
}

func TestLiveFilesAreReadOnEveryRequest(t *testing.T) {
	files := diskFiles(t)
	h := studio.New(fixturecore.New(nil), studio.WithLiveFiles(files))
	if body := get(t, h, "/").Body.String(); strings.Contains(body, "edited-heading") {
		t.Fatal("marker present before the edit")
	}
	page := files["templates/page.html"]
	page.Data = []byte(strings.Replace(string(page.Data), "<main", `<p id="edited-heading">x</p><main`, 1))
	if body := get(t, h, "/").Body.String(); !strings.Contains(body, "edited-heading") {
		t.Error("an edited template was not used on the next request")
	}
	files["assets/studio.css"].Data = []byte("body{color:red}")
	if body := get(t, h, "/assets/studio.css").Body.String(); body != "body{color:red}" {
		t.Errorf("asset = %q, want the edited file", body)
	}
}

func TestLiveFilesShowATemplateError(t *testing.T) {
	files := diskFiles(t)
	files["templates/board.html"].Data = []byte(`{{define "board"}}{{.Missing`)
	rec := get(t, studio.New(fixturecore.New(nil), studio.WithLiveFiles(files)), "/")
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "board.html") {
		t.Errorf("got %d %q; want a 500 naming the broken template", rec.Code, rec.Body.String())
	}
}

func TestEmbeddedErrorsStayGeneric(t *testing.T) {
	rec := get(t, studio.New(brokenBackend{snapshot: json.RawMessage(`{"schemaVersion":1}`)}), "/")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "template:") {
		t.Errorf("embedded handler leaked template detail: %d", rec.Code)
	}
}
