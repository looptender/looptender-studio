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
	"regexp"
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
	for _, want := range []string{`Example-site<span class="visually-hidden"> ·</span> <span class="name-part">Coordinator</span>`, `href="work?filter=needs"`, "claude-a", "9%/h", "antigravity-a", "Grok Build", "No reading", "<summary>Retired 2</summary>", "near wake limit", "Ask is off", "Don't keep history"} {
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
		for _, path := range []string{"/", "/accounts", "/memory", "/board", "/events", "/loops/k-site/confirm", "/api/v2/loops/k-site/confirm"} {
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
	for path, kind := range map[string]string{"/assets/studio.css": "text/css", "/assets/tokens.css": "text/css", "/assets/nojs.css": "text/css", "/assets/studio.js": "javascript"} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), kind) {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
	if rec := get(t, h, "/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset = %d", rec.Code)
	}
}

func TestIconsAreServedWithTheirTypesAndACache(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	for path, want := range map[string]struct {
		kind  string
		magic string
	}{
		"/assets/favicon.svg":          {"image/svg+xml", "<svg"},
		"/assets/favicon.ico":          {"image/x-icon", "\x00\x00\x01\x00"},
		"/favicon.ico":                 {"image/x-icon", "\x00\x00\x01\x00"},
		"/assets/apple-touch-icon.png": {"image/png", "\x89PNG"},
	} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", path, rec.Code)
			continue
		}
		if got := rec.Header().Get("Content-Type"); got != want.kind {
			t.Errorf("%s: content type %q, want %q", path, got, want.kind)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=86400" {
			t.Errorf("%s: cache control %q", path, got)
		}
		if !strings.HasPrefix(rec.Body.String(), want.magic) {
			t.Errorf("%s: body does not start with %q", path, want.magic)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: lacks nosniff", path)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/favicon.ico", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "image/x-icon" {
		t.Errorf("HEAD /favicon.ico: %d %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	for _, path := range []string{"/favicon.svg", "/assets/favicon.gif", "/apple-touch-icon.png"} {
		if rec := get(t, h, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d, want 404", path, rec.Code)
		}
	}
}

func TestEveryPageLinksTheIcons(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	links := []string{
		`<link rel="icon" href="assets/favicon.ico" sizes="32x32">`,
		`<link rel="icon" href="assets/favicon.svg" type="image/svg+xml">`,
		`<link rel="apple-touch-icon" href="assets/apple-touch-icon.png">`,
	}
	for _, path := range []string{"/", "/work", "/accounts", "/routes", "/memory", "/skills", "/schedules", "/settings"} {
		rec := get(t, h, path)
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", path, rec.Code)
			continue
		}
		head, _, _ := strings.Cut(rec.Body.String(), "</head>")
		for _, link := range links {
			if !strings.Contains(head, link) {
				t.Errorf("%s: head lacks %s", path, link)
			}
		}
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
		"other schema": {snapshot: json.RawMessage(`{"schemaVersion":3}`)},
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
	if siteNeed.MatchString(next) {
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
	files["templates/overview.html"].Data = []byte(`{{define "overview"}}{{.Missing`)
	rec := get(t, studio.New(fixturecore.New(nil), studio.WithLiveFiles(files)), "/")
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "overview.html") {
		t.Errorf("got %d %q; want a 500 naming the broken template", rec.Code, rec.Body.String())
	}
}

func TestEmbeddedErrorsStayGeneric(t *testing.T) {
	rec := get(t, studio.New(brokenBackend{snapshot: json.RawMessage(`{"schemaVersion":1}`)}), "/")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "template:") {
		t.Errorf("embedded handler leaked template detail: %d", rec.Code)
	}
}

func TestEachSectionHasItsPage(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	cases := map[string][]string{
		"/":                    {`aria-current="page">`, "Loops and lanes", `id="ask"`, `title="Current state, not check history"`},
		"/accounts":            {"7 accounts · ", "3 live</span>", ">2 not updating</button>", ">1 can&#39;t update</button>", ">1 unknown</button>", "Looptender has not said whether usage is polled.", "antigravity-a and Grok Build report no usage reading yet."},
		"/memory":              {"private · loopback", "Re-check codex-a", "Read-only in Studio", "looptender cortex obligation resolve", "looptender cortex obligation defer", "Recent decisions", "MEMORY.md"},
		"/?loop=k-api":         {`class="loop-detail"`, "Wakes used <strong>59</strong> of 200", "it stops at the cap", `data-action="pause"`},
		"/board?view=accounts": {`id="board-meta"`, "Runs out"},
		"/skills":              {"6 skills · 3 in several folders · 1 differs · 1 broken link · 8 of 10 folders found", "3 folders · Contents differ", `<span class="nowrap">~/.claude/skills</span> <span class="nowrap">· ~/.agents/skills</span>`, "example-app/.claude/skills", "Content hash sha256:3f2a9c0d41be, from SKILL.md only.", "Your folder", "read-only"},
	}
	for path, wants := range cases {
		body := get(t, h, path).Body.String()
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s lacks %q", path, want)
			}
		}
	}
	if body := get(t, h, "/").Body.String(); strings.Contains(body, `class="loop-detail"`) || strings.Contains(body, "Sends") {
		t.Error("the overview without a selected loop shows a detail or the old sends column")
	}
}

func TestMemorySearchShowsResultsAndTheRecord(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/memory?q=route+order").Body.String()
	for _, want := range []string{"3 results for “route order”", "Route order (Nov 20)", "superseded", "sha256:4f1c…e2a9", "codex-a goes last for batch", "Superseded by", "nothing yet"} {
		if !strings.Contains(body, want) {
			t.Errorf("search page lacks %q", want)
		}
	}
	body = get(t, h, "/memory?record=route-order-2026-11-20").Body.String()
	if !strings.Contains(body, `href="memory?record=route-order-example-batch"`) {
		t.Error("a superseded record does not link to what superseded it")
	}
	body = get(t, h, "/memory?record=../secret").Body.String()
	if strings.Contains(body, "No record") || !strings.Contains(body, "pick a decision") {
		t.Error("an invalid record id must be ignored, not looked up")
	}
	body = get(t, h, "/memory?record=missing-record").Body.String()
	if !strings.Contains(body, "No record missing-record.") {
		t.Error("an unknown record must say so")
	}
}

func TestMemorySharedRulesView(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/memory").Body.String()
	for _, want := range []string{`class="mem-store mem-shared" href="memory?shared=1"`, `<span class="index-title">Shared owner rules — every project <span class="chip">Shared</span></span>`} {
		if !strings.Contains(body, want) {
			t.Errorf("memory page lacks %q", want)
		}
	}
	body = get(t, h, "/memory?shared=1").Body.String()
	for _, want := range []string{
		`aria-current="page" title="Rules for every project · read-only">Shared rules</a>`,
		"Cortex · Shared rules · 5 rules",
		"Rev 3 · 2026-12-09 · edited 26h ago",
		`<span class="rule-no">5</span>Takeover checklist`,
		`title="Receipt for the current revision">Example Project<span class="receipt-detail">rev 3 · 2026-12-09</span>`,
		`class="chip older" title="Latest receipt is for revision 2, not 3">Example Docs`,
		"Pick a rule to read it in full.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("shared view lacks %q", want)
		}
	}
	if strings.Contains(body, `role="search"`) || strings.Contains(body, `id="h-due"`) {
		t.Error("the shared view shows project search or due items")
	}
	body = get(t, h, "/memory?shared=1&rule=5").Body.String()
	for _, want := range []string{`<li class="index-item selected"><a class="index-card" href="memory?rule=5&amp;shared=1" aria-current="true">`, `<span class="chip info">rule 5</span>`, "- read this file and record a receipt;"} {
		if !strings.Contains(body, want) {
			t.Errorf("selected rule lacks %q", want)
		}
	}
	body = get(t, h, "/memory?record=takeover-reads-shared-rules").Body.String()
	if !strings.Contains(body, `<p>At takeover, read <a href="memory?shared=1">Shared rules</a> in full, then record`) || strings.Contains(body, "shared/memory/RULES.md") {
		t.Error("a record that names the shared rules file does not link to the Shared view")
	}
}

func TestMemoryWithoutAMemoryBackendSaysSo(t *testing.T) {
	b := brokenBackend{Backend: fixturecore.New(nil), snapshot: mustSnapshot(t)}
	body := get(t, studio.New(b), "/memory").Body.String()
	if !strings.Contains(body, "does not serve memory reads yet") {
		t.Error("memory page without memory reads does not say so")
	}
	if strings.Contains(body, `data-badge="due"><`) {
		t.Error("due badge shown without memory reads")
	}
}

func mustSnapshot(t *testing.T) json.RawMessage {
	t.Helper()
	raw, err := fixturecore.New(nil).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestMemoryEventsCarryOnlyTheCounts(t *testing.T) {
	srv := httptest.NewServer(studio.New(fixturecore.New(nil)))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events?view=memory", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	first := readBoard(t, bufio.NewReader(resp.Body))
	if !strings.Contains(first, `data-due="1"`) || strings.Contains(first, "Loops and lanes") || strings.Contains(first, "Re-check") {
		t.Errorf("memory stream frame = %q, want the counts only", first)
	}
}

func TestSkillsPageShowsNoPathsAndLiesInTheNav(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/skills").Body.String()
	for _, bad := range []string{"SKILL.md</", "/deploy/SKILL.md", "/work/example-app", "/archive", "Variant", " digests", ">digest", "copies differ", "· you"} {
		if strings.Contains(body, bad) {
			t.Errorf("skills page shows the path %q without identifiers", bad)
		}
	}
	order := []string{`<span class="nav-label">Overview`, `<span class="nav-label">Accounts`, `<span class="nav-label">Memory`, `<span class="nav-label">Skills`, `<span class="nav-label">Ask`}
	last := -1
	for _, label := range order {
		i := strings.Index(body, label)
		if i <= last {
			t.Fatalf("nav order: %q at %d after %d", label, i, last)
		}
		last = i
	}
	if !strings.Contains(body, `href="skills" aria-current="page"`) {
		t.Errorf("skills is not the current page")
	}
}

func TestSkillsFiltersSearchAndDetailSelection(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	differing := get(t, h, "/skills?filter=differing").Body.String()
	if !strings.Contains(differing, `data-skill="deploy"`) || strings.Contains(differing, `data-skill="changelog-entry"`) {
		t.Errorf("differing filter did not isolate differing skills")
	}
	if !strings.Contains(differing, "Contents differ · newest in ~/.claude/skills") || !strings.Contains(differing, `<span class="chip good">Newest</span>`) || !strings.Contains(differing, "Modified 2d ago") {
		t.Errorf("differing detail does not say the contents differ and which copy is newest")
	}
	multiple := get(t, h, "/skills?filter=multiple").Body.String()
	for _, want := range []string{`data-skill="deploy"`, `data-skill="review"`} {
		if !strings.Contains(multiple, want) {
			t.Errorf("multiple filter lacks %q", want)
		}
	}
	if strings.Contains(multiple, `data-skill="changelog-entry"`) {
		t.Errorf("multiple filter included single-copy skill")
	}
	searched := get(t, h, "/skills?q=changelog").Body.String()
	if !strings.Contains(searched, `data-skill="changelog-entry"`) || strings.Contains(searched, `data-skill="deploy"`) {
		t.Errorf("search query did not filter skills")
	}
	selected := get(t, h, "/skills?skill=review").Body.String()
	if !strings.Contains(selected, "Identical in 2 folders") || !strings.Contains(selected, ">Identical</button>") || !strings.Contains(selected, "sha256:b81f60c2e7a3") || strings.Contains(selected, `class="chip good">Newest`) {
		t.Errorf("selected skill detail does not say its copies are identical, with the hash only behind a button")
	}
}

func TestAccountsPageRendersRoutingOrderAndReserves(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	body := get(t, h, "/accounts").Body.String()
	for _, want := range []string{
		`role="switch"`,
		`aria-checked="false"`,
		`data-account-action="set_default_route_order"`,
		`data-account-id="acct-1"`,
		`class="drag-handle" draggable="true"`,
		`min="0" max="50" step="5" value="15"`,
		`aria-label="Personal usage reserve for claude-a"`,
		`data-account-refresh`,
		`aria-label="Refresh quota for claude-a"`,
		`data-account-action="reauth"`,
		`aria-label="Re-auth codex-a"`,
		`data-account-action="pause_usage_updates"`,
		`aria-label="Pause polling for claude-a"`,
		`aria-label="Pause polling for codex-a"`,
		`data-account-action="remove"`,
		`aria-label="Remove claude-a from catalog"`,
		`aria-label="Move claude-a up" disabled`,
		`aria-label="Move claude-d down" disabled`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("/accounts lacks %q", want)
		}
	}
	if strings.Contains(body, `aria-label="Pause polling for claude-c"`) {
		t.Errorf("/accounts must not render Pause polling for not_running account")
	}
	if strings.Contains(body, `aria-label="Pause polling for antigravity-a"`) {
		t.Errorf("/accounts must not render Pause polling for none updates account")
	}
	if strings.Contains(body, `data-account-action="refresh_quota"`) {
		t.Errorf("/accounts should not render modal refresh_quota button")
	}
	if strings.Contains(body, `aria-label="Re-auth antigravity-a"`) {
		t.Errorf("/accounts must not render Re-auth for canReauth=false account")
	}
	if strings.Contains(body, `data-account-id="acct-1" draggable="true"`) {
		t.Errorf("/accounts row must not be draggable")
	}
	prepRaw, err := core.PrepareAccount(context.Background(), "s", json.RawMessage(`{"action":"set_default_route_order","enabled":true}`), "form-session-1")
	if err != nil {
		t.Fatal(err)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(prepRaw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("prepare failed: %s %v", prepRaw, err)
	}
	if _, err := core.ConfirmAccount(context.Background(), "s", json.RawMessage(`{"action":"set_default_route_order"}`), prep.Preview.Form); err != nil {
		t.Fatal(err)
	}
	body = get(t, h, "/accounts").Body.String()
	for _, want := range []string{`aria-checked="true"`, `data-default-route-order="true"`, `>Linked<`} {
		if !strings.Contains(body, want) {
			t.Errorf("linked /accounts lacks %q", want)
		}
	}
}

func TestAccountsMarkInUseAndNext(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/accounts").Body.String()
	for _, want := range []string{`data-account-use="in_use">in use</span>`, `data-account-use="next">next</span>`, `data-provider-use="claude-code">In use: claude-a. Next in order: claude-b.`, `data-provider-use="codex" data-unknown-reasons="no_entry bb_unreachable">In use: unknown (no saved account: 2 loops; BB not read: 1 loop). Next: unknown.`, `title="no saved account (no_entry): nightly-report, usage-reader. What was observed matches no saved account. BB not read (bb_unreachable): docs-page. bb could not be run, or did not report exactly one machine, so BB&#39;s settings were not read."`, `data-provider-use="antigravity">In use: no loop runs on it. Next: unknown.</p>`} {
		if !strings.Contains(body, want) {
			t.Errorf("/accounts lacks %q", want)
		}
	}
	if strings.Count(body, `data-account-use=`) != 2 {
		t.Errorf("more than the two marked accounts carry a chip")
	}
	a, b := strings.Index(body, `data-account-id="acct-1"`), strings.Index(body, `data-account-id="acct-2"`)
	if a < 0 || b < 0 || a > b {
		t.Errorf("the person's order changed")
	}
}

func TestAccountsSubscriptionSwitchingSwitch(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	body := get(t, h, "/accounts").Body.String()
	for _, want := range []string{`data-subscription-switching="false"`, `data-account-action="set_subscription_switching" data-next="true"`, `>Switch at a limit</span>`, `Turning it on also installs the router service.`} {
		if !strings.Contains(body, want) {
			t.Errorf("/accounts lacks %q", want)
		}
	}
	if strings.Contains(body, "router service install") {
		t.Error("/accounts asks for a terminal command the switch does")
	}
	prepRaw, err := core.PrepareAccount(context.Background(), "s", json.RawMessage(`{"action":"set_subscription_switching","enabled":true}`), "form-session-1")
	if err != nil {
		t.Fatal(err)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(prepRaw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("prepare failed: %s %v", prepRaw, err)
	}
	if !strings.Contains(string(prepRaw), "First installs the router service") {
		t.Errorf("prepare does not name the service install: %s", prepRaw)
	}
	if _, err := core.ConfirmAccount(context.Background(), "s", json.RawMessage(`{"action":"set_subscription_switching"}`), prep.Preview.Form); err != nil {
		t.Fatal(err)
	}
	body = get(t, h, "/accounts").Body.String()
	for _, want := range []string{`data-subscription-switching="true"`, `data-account-action="set_subscription_switching" data-next="false"`, `Order: claude-a, claude-b.`} {
		if !strings.Contains(body, want) {
			t.Errorf("switched-on /accounts lacks %q", want)
		}
	}
}

func TestAccountsSwitchingOffersTheDefaultLoginInTheDialog(t *testing.T) {
	core := fixturecore.New(nil)
	core.SetDefaultLoginMissing(true)
	h := studio.New(core)
	body := get(t, h, "/accounts").Body.String()
	if !strings.Contains(body, "Off · 1 step left: name the default login") || strings.Contains(body, "accounts add") || strings.Contains(body, "no home to come back to") {
		t.Errorf("/accounts does not show the short step state without a terminal command")
	}
	for _, want := range []string{`id="review-remedy"`, `id="review-remedy-choices"`, `id="review-remedy-name"`, `>Name<`, `>Add to Accounts<`, `Next · Step 2 of 2`} {
		if !strings.Contains(body, want) {
			t.Errorf("/accounts lacks %q", want)
		}
	}
	ctx := context.Background()
	raw, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"set_subscription_switching","enabled":true}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), `"outcome":"needs_default_login"`) || !strings.Contains(string(raw), `"choices":[{"id":"acct-1","label":"claude-a"}`) {
		t.Fatalf("switching prepare: %s %v", raw, err)
	}
	if _, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"set_subscription_switching","enabled":true,"label":"x"}`), "form-session-1"); err == nil {
		t.Fatal("a label on another action was accepted")
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login","label":"claude-a"}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), `"outcome":"name_refused"`) {
		t.Fatalf("a taken name: %s %v", raw, err)
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login","label":"Example default"}`), "form-session-1")
	var prep studio.ChangeReply
	if err != nil || json.Unmarshal(raw, &prep) != nil || prep.Preview == nil {
		t.Fatalf("add prepare: %s %v", raw, err)
	}
	if _, err := core.ConfirmAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login"}`), prep.Preview.Form); err != nil {
		t.Fatal(err)
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"set_subscription_switching","enabled":true}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), "First installs the router service") {
		t.Fatalf("switching prepare after adding: %s %v", raw, err)
	}
}

func TestAccountsSwitchingTakesAListedAccountAsTheDefaultLogin(t *testing.T) {
	core := fixturecore.New(nil)
	core.SetDefaultLoginMissing(true)
	ctx := context.Background()
	if _, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login","label":"x","account":"acct-1"}`), "form-session-1"); err == nil {
		t.Fatal("a name and an account together were accepted")
	}
	if _, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_to_router_set","account":"acct-1"}`), "form-session-1"); err == nil {
		t.Fatal("an account on add_to_router_set was accepted")
	}
	raw, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login","account":"acct-3"}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), `"outcome":"refused"`) {
		t.Fatalf("an account that is not Claude Code: %s %v", raw, err)
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login","account":"acct-1"}`), "form-session-1")
	var prep studio.ChangeReply
	if err != nil || json.Unmarshal(raw, &prep) != nil || prep.Preview == nil || !strings.Contains(string(raw), "Adds no account") {
		t.Fatalf("mark prepare: %s %v", raw, err)
	}
	raw, err = core.ConfirmAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login"}`), prep.Preview.Form)
	if err != nil || !strings.Contains(string(raw), "claude-a is now this computer's default Claude Code login.") {
		t.Fatalf("mark confirm: %s %v", raw, err)
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_default_login","label":"Example default"}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), "no longer needs") {
		t.Fatalf("a new name after marking: %s %v", raw, err)
	}
}

func TestAccountsChangesAndClearsTheDefaultLoginMark(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	if strings.Contains(get(t, h, "/accounts").Body.String(), "data-default-login") {
		t.Fatal("a chip without a mark")
	}
	core.SetDefaultLoginMarked("acct-1")
	body := get(t, h, "/accounts").Body.String()
	for _, want := range []string{"default login · not checked", `data-account-action="set_default_login" data-account-id="acct-1"`, `data-account-action="clear_default_login" data-account-id="acct-1"`} {
		if !strings.Contains(body, want) {
			t.Errorf("/accounts lacks %q", want)
		}
	}
	ctx := context.Background()
	if _, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"clear_default_login"}`), "form-session-1"); err == nil {
		t.Fatal("a clear naming no account was accepted")
	}
	raw, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"set_default_login"}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), `"outcome":"choose_default_login"`) || strings.Contains(string(raw), `"id":"acct-1"`) || !strings.Contains(string(raw), `"id":"acct-2"`) {
		t.Fatalf("change without a pick: %s %v", raw, err)
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"set_default_login","account":"acct-2"}`), "form-session-1")
	var prep studio.ChangeReply
	if err != nil || json.Unmarshal(raw, &prep) != nil || prep.Preview == nil || !strings.Contains(string(raw), "Older looptender builds refuse the accounts file") {
		t.Fatalf("change prepare: %s %v", raw, err)
	}
	if raw, err = core.ConfirmAccount(ctx, "s", json.RawMessage(`{"action":"set_default_login"}`), prep.Preview.Form); err != nil || !strings.Contains(string(raw), "not checked") {
		t.Fatalf("change confirm: %s %v", raw, err)
	}
	if !strings.Contains(get(t, h, "/accounts").Body.String(), `data-account-action="clear_default_login" data-account-id="acct-2"`) {
		t.Fatal("the mark did not move to acct-2")
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"clear_default_login","account":"acct-2"}`), "form-session-1")
	prep = studio.ChangeReply{}
	if err != nil || json.Unmarshal(raw, &prep) != nil || prep.Preview == nil || !strings.Contains(string(raw), "stop switching until the default login is named again") {
		t.Fatalf("clear prepare: %s %v", raw, err)
	}
	if _, err := core.ConfirmAccount(ctx, "s", json.RawMessage(`{"action":"clear_default_login"}`), prep.Preview.Form); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(get(t, h, "/accounts").Body.String(), "data-default-login") {
		t.Fatal("the chip stayed after clearing")
	}
}

func TestAccountsShowTheDefaultLoginsRefusalHold(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	core.SetDefaultLoginMarked("acct-1")
	if strings.Contains(get(t, h, "/accounts").Body.String(), "data-default-login-held") {
		t.Fatal("a hold chip without a hold")
	}
	at := time.Date(2030, 1, 7, 12, 0, 0, 0, time.UTC)
	core.SetDefaultLoginHeld(&at)
	body := get(t, h, "/accounts").Body.String()
	for _, want := range []string{"data-default-login-held", "default login refused · held", "--default-login --lift-restriction"} {
		if !strings.Contains(body, want) {
			t.Errorf("/accounts lacks %q", want)
		}
	}
}

func TestAccountsSwitchingOffersTheRoutersSetInTheDialog(t *testing.T) {
	core := fixturecore.New(nil)
	core.SetDefaultLoginOutsideSet(true)
	h := studio.New(core)
	body := get(t, h, "/accounts").Body.String()
	if !strings.Contains(body, "Off · 1 step left: add example-default to the router&#39;s set") || strings.Contains(body, "router account add") {
		t.Errorf("/accounts does not offer the router's set without a terminal command")
	}
	ctx := context.Background()
	raw, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"set_subscription_switching","enabled":true}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), `"outcome":"needs_router_set"`) {
		t.Fatalf("switching prepare: %s %v", raw, err)
	}
	if _, err := core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_to_router_set","label":"x"}`), "form-session-1"); err == nil {
		t.Fatal("a label on add_to_router_set was accepted")
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"add_to_router_set"}`), "form-session-1")
	var prep studio.ChangeReply
	if err != nil || json.Unmarshal(raw, &prep) != nil || prep.Preview == nil {
		t.Fatalf("add prepare: %s %v", raw, err)
	}
	if _, err := core.ConfirmAccount(ctx, "s", json.RawMessage(`{"action":"add_to_router_set"}`), prep.Preview.Form); err != nil {
		t.Fatal(err)
	}
	raw, err = core.PrepareAccount(ctx, "s", json.RawMessage(`{"action":"set_subscription_switching","enabled":true}`), "form-session-1")
	if err != nil || !strings.Contains(string(raw), "First installs the router service") {
		t.Fatalf("switching prepare after adding: %s %v", raw, err)
	}
}

func TestLoopDetailRendersRoutePinControls(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	apiBody := get(t, h, "/?loop=k-api").Body.String()
	for _, want := range []string{`data-route-mode="standard"`, "Follows default route order", `data-action="own"`, "Pin to own list…", `data-action="pause" data-key="all"`, `data-action="stop" data-key="all"`, `data-loop-limits`, `data-loop-freshness`, `data-loop-assignments`, `data-loop-repository`, `https://github.com/example-org/example-app`, `~/work/example-app`, `data-action="ignore"`} {
		if !strings.Contains(apiBody, want) {
			t.Errorf("/?loop=k-api lacks %q", want)
		}
	}
	archiveBody := get(t, h, "/?loop=k-2025").Body.String()
	for _, want := range []string{`data-loop-ignored`, `data-action="unignore"`} {
		if !strings.Contains(archiveBody, want) {
			t.Errorf("/?loop=k-2025 lacks %q", want)
		}
	}
	docsBody := get(t, h, "/?loop=k-docs").Body.String()
	for _, want := range []string{`data-route-mode="own"`, "Pinned to own route list", `data-action="follow_standard"`, "Follow default order…"} {
		if !strings.Contains(docsBody, want) {
			t.Errorf("/?loop=k-docs lacks %q", want)
		}
	}
	pausedBody := get(t, h, "/?loop=k-paused").Body.String()
	if !strings.Contains(pausedBody, "No other routes") || strings.Contains(pausedBody, `data-action="own"`) || strings.Contains(pausedBody, `data-action="follow_standard"`) {
		t.Errorf("/?loop=k-paused should show No other routes without route pin buttons")
	}
}

func TestSchedulesAndSettingsPagesRenderCleanly(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)

	overviewOK := get(t, h, "/").Body.String()
	if strings.Contains(overviewOK, `data-host-banner`) {
		t.Errorf("healthy overview should not render host banner")
	}
	for _, navLink := range []string{`href="schedules"`, `href="settings"`} {
		if !strings.Contains(overviewOK, navLink) {
			t.Errorf("overview nav lacks %q", navLink)
		}
	}

	core.SetHostLevel("warning")
	overviewWarn := get(t, h, "/").Body.String()
	for _, want := range []string{`data-host-banner`, `data-level="warning"`, `The computer running Looptender is busy`, `href="settings"`} {
		if !strings.Contains(overviewWarn, want) {
			t.Errorf("warning overview lacks %q", want)
		}
	}
	core.SetHostLevel("ok")

	schedBody := get(t, h, "/schedules").Body.String()
	for _, want := range []string{
		`href="schedules" aria-current="page"`,
		`data-schedules-root`,
		`morning-digest`,
		`Morning digest`,
		`0 9 * * 1-5 (UTC)`,
		`Weekly hygiene`,
		`Held:`,
	} {
		if !strings.Contains(schedBody, want) {
			t.Errorf("/schedules lacks %q", want)
		}
	}
	if strings.Contains(schedBody, `~/work/example-app`) {
		t.Errorf("/schedules leaked redacted workdir in SSR HTML")
	}

	settingsBody := get(t, h, "/settings").Body.String()
	for _, want := range []string{
		`href="settings" aria-current="page"`,
		`data-settings-root`,
		`id="h-host"`,
		`id="h-notifications"`,
		`id="h-identifiers"`,
	} {
		if !strings.Contains(settingsBody, want) {
			t.Errorf("/settings lacks %q", want)
		}
	}
}

func TestRoutesPageAndApprovalsInNeedsYouRenderCleanly(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)

	routesBody := get(t, h, "/routes").Body.String()
	for _, want := range []string{
		`href="routes" aria-current="page"`,
		`data-routes-root`,
		`id="h-routes-timing"`,
		`id="h-routes-standard"`,
		`id="h-routes-preview"`,
		`id="h-routes-loops"`,
		`claude-opus-5-5`,
		`85%`,
		`Following standard`,
		`Own route list`,
	} {
		if !strings.Contains(routesBody, want) {
			t.Errorf("/routes lacks %q", want)
		}
	}
	if strings.Contains(routesBody, `claude-opus-a`) || strings.Contains(routesBody, `claude-pro-a`) {
		t.Errorf("/routes leaked redacted route id or group in SSR HTML")
	}

	if !strings.Contains(routesBody, `claude-opus-5-5 (high) · switch 85%</dd>`) {
		t.Error("/routes lacks the first route's switch-at value")
	}

	core.SetApprovalsState("pending")
	overviewBody := get(t, h, "/").Body.String()
	for _, want := range []string{
		`data-need-kind="handoff_approval"`,
		`data-need-kind="local_claim_approval"`,
		`data-approval-subkind="enroll"`,
		`data-approval-subkind="withdraw"`,
		`data-requires-presence="true"`,
		`enrollment grant`,
		`withdraw owner`,
		`handoff · continue`,
		`data-approvals-drawer`,
	} {
		if !strings.Contains(overviewBody, want) {
			t.Errorf("overview with pending approvals lacks %q", want)
		}
	}
	if strings.Contains(overviewBody, `thr_example_handoff_01`) {
		t.Errorf("overview leaked redacted targetThread")
	}
}

var siteNeed = regexp.MustCompile(`(?s)<tr class="loop[^"]*" data-key="k-site">.{0,400}?Waiting for you`)

type changeDuringFirstRead struct {
	*fixturecore.Core
	changed bool
}

func (b *changeDuringFirstRead) Snapshot(ctx context.Context) (json.RawMessage, error) {
	raw, err := b.Core.Snapshot(ctx)
	if err != nil || b.changed {
		return raw, err
	}
	b.changed = true
	info, _ := b.Core.Info(ctx, "")
	var i studio.Info
	_ = json.Unmarshal(info, &i)
	body := json.RawMessage(`{"action":"resume"}`)
	prepared, perr := b.Core.Prepare(ctx, "", "k-site", body, i.Form)
	if perr != nil {
		return nil, perr
	}
	var reply studio.ChangeReply
	_ = json.Unmarshal(prepared, &reply)
	if _, cerr := b.Core.Confirm(ctx, "", "k-site", body, reply.Preview.Form); cerr != nil {
		return nil, cerr
	}
	return raw, nil
}

func TestEventsDoNotLoseAChangeMadeWhileTheFirstBoardIsRead(t *testing.T) {
	backend := &changeDuringFirstRead{Core: fixturecore.New(nil)}
	srv := httptest.NewServer(studio.New(backend, studio.WithRefresh(time.Hour)))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	r := bufio.NewReader(resp.Body)
	if first := readBoard(t, r); !siteNeed.MatchString(first) {
		t.Fatal("the first board was read after the change")
	}
	if next := readBoard(t, r); siteNeed.MatchString(next) {
		t.Error("the board after the change still lists the resumed loop as needing you")
	}
}

func TestOverviewListsOnlyReviewsAndLinksHoldsToWork(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/").Body.String()
	if strings.Contains(body, `class="need attn" data-key="k-site"`) || strings.Contains(body, `class="need attn" data-key="k-held"`) {
		t.Error("held loops are still listed on Overview")
	}
	if !strings.Contains(body, `<a class="needs-link" href="work?filter=needs" data-needs-link>Needs you <b>5</b>`) {
		t.Error("Overview lacks the Needs you link to Work")
	}
	if !strings.Contains(body, `class="need wake" data-key="k-docs"`) {
		t.Error("the wake-limit item must stay listed on Overview")
	}
	if strings.Contains(body, `data-badge="needs"`) {
		t.Error("Overview has a second needs badge that counts something else")
	}
}

func TestLoopDetailsShowTheInternalNameToCopy(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	for _, path := range []string{"/?loop=k-site", "/work?loop=k-site"} {
		body := get(t, h, path).Body.String()
		if !strings.Contains(body, `<h2 id="loop-title" tabindex="-1">Example-site · Coordinator</h2>`) {
			t.Errorf("%s: detail title is not the project and role", path)
		}
		if !strings.Contains(body, `<code title="Loop name for the looptender CLI">example-site-coordinator-2</code>`) || !strings.Contains(body, `data-copy-loop-name="example-site-coordinator-2">Copy<span class="visually-hidden"> loop name</span>`) {
			t.Errorf("%s: detail lacks the copyable internal name", path)
		}
	}
	body := get(t, h, "/").Body.String()
	if strings.Contains(body, "example-site-coordinator-2") {
		t.Error("the internal name shows outside the detail panel")
	}
	if strings.Count(body, ">Nightly report<") != 2 || !strings.Contains(body, `<span class="sub name-sub">codex-a</span>`) || !strings.Contains(body, `<span class="sub name-sub">Antigravity</span>`) {
		t.Error("loops with the same title are not told apart by route")
	}
}

func TestWorkCoordinatorWithAnApprovalLinksToReview(t *testing.T) {
	core := fixturecore.New(nil)
	core.SetApprovalsState("pending")
	h := studio.New(core)
	body := get(t, h, "/work?loop=k-api").Body.String()
	if !strings.Contains(body, `<p class="ld-review"><a class="needs-link" href="./#h-review">To review <b>1</b>`) {
		t.Error("a coordinator with a pending approval has no link to To review")
	}
	if strings.Contains(get(t, h, "/work?loop=k-held").Body.String(), `class="ld-review"`) {
		t.Error("a coordinator without an approval links to To review")
	}
}

func TestOlderCoreNeedsYouLinksToTheLoopsTable(t *testing.T) {
	raw, err := fixturecore.New(nil).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var snap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	delete(snap, "work")
	older, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	body := get(t, studio.New(brokenBackend{snapshot: older}), "/").Body.String()
	if !strings.Contains(body, `<a class="needs-link" href="#h-loops" data-needs-link>Needs you <b>`) {
		t.Error("with no Work data, Needs you does not link to the loops table")
	}
}

type partialSkills struct{ brokenBackend }

func (partialSkills) Skills(context.Context, bool) (json.RawMessage, error) {
	return json.Marshal(studio.Skills{SchemaVersion: studio.SchemaVersion, Coverage: "incomplete", Discovery: "not_verified", Ownership: "unknown", Comparison: "skill_md_bytes_only",
		Roots: []studio.SkillRoot{
			{Harness: "Claude Code", Scope: "user", Folder: "~/.claude/skills", State: "observed"},
			{Harness: "Gemini", Scope: "user", Folder: "~/.gemini/skills", State: "missing"},
			{Harness: "Codex", Scope: "user", Folder: "~/.codex/skills", State: "unreadable"},
			{Harness: "Agents", Scope: "project", Project: "example-app", State: "changed_during_scan"},
			{Harness: "Grok Build", Scope: "user", Folder: "~/.cursor/skills", State: "depth_limit", Skills: 2, Stopped: "team/aaaaaaaa…/deep"},
		},
		Skills: []studio.SkillGroup{}})
}

func TestPartialSkillsReadNamesTheFoldersNotRead(t *testing.T) {
	raw, err := fixturecore.New(nil).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	body := get(t, studio.New(partialSkills{brokenBackend{snapshot: raw}}), "/skills").Body.String()
	want := `Not read: <span class="mono nowrap">~/.codex/skills (no permission)</span> · <span class="mono nowrap">Agents · example-app (changed while read)</span> · <span class="mono nowrap">~/.cursor/skills/team/aaaaaaaa…/deep (too deep)</span>.`
	if !strings.Contains(body, want) {
		t.Errorf("the partial read does not name the folders not read and why")
	}
	if strings.Contains(body, "Not read: <span class=\"mono nowrap\">~/.gemini/skills") || strings.Contains(body, "· <span class=\"mono nowrap\">~/.gemini/skills") {
		t.Error("a folder that does not exist is named as not read")
	}
	for _, chip := range []string{`Claude Code <b>0</b>`, `Gemini <b>missing</b>`, `Codex <b>0 · partial</b>`, `Grok Build <b>2 · partial</b>`} {
		if !strings.Contains(body, chip) {
			t.Errorf("harness chips lack %q", chip)
		}
	}
	if !strings.Contains(body, "~/.cursor/skills: 2 skills, partial: too deep at team/aaaaaaaa…/deep") || !strings.Contains(body, "~/.gemini/skills: missing") || !strings.Contains(body, "~/.claude/skills: empty") {
		t.Error("harness tooltips do not say what each folder held")
	}
}

func TestSkillsHarnessChipsAndCopiesInOneFolderAreToldApart(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/skills?skill=pdf").Body.String()
	for _, want := range []string{
		`Claude Code <b>5</b>`, `Gemini <b>missing</b>`, `Grok Build <b>missing</b>`, `Copilot <b>0</b>`,
		"~/.claude/skills: 3 skills, skipped .trash",
		"~/.copilot/skills: empty",
		"8 of 10 folders found",
		`<span class="skill-copy-folder mono">~/.claude/skills/synced/aaaaaaaa…</span>`,
		`<span class="skill-copy-folder mono">~/.claude/skills/synced/bbbbbbbb…</span>`,
		"In 3 folders · 1 harness",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("skills page lacks %q", want)
		}
	}
}

func TestLoopDirectoryGroupsByProjectAndHidesRetiredLast(t *testing.T) {
	rec := get(t, studio.New(fixturecore.New(nil)), "/loops")
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status %d type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var dir struct {
		Loops []struct {
			Key, Title, Name, Group, Reason string
			Retired                         bool
		}
		Retired int
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &dir); err != nil {
		t.Fatal(err)
	}
	if dir.Retired != 2 {
		t.Errorf("retired = %d, want 2", dir.Retired)
	}
	at := map[string]int{}
	for i, l := range dir.Loops {
		at[l.Key] = i
		switch l.Key {
		case "k-api":
			if l.Title != "Example API · Coordinator" || l.Group != "Example API" || l.Name != "example-api" || l.Retired {
				t.Errorf("k-api = %+v", l)
			}
		case "k-old":
			if !l.Retired || l.Reason != "Off" {
				t.Errorf("k-old = %+v", l)
			}
		case "k-2025":
			if !l.Retired || l.Reason != "Archived" {
				t.Errorf("k-2025 = %+v", l)
			}
		}
	}
	if at["k-held"] > at["k-old"] || at["k-docs"] > at["k-old"] {
		t.Error("a retired loop comes before a live one in its group")
	}
	if at["k-api"] > at["k-held"] {
		t.Error("a project group comes after Other loops")
	}
}

func TestRoutesListLiveLoopsByTitleWithRetiredHidden(t *testing.T) {
	body := get(t, studio.New(fixturecore.New(nil)), "/routes").Body.String()
	for _, want := range []string{`<li class="routes-loop-group">Example API</li>`, `title="Example API · Coordinator · Loop name: example-api">Coordinator</span>`, `data-routes-retired`, `4 standard routes · 3 following · 4 loops`} {
		if !strings.Contains(body, want) {
			t.Errorf("routes page lacks %q", want)
		}
	}
	if strings.Contains(body, `data-route-loop="k-old"`) || strings.Contains(body, "Loop: ") {
		t.Error("routes page shows a retired loop or the old Loop: label")
	}
}

type countingSessions struct {
	*fixturecore.Core
	reads []string
}

func (c *countingSessions) LoopSession(ctx context.Context, key string) (json.RawMessage, error) {
	c.reads = append(c.reads, key)
	return c.Core.LoopSession(ctx, key)
}

func TestTheSessionIsReadOnlyForAnOpenLoopDetail(t *testing.T) {
	core := &countingSessions{Core: fixturecore.New(nil)}
	h := studio.New(core)
	for _, path := range []string{"/", "/work", "/accounts"} {
		get(t, h, path)
	}
	if len(core.reads) != 0 {
		t.Fatalf("read without an open detail: %v", core.reads)
	}
	if body := get(t, h, "/?loop=k-batch").Body.String(); !strings.Contains(body, "Turn running") {
		t.Fatalf("detail lacks the session: %s", body)
	}
	if len(core.reads) != 1 || core.reads[0] != "k-batch" {
		t.Fatalf("reads %v", core.reads)
	}
	body := get(t, h, "/work?loop=k-paused").Body.String()
	if !strings.Contains(body, "data-loop-session") || !strings.Contains(body, `data-action="open_hand_back"`) || !strings.Contains(body, "data-session-readonly") {
		t.Fatalf("the Work detail lacks the session or Hand back: %s", body)
	}
	if len(core.reads) != 2 || core.reads[1] != "k-paused" {
		t.Fatalf("reads %v", core.reads)
	}
}

func TestLoopActionsKeepStopAndArchiveApartFromTheMainActions(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	for path, want := range map[string][2]string{
		"/?loop=k-site":     {`data-action="resume"`, `data-action="stop"`},
		"/work?loop=k-site": {`data-action="resume"`, `data-action="stop"`},
		"/?loop=k-api":      {`data-action="pause"`, `data-action="stop"`},
		"/?loop=k-old":      {"", `data-action="ignore"`},
	} {
		body := get(t, h, path).Body.String()
		start := strings.Index(body, `<div class="ld-actions-main">`)
		split := strings.Index(body, `<div class="ld-actions-more">`)
		if start < 0 || split < start {
			t.Fatalf("%s: actions are not split into main and more", path)
		}
		end := split + strings.Index(body[split:], "</div>")
		main, more := body[start:split], body[split:end]
		if want[0] == "" && strings.Contains(main, "<button") {
			t.Errorf("%s: main actions should be empty: %s", path, main)
		}
		if want[0] != "" && !strings.Contains(main, want[0]) {
			t.Errorf("%s: main actions lack %s", path, want[0])
		}
		if !strings.Contains(more, want[1]) || strings.Contains(more, `class="btn primary"`) {
			t.Errorf("%s: %s is not among the separated actions", path, want[1])
		}
		if strings.Contains(main, `data-action="stop"`) || strings.Contains(main, `data-action="ignore"`) {
			t.Errorf("%s: stop or archive sits beside the main action", path)
		}
	}
}

func TestFirstRunSaysHowToStart(t *testing.T) {
	core := fixturecore.New(nil)
	core.Empty()
	h := studio.New(core)
	overview := get(t, h, "/").Body.String()
	for _, want := range []string{"No loops yet.", "<code>looptender init</code>", "<b>Add to Looptender</b>", "<b>Start background supervision</b>", "No accounts yet.", "<code>looptender accounts connect</code>"} {
		if !strings.Contains(overview, want) {
			t.Errorf("overview lacks %q", want)
		}
	}
	if strings.Contains(overview, "No active loops.") {
		t.Error("first run still says no active loops")
	}
	if accounts := get(t, h, "/accounts").Body.String(); !strings.Contains(accounts, "No accounts yet.") {
		t.Error("accounts page lacks the first-run line")
	}
	if full := get(t, studio.New(fixturecore.New(nil)), "/").Body.String(); strings.Contains(full, "No loops yet.") || strings.Contains(full, "No accounts yet.") {
		t.Error("a fleet with loops shows the first-run lines")
	}
}

func TestSkillsRouteChipsShowWhatEachRouteLoads(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	body := get(t, h, "/skills").Body.String()
	for _, want := range []string{
		`aria-label="Skills each route loads"`,
		`href="skills?route=2" data-nav title="Route 2: Claude Code example-large medium · Route 4: Claude Code example-small. Its login folder&#39;s skills/ replaces ~/.claude/skills. Routes 2, 4 · skills: 3 skills."`,
		`Routes 2, 4 <b>3 skills · 1 only here · 1 differs</b>`,
		`Route 3 <b>0 skills · 1 not loaded</b>`,
		`Claude Code <b>5</b>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("skills page lacks %q", want)
		}
	}
	routed := get(t, h, "/skills?route=2").Body.String()
	for _, want := range []string{
		`<b>Routes 2, 4</b> · 3 skills · 1 only here · 1 differs vs ~/.claude/skills`,
		`<span class="skill-name">deploy</span><span class="chip info">Differs</span>`,
		`<span class="skill-name">release-notes</span><span class="chip info">Only Here</span>`,
		`<input type="hidden" name="route" value="2">`,
		`href="skills?route=2&amp;skill=pdf"`,
		`aria-current="true">Routes 2, 4`,
	} {
		if !strings.Contains(routed, want) {
			t.Errorf("route 2 lacks %q", want)
		}
	}
	for _, gone := range []string{`data-skill="changelog-entry"`, `data-skill="review"`, `<span class="skill-name">pdf</span><span class="chip info">`} {
		if strings.Contains(routed, gone) {
			t.Errorf("route 2 shows %q", gone)
		}
	}
	codex := get(t, h, "/skills?route=3").Body.String()
	if !strings.Contains(codex, `<span class="skill-name">review</span><span class="chip muted">Not Loaded</span>`) || strings.Contains(codex, `data-skill="deploy"`) {
		t.Errorf("route 3 does not show review as not loaded")
	}
	for _, bad := range []string{"claude-second", "codex-second", "accounts/", "Route login folder</span> · <span>/"} {
		if strings.Contains(body+routed+codex, bad) {
			t.Errorf("skills page shows %q", bad)
		}
	}
	if four := get(t, h, "/skills?route=4").Body.String(); !strings.Contains(four, `<b>Routes 2, 4</b> · 3 skills`) || strings.Contains(four, `data-skill="changelog-entry"`) || !strings.Contains(four, `href="skills?route=2&amp;skill=pdf"`) {
		t.Errorf("the second rank of a shared folder does not select it")
	}
	if !strings.Contains(get(t, h, "/skills?route=9").Body.String(), `data-skill="changelog-entry"`) {
		t.Errorf("an unknown route hid skills")
	}
}

type routeProblemSkills struct{ brokenBackend }

func (routeProblemSkills) Skills(context.Context, bool) (json.RawMessage, error) {
	return json.Marshal(studio.Skills{SchemaVersion: studio.SchemaVersion, Coverage: "incomplete", Discovery: "not_verified", Ownership: "unknown", Comparison: "skill_md_bytes_only",
		Roots: []studio.SkillRoot{
			{Harness: "Claude Code", Scope: "user", Folder: "~/.claude/skills", State: "observed"},
			{Harness: "Claude Code", Scope: "route", Folder: "Route 1 · skills", State: "observed", DefaultFolder: "~/.claude/skills", Routes: []studio.SkillRoute{{Rank: 1, ProviderName: "Claude Code", Model: "example-large"}}},
		},
		Skills: []studio.SkillGroup{}, RouteFoldersOmitted: 3, RouteFoldersProblem: "routes_unreadable"})
}

func TestSkillsSayWhenRouteFoldersAreLeftOutOrUnread(t *testing.T) {
	raw, err := fixturecore.New(nil).Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	body := get(t, studio.New(routeProblemSkills{brokenBackend{snapshot: raw}}), "/skills").Body.String()
	for _, want := range []string{
		`<p class="footnote">3 more route login folders not read.</p>`,
		`Route folders <b>unavailable</b>`,
		`route login folders (routes.yaml could not be read)`,
		`Partial read`,
		`Route 1 <b>0 skills</b>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("skills page lacks %q", want)
		}
	}
}

func TestAccountAddressMarksOnlyThatAccount(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	selected := regexp.MustCompile(`<tr [^>]*data-account-selected`)
	for _, path := range []string{"/accounts?account=acct-3", "/board?view=accounts&account=acct-3"} {
		rec := get(t, h, path)
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d", path, rec.Code)
		}
		if rows := selected.FindAllString(body, -1); len(rows) != 1 || !strings.Contains(rows[0], `data-account-id="acct-3" class="selected" aria-current="true"`) {
			t.Errorf("%s marks %q", path, rows)
		}
		if strings.Contains(body, "data-no-such-account") {
			t.Errorf("%s says there is no such account", path)
		}
	}
	for _, path := range []string{"/accounts", "/accounts?account=", "/?account=acct-3"} {
		if body := get(t, h, path).Body.String(); strings.Contains(body, "data-account-selected") || strings.Contains(body, "data-no-such-account") {
			t.Errorf("%s marks an account or a missing one", path)
		}
	}
}

func TestUnknownAccountAddressShowsEveryAccountAndANotice(t *testing.T) {
	h := studio.New(fixturecore.New(nil))
	for _, path := range []string{"/accounts?account=acct-missing", "/accounts?account=%3Cb%3E", "/board?view=accounts&account=acct-missing"} {
		rec := get(t, h, path)
		body := rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status %d", path, rec.Code)
		}
		if !strings.Contains(body, "No such account. Showing all accounts.") || strings.Contains(body, "data-account-selected") || strings.Count(body, "<tr data-account=") != 7 {
			t.Errorf("%s: want the notice, no selection and all 7 accounts", path)
		}
		if strings.Contains(body, "<b>") {
			t.Errorf("%s echoes the address", path)
		}
		if strings.Contains(body, `data-no-such-account role=`) || regexp.MustCompile(`<p[^>]*role="status"[^>]*data-no-such-account`).MatchString(body) {
			t.Errorf("%s makes the notice a live region that is re-created on every refresh", path)
		}
	}
}

type omittingCore struct{ *fixturecore.Core }

func (c omittingCore) Snapshot(ctx context.Context) (json.RawMessage, error) {
	raw, err := c.Core.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var snap map[string]any
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	snap["accounts"].(map[string]any)["omitted"] = 8
	return json.Marshal(snap)
}

func TestAccountAddressPastTheListedAccountsDoesNotClaimAll(t *testing.T) {
	h := studio.New(omittingCore{fixturecore.New(nil)})
	body := get(t, h, "/accounts?account=acct-missing").Body.String()
	if !strings.Contains(body, "That account is not among the 7 shown. This list leaves out 8 more.") || strings.Contains(body, "Showing all accounts") {
		t.Error("an account past the listed ones is reported as missing from all accounts")
	}
	if body := get(t, h, "/accounts?account=acct-3").Body.String(); strings.Contains(body, "data-no-such-account") || !strings.Contains(body, `data-account-id="acct-3" class="selected"`) {
		t.Error("a listed account is not marked when others were omitted")
	}
}

func TestAccountsConnectButtonRendering(t *testing.T) {
	core := fixturecore.New(nil)
	h := studio.New(core)
	body := get(t, h, "/accounts").Body.String()
	for _, want := range []string{
		`data-account-connect`,
		`data-connect-providers="claude-code:Claude Code,codex:Codex"`,
		`>Connect account…<`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("accounts page missing %s", want)
		}
	}

	core.SetEmptyAccounts()
	emptyBody := get(t, h, "/accounts").Body.String()
	if !strings.Contains(emptyBody, `data-account-connect`) || !strings.Contains(emptyBody, "No accounts yet.") {
		t.Error("empty accounts page with connectProviders must still render Connect account button")
	}

	core.SetConnectProviders(nil)
	noConnectBody := get(t, h, "/accounts").Body.String()
	if strings.Contains(noConnectBody, `data-account-connect`) {
		t.Error("accounts page must omit Connect account button when connectProviders is empty")
	}
}
