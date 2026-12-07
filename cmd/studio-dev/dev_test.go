package main

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/test/fixturecore"
)

func TestChangedFiles(t *testing.T) {
	t0 := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	before := map[string]stamp{"a": {t0, 1}, "b": {t0, 1}, "c": {t0, 1}}
	after := map[string]stamp{"a": {t0, 1}, "b": {t0.Add(time.Second), 1}, "d": {t0, 1}}
	got := strings.Join(changedFiles(before, after), ",")
	if got != "b,c,d" {
		t.Errorf("changed = %q, want b,c,d", got)
	}
	if changedFiles(before, before) != nil {
		t.Error("no change reported as a change")
	}
}

func TestWatcherNotifiesSubscribersOfEdits(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "studio.css")
	if err := os.WriteFile(file, []byte("a{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := newWatcher(time.Hour, dir)
	changes, done := w.subscribe()
	defer done()
	if w.poll() != nil {
		t.Fatal("change reported before any edit")
	}
	if err := os.WriteFile(file, []byte("a{color:red}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := w.poll(); len(got) != 1 || got[0] != file {
		t.Fatalf("poll = %v", got)
	}
	select {
	case got := <-changes:
		if got[0] != file {
			t.Errorf("subscriber got %v", got)
		}
	default:
		t.Error("subscriber was not told")
	}
}

func handlerWith(contentType string, status int, body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
}

func TestWithReloadInjectsOnlyIntoPages(t *testing.T) {
	cases := []struct {
		name, contentType, body string
		status                  int
		want, notWant           string
	}{
		{"page", "text/html; charset=utf-8", "<body><p>x</p></body>", 200, reloadTag + "\n</body>", ""},
		{"fragment", "text/html; charset=utf-8", "<p>x</p>", 200, "<p>x</p>", reloadTag},
		{"json", "application/json", `{"a":1}`, 200, `{"a":1}`, reloadTag},
		{"template error", "text/plain; charset=utf-8", "template: <bad>", 500, "<pre>template: &lt;bad&gt;</pre>" + reloadTag, "<bad>"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			withReload(handlerWith(tc.contentType, tc.status, tc.body)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			body := rec.Body.String()
			if rec.Code != tc.status || !strings.Contains(body, tc.want) || (tc.notWant != "" && strings.Contains(body, tc.notWant)) {
				t.Errorf("got %d %q", rec.Code, body)
			}
			if rec.Header().Get("Content-Length") != strconv.Itoa(len(body)) {
				t.Errorf("content length %q for %d bytes", rec.Header().Get("Content-Length"), len(body))
			}
		})
	}
}

func TestWithoutDevThePageHasNoReloadScript(t *testing.T) {
	h := routes(fixturecore.New(nil), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, studioPath+"/", nil))
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "reload.js") {
		t.Errorf("page %d; reload script present without -dev", rec.Code)
	}
	for _, path := range []string{"/dev/reload.js", "/dev/events"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d without -dev, want 404", path, rec.Code)
		}
	}
}

func TestDevModeServesTheWorkingTreeAndReloads(t *testing.T) {
	files, roots, err := devFiles("../../studio")
	if err != nil {
		t.Fatal(err)
	}
	live := &liveReload{files: files, watcher: newWatcher(time.Hour, roots...)}
	srv := httptest.NewServer(routes(fixturecore.New(nil), live))
	defer srv.Close()

	resp, err := http.Get(srv.URL + studioPath + "/")
	if err != nil {
		t.Fatal(err)
	}
	page := new(strings.Builder)
	_, _ = bufio.NewReader(resp.Body).WriteTo(page)
	resp.Body.Close()
	if !strings.Contains(page.String(), reloadTag) {
		t.Error("dev page lacks the reload script")
	}

	resp, err = http.Get(srv.URL + "/dev/reload.js")
	if err != nil || resp.StatusCode != http.StatusOK || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("reload.js: %v %v", err, resp)
	}
	resp.Body.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/dev/events", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	waitFor := func(prefix string) string {
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				t.Fatalf("stream ended before %q: %v", prefix, err)
			}
			if strings.HasPrefix(line, prefix) {
				return line
			}
		}
	}
	waitFor("event: ready")
	live.watcher.mu.Lock()
	for path := range live.watcher.files {
		live.watcher.files[path] = stamp{}
		break
	}
	live.watcher.mu.Unlock()
	live.watcher.poll()
	waitFor("event: reload")
}

func TestDevFilesNeedTheRepositoryRoot(t *testing.T) {
	if _, _, err := devFiles(t.TempDir()); err == nil || !strings.Contains(err.Error(), "repository root") {
		t.Errorf("err = %v", err)
	}
}

func TestRunListensOnLoopbackOnly(t *testing.T) {
	if err := run("0.0.0.0:0", 0, false); err == nil || !strings.Contains(err.Error(), "loopback") {
		t.Errorf("err = %v", err)
	}
}
