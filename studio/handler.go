package studio

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
	"strings"
	"time"
)

//go:embed templates/*.html assets
var embedded embed.FS

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

type Option func(*handler)

func WithClock(now func() time.Time) Option {
	return func(h *handler) { h.now = now }
}

func WithRefresh(every time.Duration) Option {
	return func(h *handler) { h.refresh = every }
}

func WithLiveFiles(files fs.FS) Option {
	return func(h *handler) {
		h.files = files
		h.live = true
	}
}

func parseTemplates(files fs.FS) (*template.Template, error) {
	return template.New("").Funcs(template.FuncMap{"dict": dict}).ParseFS(files, "templates/*.html")
}

type handler struct {
	backend   Backend
	now       func() time.Time
	refresh   time.Duration
	keepAlive time.Duration
	files     fs.FS
	live      bool
	tmpl      *template.Template
	assets    http.Handler
}

func New(b Backend, opts ...Option) http.Handler {
	h := &handler{
		backend:   b,
		now:       time.Now,
		refresh:   15 * time.Second,
		keepAlive: 25 * time.Second,
		files:     embedded,
	}
	for _, o := range opts {
		o(h)
	}
	if !h.live {
		h.tmpl = template.Must(parseTemplates(h.files))
	}
	sub, err := fs.Sub(h.files, "assets")
	if err != nil {
		panic(err)
	}
	h.assets = http.StripPrefix("/assets/", http.FileServer(http.FS(sub)))
	return h
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	setSecurityHeaders(w.Header())
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Studio only reads; changes go to the core API.", http.StatusMethodNotAllowed)
		return
	}
	switch path := r.URL.Path; {
	case path == "":
		w.Header().Set("Location", "studio/")
		w.WriteHeader(http.StatusFound)
	case path == "/":
		h.page(w, r)
	case path == "/board":
		h.board(w, r)
	case path == "/events":
		h.events(w, r)
	case strings.HasPrefix(path, "/assets/"):
		w.Header().Set("Cache-Control", "no-cache")
		h.assets.ServeHTTP(w, r)
	default:
		http.NotFound(w, r)
	}
}

func dict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, fmt.Errorf("dict needs key and value pairs")
	}
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict key %v is not a string", pairs[i])
		}
		m[key] = pairs[i+1]
	}
	return m, nil
}

func setSecurityHeaders(hd http.Header) {
	hd.Set("Content-Security-Policy", contentSecurityPolicy)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("X-Frame-Options", "DENY")
	hd.Set("Referrer-Policy", "no-referrer")
	hd.Set("Cache-Control", "no-store")
}

func (h *handler) read(ctx context.Context) (Snapshot, error) {
	raw, err := h.backend.Snapshot(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	return decodeSnapshot(raw)
}

func decodeSnapshot(raw json.RawMessage) (Snapshot, error) {
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("snapshot: %w", err)
	}
	if snap.SchemaVersion != SchemaVersion {
		return Snapshot{}, fmt.Errorf("snapshot schema %d; this Studio reads %d", snap.SchemaVersion, SchemaVersion)
	}
	return snap, nil
}

func (h *handler) boardFor(snap Snapshot, err error) Board {
	if err != nil {
		return Board{Error: err.Error()}
	}
	return buildBoard(snap, h.now())
}

func (h *handler) render(name string, b Board) ([]byte, error) {
	tmpl := h.tmpl
	if h.live {
		parsed, err := parseTemplates(h.files)
		if err != nil {
			return nil, err
		}
		tmpl = parsed
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, name, b); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (h *handler) page(w http.ResponseWriter, r *http.Request) {
	snap, err := h.read(r.Context())
	h.write(w, "page", h.boardFor(snap, err))
}

func (h *handler) board(w http.ResponseWriter, r *http.Request) {
	snap, err := h.read(r.Context())
	h.write(w, "board", h.boardFor(snap, err))
}

func (h *handler) write(w http.ResponseWriter, name string, b Board) {
	out, err := h.render(name, b)
	if err != nil {
		message := "Studio could not draw the page."
		if h.live {
			message += "\n" + err.Error()
		}
		http.Error(w, message, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(out)
}

func (h *handler) events(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming is not supported here.", http.StatusInternalServerError)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
	ctx := r.Context()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func(snap Snapshot, err error) bool {
		out, rerr := h.render("board", h.boardFor(snap, err))
		if rerr != nil {
			return false
		}
		if _, werr := w.Write(sseFrame("board", out)); werr != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	_, _ = fmt.Fprint(w, "retry: 5000\n\n")
	snap, err := h.read(ctx)
	if !send(snap, err) || err != nil {
		return
	}
	updates, err := h.backend.Subscribe(ctx)
	if err != nil {
		send(Snapshot{}, err)
		return
	}
	refresh := time.NewTicker(h.refresh)
	defer refresh.Stop()
	keepAlive := time.NewTicker(h.keepAlive)
	defer keepAlive.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case raw, open := <-updates:
			if !open {
				return
			}
			next, derr := decodeSnapshot(raw)
			if derr == nil {
				snap = next
			}
			if !send(snap, derr) {
				return
			}
		case <-refresh.C:
			if !send(snap, nil) {
				return
			}
		case <-keepAlive.C:
			if _, werr := fmt.Fprint(w, ": keep-alive\n\n"); werr != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func sseFrame(event string, data []byte) []byte {
	var buf bytes.Buffer
	buf.WriteString("event: " + event + "\n")
	for _, line := range bytes.Split(bytes.TrimRight(data, "\n"), []byte("\n")) {
		buf.WriteString("data: ")
		buf.Write(line)
		buf.WriteByte('\n')
	}
	buf.WriteByte('\n')
	return buf.Bytes()
}
