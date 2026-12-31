package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender/internal/accounts"
	"github.com/looptender/looptender/internal/state"
)

var serveAskForStudio func(*testing.T) http.HandlerFunc

func TestServeLimitsForStudio(t *testing.T) {
	addr := os.Getenv("SERVE_LIMITS")
	if addr == "" {
		t.Skip()
	}
	var w *limitsTestWorld
	var c *panelChanges
	var asking http.HandlerFunc
	build := func(which string) {
		w = newLimitsTestWorld(t, limitsTestDefault)
		w.standInPermission(t, limitsPermissionFull)
		if which == "two-permissions" {
			limitsReadPermission = func(_, thread string) string {
				return map[bool]string{true: limitsPermissionEdit, false: limitsPermissionFull}[strings.Contains(thread, "api")]
			}
		}
		_ = accounts.Update(filepath.Join(w.root, "accounts"), func(f *accounts.File) error {
			f.Entries = append(f.Entries, accounts.NewEntry(*f, accounts.Entry{Label: "claude-b", Provider: "claude-code", Mode: "explicit_directory", Directory: w.acctDir, CLI: w.cli, Workdir: w.root}, "", w.now, nil))
			return nil
		})
		follows := "  routes: standard\n  routes_allow:\n    - new_conversation\n"
		w.add(t, limitsTestLoop{name: "example-atlas", control: limitsOn()})
		w.add(t, limitsTestLoop{name: "example-api", routes: follows, control: limitsOn(), health: w.passed("claude-medium", "codex-new")})
		st := state.File{}
		if which == "refused" {
			st = state.File{ActiveTarget: "claude-medium"}
		}
		w.add(t, limitsTestLoop{name: "example-site", routes: follows, control: limitsOn(), state: st, health: w.passed("claude-medium")})
		w.add(t, limitsTestLoop{name: "example-own", own: limitsTestOwn, control: limitsOn()})
		w.add(t, limitsTestLoop{name: "example-cedar", agent: limitsTestClaudeHeadless, own: limitsTestHeadlessSteps, control: limitsOn()})
		w.add(t, limitsTestLoop{name: "example-watched", agent: limitsTestWatched, control: limitsOn()})
		off := limitsOn()
		off.Enabled = false
		w.add(t, limitsTestLoop{name: "example-off", control: off})
		var err error
		if c, err = newPanelChanges(context.Background(), w.registry, nil, w.now, limitsClock); err != nil {
			t.Fatal(err)
		}
		c.caller, c.supervised, c.personSession = "", false, func(string) bool { return true }
		c.now = func() time.Time { return w.now }
	}
	build("")
	bbModels, codexModels := limitsBBModels, limitsCodexModels
	stop := make(chan struct{})
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	s := &httptest.Server{Listener: l, Config: &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		switch {
		case p == "world":
			limitsBBModels, limitsCodexModels = bbModels, codexModels
			build(r.URL.Query().Get("value"))
		case p == "ask-world":
			if serveAskForStudio == nil {
				http.Error(rw, "this core has no fallback setup in Ask", http.StatusNotFound)
				return
			}
			asking = serveAskForStudio(t)
		case strings.HasPrefix(p, "ask"):
			asking(rw, r)
		case p == "stop":
			close(stop)
		case p == studioLimitsSetupPath:
			c.serveLimitsSetupRead(rw, r, "example-session")
		case p == studioLimitsPrefix+"plan":
			_ = json.NewEncoder(rw).Encode(w.plan(t, r.URL.Query().Get("identifiers") == "1", ""))
		default:
			raw, _ := io.ReadAll(r.Body)
			q := httptest.NewRequest(r.Method, r.URL.Path, bytes.NewReader(raw))
			q.Header.Set(panelFormHeader, c.prepareValue("example-session"))
			rec := httptest.NewRecorder()
			c.serveStudioLimits(rec, q, p, "example-session")
			for k, v := range rec.Header() {
				rw.Header()[k] = v
			}
			rw.WriteHeader(rec.Code)
			_, _ = rw.Write(rec.Body.Bytes())
		}
	})}}
	s.Start()
	defer s.Close()
	select {
	case <-stop:
	case <-time.After(25 * time.Minute):
	}
}
