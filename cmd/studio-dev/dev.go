package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"html"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed reload.js
var reloadScript []byte

const reloadTag = `<script src="/dev/reload.js" defer></script>`

type stamp struct {
	modTime time.Time
	size    int64
}

type watcher struct {
	roots    []string
	interval time.Duration
	boot     string
	mu       sync.Mutex
	files    map[string]stamp
	subs     map[chan []string]struct{}
}

func newWatcher(interval time.Duration, roots ...string) *watcher {
	w := &watcher{
		roots:    roots,
		interval: interval,
		boot:     strconv.FormatInt(time.Now().UnixNano(), 36),
		subs:     map[chan []string]struct{}{},
	}
	w.files = w.scan()
	return w
}

func (w *watcher) scan() map[string]stamp {
	files := map[string]stamp{}
	for _, root := range w.roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			files[path] = stamp{modTime: info.ModTime(), size: info.Size()}
			return nil
		})
	}
	return files
}

func changedFiles(before, after map[string]stamp) []string {
	var changed []string
	for path, s := range after {
		if old, ok := before[path]; !ok || old != s {
			changed = append(changed, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			changed = append(changed, path)
		}
	}
	sort.Strings(changed)
	return changed
}

func (w *watcher) poll() []string {
	next := w.scan()
	w.mu.Lock()
	defer w.mu.Unlock()
	changed := changedFiles(w.files, next)
	w.files = next
	if len(changed) == 0 {
		return nil
	}
	for ch := range w.subs {
		select {
		case ch <- changed:
		default:
		}
	}
	return changed
}

func (w *watcher) run(ctx context.Context) {
	tick := time.NewTicker(w.interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if changed := w.poll(); changed != nil {
				log.Printf("changed: %s; reloading open pages", strings.Join(changed, ", "))
			}
		}
	}
}

func (w *watcher) subscribe() (chan []string, func()) {
	ch := make(chan []string, 1)
	w.mu.Lock()
	w.subs[ch] = struct{}{}
	w.mu.Unlock()
	return ch, func() {
		w.mu.Lock()
		delete(w.subs, ch)
		w.mu.Unlock()
	}
}

func (w *watcher) events(rw http.ResponseWriter, r *http.Request) {
	flusher, ok := rw.(http.Flusher)
	if !ok {
		http.Error(rw, "Streaming unsupported.", http.StatusInternalServerError)
		return
	}
	changes, done := w.subscribe()
	defer done()
	rw.Header().Set("Content-Type", "text/event-stream")
	rw.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(rw, "retry: 1000\n\nevent: ready\ndata: %s\n\n", w.boot)
	flusher.Flush()
	keepAlive := time.NewTicker(20 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case changed := <-changes:
			_, _ = fmt.Fprintf(rw, "event: reload\ndata: %s\n\n", strings.Join(changed, " "))
			flusher.Flush()
		case <-keepAlive.C:
			_, _ = fmt.Fprint(rw, ": keep-alive\n\n")
			flusher.Flush()
		}
	}
}

func serveReloadScript(rw http.ResponseWriter, _ *http.Request) {
	rw.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	rw.Header().Set("Cache-Control", "no-store")
	_, _ = rw.Write(reloadScript)
}

type bufferedResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) Header() http.Header { return b.header }

func (b *bufferedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *bufferedResponse) Write(p []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.body.Write(p)
}

func withReload(next http.Handler) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/events") || strings.Contains(r.URL.Path, "/assets/") {
			next.ServeHTTP(rw, r)
			return
		}
		buf := &bufferedResponse{header: http.Header{}}
		next.ServeHTTP(buf, r)
		body := buf.body.Bytes()
		contentType := buf.header.Get("Content-Type")
		switch {
		case strings.HasPrefix(contentType, "text/html") && bytes.Contains(body, []byte("</body>")):
			body = bytes.Replace(body, []byte("</body>"), []byte(reloadTag+"\n</body>"), 1)
		case buf.status >= http.StatusInternalServerError && strings.HasPrefix(contentType, "text/plain"):
			body = []byte("<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>Studio error</title></head><body><pre>" +
				html.EscapeString(string(body)) + "</pre>" + reloadTag + "</body></html>\n")
			buf.header.Set("Content-Type", "text/html; charset=utf-8")
		}
		for key, values := range buf.header {
			rw.Header()[key] = values
		}
		rw.Header().Set("Content-Length", strconv.Itoa(len(body)))
		if buf.status == 0 {
			buf.status = http.StatusOK
		}
		rw.WriteHeader(buf.status)
		_, _ = rw.Write(body)
	})
}

func devFiles(root string) (fs.FS, []string, error) {
	templates := filepath.Join(root, "templates")
	assets := filepath.Join(root, "assets")
	for _, dir := range []string{templates, assets} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return nil, nil, fmt.Errorf("-dev reads %s from the working tree; run studio-dev from the repository root", dir)
		}
	}
	return os.DirFS(root), []string{templates, assets}, nil
}
