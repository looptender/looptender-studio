package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/looptender/looptender/internal/ask"
)

func init() {
	serveAskForStudio = func(t *testing.T) http.HandlerFunc {
		w := newLimitsAskWorld(t, "bb", "claude", "codex")
		cfg, err := w.svc.Config()
		if err != nil {
			t.Fatal(err)
		}
		cfg.Routes = append(cfg.Routes, ask.Route{Account: "acct-example", Model: "claude-sonnet-5-5", Effort: "low"})
		if err := w.svc.SetConfig(cfg); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"example-api", "example-docs", "example-site"} {
			w.add(t, limitsTestLoop{name: name, control: limitsOn()})
		}
		return func(rw http.ResponseWriter, r *http.Request) {
			tail := strings.Trim(strings.TrimPrefix(r.URL.Path, "/ask"), "/")
			rw.Header().Set("Content-Type", "application/json")
			switch {
			case tail == "form":
				raw, _ := io.ReadAll(r.Body)
				w.stub.text = fmt.Sprintf(`{"parts":[{"t":"Set."}],"cites":[],"setup":%s}`, raw)
			case tail == "" && r.Method == http.MethodPost:
				var req studioAskRequest
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					http.Error(rw, err.Error(), http.StatusBadRequest)
					return
				}
				conv, ex, err := w.svc.AskTicked(req.Question, req.Conversation, req.Larger, req.Ticked)
				if err != nil {
					studioAskError(rw, studioAskStatus(err), err.Error())
					return
				}
				w.svc.Wait(conv)
				_ = json.NewEncoder(rw).Encode(map[string]string{"conversation": conv, "exchange": ex})
			default:
				c, err := w.svc.Conversation(tail)
				if err != nil {
					studioAskError(rw, http.StatusNotFound, err.Error())
					return
				}
				_ = json.NewEncoder(rw).Encode(c)
			}
		}
	}
}
