//go:build !windows

package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender/internal/control"
	"github.com/looptender/looptender/internal/state"
)

func TestServeStudioForStudio(t *testing.T) {
	addr := os.Getenv("SERVE_STUDIO")
	if addr == "" {
		t.Skip()
	}
	x := newAsLimitWorld(t)
	dir := x.held.StateDir
	fresh := func() {
		x.reader.forget()
		x.h.studio.mu.Lock()
		defer x.h.studio.mu.Unlock()
		clear(x.h.studio.cache)
	}
	stop := make(chan struct{})
	act := map[string]func(){
		"ask": func() {
			setControl(t, dir, func(c *control.File) { c.Enabled, c.Stop, c.Paused = true, false, false })
			_ = os.RemoveAll(filepath.Join(dir, state.LimitAnswerName))
			askUnknownError(t, dir, "")
		},
		"replace":     func() { askUnknownError(t, dir, "") },
		"close":       func() { setControl(t, dir, func(c *control.File) { c.Question = nil }) },
		"not-offered": func() { askUnknownError(t, dir, "as_limit") },
		"stopped":     func() { setControl(t, dir, func(c *control.File) { c.Stop = true }) },
		"paused":      func() { setControl(t, dir, func(c *control.File) { c.Paused = true }) },
		"off":         func() { setControl(t, dir, func(c *control.File) { c.Enabled = false }) },
		"unsaved": func() {
			if err := os.MkdirAll(filepath.Join(dir, state.LimitAnswerName, "example"), 0o700); err != nil {
				t.Error(err)
			}
		},
		"window-reset": func() {
			setControl(t, dir, func(c *control.File) {
				for i := range c.Question.Evidence {
					if c.Question.Evidence[i].Key == "usage_resets_at" {
						c.Question.Evidence[i].Value = "2020-01-01T00:00:00Z"
					}
				}
			})
		},
		"stop": func() { close(stop) },
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	s := &httptest.Server{Listener: l, Config: &http.Server{Handler: http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if name, ok := strings.CutPrefix(r.URL.Path, "/act/"); ok {
			if act[name] == nil {
				http.NotFound(rw, r)
				return
			}
			act[name]()
			fresh()
			return
		}
		switch r.URL.Path {
		case "/":
			return
		case "/where":
			fmt.Fprintf(rw, "%s %s", x.h.state.pagePath(), dockKey(x.held.ID))
			return
		case "/answer":
			a, err := state.LoadLimitAnswer(dir)
			c := loadControl(t, dir)
			fmt.Fprintf(rw, "answered=%v waiting=%v err=%v", a != nil, c.AwaitingUser, err)
			return
		}
		session := x.person
		if c, err := r.Cookie("not-a-person"); err == nil && c.Value == "true" {
			session = x.agent
		}
		r.Host = "127.0.0.1:54329"
		r.Header.Del("Cookie")
		r.AddCookie(&http.Cookie{Name: panelCookieName, Value: session})
		if r.Method == http.MethodPost {
			r.Header.Set("Origin", "http://127.0.0.1:54329")
		}
		x.h.ServeHTTP(rw, r)
		if r.Method == http.MethodPost {
			fresh()
		}
	})}}
	s.Start()
	defer s.Close()
	select {
	case <-stop:
	case <-time.After(25 * time.Minute):
	}
}
