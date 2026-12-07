package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const (
	apiPath    = "/s/dev/api/v2"
	studioPath = "/s/dev/studio"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "loopback address to listen on")
	churn := flag.Duration("churn", 0, "advance fixture usage this often (0 turns it off)")
	flag.Parse()
	if err := run(*addr, *churn); err != nil {
		fmt.Fprintln(os.Stderr, "studio-dev:", err)
		os.Exit(1)
	}
}

func run(addr string, churn time.Duration) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return errors.New("listens on a loopback address only")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	core := fixturecore.New(time.Now)
	server := &http.Server{
		Addr:              addr,
		Handler:           routes(core),
		ReadHeaderTimeout: 5 * time.Second,
	}
	if churn > 0 {
		go func() {
			tick := time.NewTicker(churn)
			defer tick.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
					core.Advance()
				}
			}
		}()
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Printf("Looptender Studio with fixtures at http://%s%s/", addr, studioPath)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func routes(core *fixturecore.Core) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(apiPath+"/", http.StripPrefix(apiPath, core.API()))
	studioHandler := http.StripPrefix(studioPath, studio.New(core))
	mux.Handle(studioPath, studioHandler)
	mux.Handle(studioPath+"/", studioHandler)
	mux.Handle("/fixture/", http.StripPrefix("/fixture", core.Controls()))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok\n"))
	})
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, studioPath+"/", http.StatusFound)
	})
	return mux
}
