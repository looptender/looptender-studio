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

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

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
	return template.New("").Funcs(template.FuncMap{"dict": dict, "dotparts": dotParts, "about": about, "quietNote": quietNote}).ParseFS(files, "templates/*.html")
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
	kept      keptReads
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
	case views[path] != "":
		h.page(w, r, views[path])
	case path == "/board":
		h.board(w, r)
	case path == "/memory/record":
		h.memoryRecord(w, r)
	case path == "/events":
		h.events(w, r)
	case path == "/loops":
		h.loops(w, r)
	case iconFile(path) != "":
		h.icon(w, r, iconFile(path))
	case strings.HasPrefix(path, "/assets/"):
		w.Header().Set("Cache-Control", "no-cache")
		h.assets.ServeHTTP(w, r)
	default:
		http.NotFound(w, r)
	}
}

var iconTypes = map[string]string{"favicon.svg": "image/svg+xml", "favicon.ico": "image/x-icon", "apple-touch-icon.png": "image/png"}

const iconCacheControl = "public, max-age=86400"

func iconFile(path string) string {
	if path == "/favicon.ico" {
		return "favicon.ico"
	}
	if name, ok := strings.CutPrefix(path, "/assets/"); ok && iconTypes[name] != "" {
		return name
	}
	return ""
}

func (h *handler) icon(w http.ResponseWriter, r *http.Request, name string) {
	body, err := fs.ReadFile(h.files, "assets/"+name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", iconTypes[name])
	w.Header().Set("Cache-Control", iconCacheControl)
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(body))
}

var views = map[string]string{"/": "overview", "/work": "work", "/accounts": "accounts", "/routes": "routes", "/memory": "memory", "/skills": "skills", "/schedules": "schedules", "/settings": "settings"}

var titles = map[string]string{"overview": "Overview", "work": "Work", "accounts": "Accounts", "routes": "Routes", "memory": "Memory", "skills": "Skills", "schedules": "Schedules", "settings": "Settings"}

type Page struct {
	View       string
	Title      string
	Live       bool
	Board      Board
	Memory     *MemoryView
	Work       *WorkView
	Skills     *SkillsView
	Schedules  *SchedulesView
	Settings   *SettingsView
	Routes     *RoutesView
	NeedsYou   int
	NeedsHref  string
	WorkBadge  int
	DueNow     int
	DueUnknown bool
	Notices    *NoticesView
}

type pageRequest struct {
	view     string
	loop     string
	account  string
	memory   memoryQuery
	work     workQuery
	skills   skillsQuery
	metaOnly bool
}

func requestFor(view string, r *http.Request) pageRequest {
	if titles[view] == "" {
		view = "overview"
	}
	q := r.URL.Query()
	req := pageRequest{view: view}
	if view == "overview" {
		req.loop = q.Get("loop")
	}
	if view == "accounts" {
		req.account = q.Get("account")
	}
	if view == "memory" {
		req.memory = parseMemoryQuery(q)
	}
	if view == "work" {
		req.work = parseWorkQuery(q)
	}
	if view == "skills" {
		req.skills = parseSkillsQuery(q)
	}
	return req
}

func about(subject, of any) string {
	sub := strings.ToLower(fmt.Sprint(subject))
	name := ""
	if of != nil {
		name = fmt.Sprint(of)
	}
	if name == "" {
		return sub
	}
	return sub + " for " + name
}

func quietNote(after string) string {
	if after == "" {
		return ""
	}
	return " Dimmed: nothing for " + after + ", or never active and not live."
}

func dotParts(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, " · ")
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
	if snap.SchemaVersion < OldestSchemaVersion || snap.SchemaVersion > SchemaVersion {
		return Snapshot{}, fmt.Errorf("snapshot schema %d; this Studio reads %d to %d", snap.SchemaVersion, OldestSchemaVersion, SchemaVersion)
	}
	snap.Device = ""
	titleLoops(snap.Loops)
	return snap, nil
}

func (h *handler) build(ctx context.Context, req pageRequest, snap Snapshot, err error) Page {
	p := Page{View: req.view, Title: titles[req.view], Live: req.view != "memory" && req.view != "skills" && req.view != "schedules" && req.view != "settings" && req.view != "routes"}
	if err != nil {
		p.Board = Board{Error: err.Error()}
	} else {
		p.Board = buildBoard(snap, h.now(), req.loop)
		p.Board.selectAccount(req.account)
	}
	if req.view == "overview" && p.Board.Selected != nil && err == nil {
		for _, l := range snap.Loops {
			if l.Key == p.Board.Selected.Key {
				attachSession(ctx, h.backend, p.Board.Selected, l)
			}
		}
	}
	if err == nil {
		p.Notices = buildNotices(snap)
		p.NeedsYou = needsYouCount(snap)
		p.NeedsHref = "#h-loops"
		if snap.Work != nil {
			p.NeedsHref = "work?filter=needs"
			p.WorkBadge = p.NeedsYou
		}
	}
	if req.view == "work" {
		p.Work = buildWork(ctx, h.backend, snap, err, req.work, keptReader{kept: &h.kept, now: h.now()})
	}
	if req.view == "skills" && !req.metaOnly {
		p.Skills = buildSkills(ctx, h.backend, req.skills)
	}
	if req.view == "schedules" && !req.metaOnly {
		p.Schedules = buildSchedules(ctx, h.backend, keptReader{kept: &h.kept, now: h.now()})
	}
	if req.view == "settings" && !req.metaOnly {
		p.Settings = buildSettings(ctx, h.backend, snap)
	}
	if req.view == "routes" && !req.metaOnly {
		p.Routes = buildRoutes(ctx, h.backend, snap.Loops, keptReader{kept: &h.kept, now: h.now()})
	}
	if req.view == "memory" && !req.metaOnly {
		p.Memory = buildMemory(ctx, h.backend, req.memory, h.now(), &h.kept)
		p.DueNow, p.DueUnknown = p.Memory.DueNow(), p.Memory.DueUnknown
	}
	if p.Memory == nil || p.Memory.Shared != nil || p.Memory.NoStore != "" {
		p.DueNow, p.DueUnknown = dueCount(ctx, h.backend)
	}
	return p
}

func (h *handler) render(name string, b Page) ([]byte, error) {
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

func (h *handler) page(w http.ResponseWriter, r *http.Request, view string) {
	snap, err := h.read(r.Context())
	h.write(w, "page", h.build(r.Context(), requestFor(view, r), snap, err))
}

func (h *handler) board(w http.ResponseWriter, r *http.Request) {
	snap, err := h.read(r.Context())
	h.write(w, "live", h.build(r.Context(), requestFor(r.URL.Query().Get("view"), r), snap, err))
}

func (h *handler) memoryRecord(w http.ResponseWriter, r *http.Request) {
	p := Page{
		View:   "memory",
		Title:  titles["memory"],
		Memory: buildMemoryRecord(r.Context(), h.backend, parseMemoryQuery(r.URL.Query()), &h.kept),
	}
	h.write(w, "memory-record", p)
}

func (h *handler) write(w http.ResponseWriter, name string, p Page) {
	out, err := h.render(name, p)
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

func (h *handler) loops(w http.ResponseWriter, r *http.Request) {
	snap, err := h.read(r.Context())
	if err != nil {
		http.Error(w, "Studio could not read the loops.", http.StatusBadGateway)
		return
	}
	out, err := json.Marshal(loopDirectory(snap.Loops))
	if err != nil {
		http.Error(w, "Studio could not list the loops.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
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
	req := requestFor(r.URL.Query().Get("view"), r)
	req.metaOnly = true
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	send := func(snap Snapshot, err error) bool {
		p := h.build(ctx, req, snap, err)
		out, rerr := h.render("live", p)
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
	updates, subErr := h.backend.Subscribe(ctx)
	snap, err := h.read(ctx)
	if !send(snap, err) || err != nil {
		return
	}
	if subErr != nil {
		send(Snapshot{}, subErr)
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
