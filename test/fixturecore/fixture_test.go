package fixturecore

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/contract"
)

var ctx = context.Background()

func schema(t *testing.T) *contract.Schema {
	t.Helper()
	s, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func valid(t *testing.T, def string) func(json.RawMessage, error) json.RawMessage {
	return func(raw json.RawMessage, err error) json.RawMessage {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if verr := schema(t).Validate(def, raw); verr != nil {
			t.Fatalf("%s does not match the contract:\n%v\n%s", def, verr, raw)
		}
		return raw
	}
}

func form(t *testing.T, c *Core) string {
	t.Helper()
	var info studio.Info
	_ = json.Unmarshal(valid(t, "info")(c.Info(ctx, "")), &info)
	return info.Form
}

func change(t *testing.T) func(json.RawMessage, error) studio.ChangeReply {
	return func(raw json.RawMessage, err error) studio.ChangeReply {
		t.Helper()
		var r studio.ChangeReply
		_ = json.Unmarshal(valid(t, "changeReply")(raw, err), &r)
		return r
	}
}

const resume = `{"action":"resume"}`

func prepare(t *testing.T, c *Core, key string) studio.ChangeReply {
	t.Helper()
	return change(t)(c.Prepare(ctx, "", key, json.RawMessage(resume), form(t, c)))
}

func TestFixturePayloadsMatchTheContract(t *testing.T) {
	c := New(nil)
	valid(t, "info")(c.Info(ctx, ""))
	valid(t, "snapshot")(c.Snapshot(ctx))
	c.Advance()
	valid(t, "snapshot")(c.Snapshot(ctx))
	p := prepare(t, c, "k-site")
	if p.Preview == nil {
		t.Fatalf("want a preview, got %+v", p.Result)
	}
	valid(t, "preview")(json.Marshal(p.Preview))
	done := change(t)(c.Confirm(ctx, "", "k-site", json.RawMessage(resume), p.Preview.Form))
	valid(t, "result")(json.Marshal(done.Result))
	valid(t, "snapshot")(c.Snapshot(ctx))
}

func TestSummaryCountsFollowTheLoops(t *testing.T) {
	var s studio.Snapshot
	_ = json.Unmarshal(valid(t, "snapshot")(New(nil).Snapshot(ctx)), &s)
	want := studio.Summary{Loops: 6, Working: 2, NeedsYou: 2, AtLimit: 1, Lanes: 7, Inactive: 1, Archived: 1}
	if s.Summary != want {
		t.Errorf("summary %+v, want %+v", s.Summary, want)
	}
}

func TestResumeConfirmsOnceAndClearsTheNeed(t *testing.T) {
	c := New(nil)
	p := prepare(t, c, "k-site")
	r := change(t)(c.Confirm(ctx, "", "k-site", json.RawMessage(resume), p.Preview.Form))
	if r.Result.Outcome != "done" {
		t.Fatalf("outcome %q", r.Result.Outcome)
	}
	again := change(t)(c.Confirm(ctx, "", "k-site", json.RawMessage(resume), p.Preview.Form))
	if again.Result.Outcome != "review_again" {
		t.Errorf("a used review confirmed twice: %+v", again.Result)
	}
	var s studio.Snapshot
	_ = json.Unmarshal(valid(t, "snapshot")(c.Snapshot(ctx)), &s)
	if s.Summary.NeedsYou != 1 {
		t.Errorf("needs you %d, want 1", s.Summary.NeedsYou)
	}
}

func TestResumeNeedsAPersonAtPrepareAndAtConfirm(t *testing.T) {
	c := New(nil)
	c.SetPerson(false)
	if r := prepare(t, c, "k-site"); r.Result == nil || r.Result.Outcome != "refused" {
		t.Errorf("prepare without a person: %+v", r)
	}
	c.SetPerson(true)
	p := prepare(t, c, "k-site")
	c.SetPerson(false)
	if r := change(t)(c.Confirm(ctx, "", "k-site", json.RawMessage(resume), p.Preview.Form)); r.Result.Outcome != "refused" {
		t.Errorf("confirm without a person: %+v", r.Result)
	}
}

func TestChangedLoopNeedsAFreshReview(t *testing.T) {
	c := New(nil)
	p := prepare(t, c, "k-site")
	if err := c.Touch("k-site"); err != nil {
		t.Fatal(err)
	}
	r := change(t)(c.Confirm(ctx, "", "k-site", json.RawMessage(resume), p.Preview.Form))
	if r.Result.Outcome != "review_again" || !r.Result.Retry {
		t.Errorf("result %+v, want review_again with retry", r.Result)
	}
}

func TestReviewExpiresAfterTwoMinutes(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	c := New(func() time.Time { return now })
	p := prepare(t, c, "k-site")
	now = now.Add(3 * time.Minute)
	if r := change(t)(c.Confirm(ctx, "", "k-site", json.RawMessage(resume), p.Preview.Form)); r.Result.Outcome != "review_again" {
		t.Errorf("expired review: %+v", r.Result)
	}
}

func TestPrepareRefusesWrongFormAndUnavailableAction(t *testing.T) {
	c := New(nil)
	_, err := c.Prepare(ctx, "", "k-site", json.RawMessage(resume), "someone-else")
	var refusal *Refusal
	if !errors.As(err, &refusal) || refusal.Status != http.StatusForbidden {
		t.Errorf("wrong form: %v", err)
	}
	r := change(t)(c.Prepare(ctx, "", "k-api", json.RawMessage(resume), form(t, c)))
	if r.Result == nil || r.Result.Outcome != "refused" {
		t.Errorf("resume on a working loop: %+v", r)
	}
}

func TestHTTPGuard(t *testing.T) {
	c := New(nil)
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	post := func(headers map[string]string) int {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/loops/k-site/prepare", strings.NewReader(resume))
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	f := form(t, c)
	cases := []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{"same origin with form", map[string]string{"X-Keepgoing-Form": f, "Sec-Fetch-Site": "same-origin"}, http.StatusOK},
		{"cross site", map[string]string{"X-Keepgoing-Form": f, "Sec-Fetch-Site": "cross-site"}, http.StatusForbidden},
		{"foreign origin", map[string]string{"X-Keepgoing-Form": f, "Origin": "http://example.com"}, http.StatusForbidden},
		{"no form", map[string]string{"Sec-Fetch-Site": "same-origin"}, http.StatusForbidden},
		{"wrong form", map[string]string{"X-Keepgoing-Form": "nope"}, http.StatusForbidden},
	}
	for _, tc := range cases {
		if got := post(tc.headers); got != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestEventsStartWithAValidSnapshot(t *testing.T) {
	srv := httptest.NewServer(New(nil).API())
	defer srv.Close()
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(cctx, http.MethodGet, srv.URL+"/events", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	sawEvent := false
	for sc.Scan() {
		line := sc.Text()
		if line == "event: snapshot" {
			sawEvent = true
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok && sawEvent {
			valid(t, "snapshot")(json.RawMessage(data), nil)
			return
		}
	}
	t.Fatal("no snapshot event")
}

func TestMemoryPayloadsMatchTheContract(t *testing.T) {
	c := New(nil)
	valid(t, "memoryIndex")(c.MemoryIndex(ctx))
	valid(t, "memoryDue")(c.MemoryDue(ctx))
	valid(t, "memoryDecisions")(c.MemoryDecisions(ctx))
	valid(t, "memoryShared")(c.MemoryShared(ctx))
	for _, q := range []string{"route order", "", "nothing-matches"} {
		valid(t, "memoryRecall")(c.MemoryRecall(ctx, q))
	}
	for _, m := range memoryRecords {
		valid(t, "memoryRecord")(c.MemoryRecord(ctx, m.record.ID))
	}
	if _, err := c.MemoryRecord(ctx, "missing"); err == nil {
		t.Error("an unknown record must be refused")
	}
}

func TestUnreadMemoryPayloadsMatchTheContract(t *testing.T) {
	for _, value := range []string{"record", "file", "large", "both"} {
		c := New(nil)
		if !c.SetMemoryUnread(value) {
			t.Fatalf("unknown value %q", value)
		}
		valid(t, "memoryIndex")(c.MemoryIndex(ctx))
		valid(t, "memoryRecall")(c.MemoryRecall(ctx, "nothing-matches"))
		valid(t, "memoryDecisions")(c.MemoryDecisions(ctx))
		_, dueErr := c.MemoryDue(ctx)
		if refused := value != "large"; (dueErr != nil) != refused {
			t.Errorf("%s: due error = %v", value, dueErr)
		}
	}
	if New(nil).SetMemoryUnread("other") {
		t.Error("an unknown value was accepted")
	}
}

func TestMemoryRecordsLinkBothWays(t *testing.T) {
	ids := map[string]studio.MemoryRecord{}
	for _, m := range memoryRecords {
		ids[m.record.ID] = m.record
	}
	for _, r := range ids {
		for _, s := range r.Supersedes {
			if !slices.ContainsFunc(ids[s.ID].SupersededBy, func(x studio.RecordRef) bool { return x.ID == r.ID }) {
				t.Errorf("%s supersedes %s, which does not name it back", r.ID, s.ID)
			}
		}
		for _, x := range append(slices.Clone(r.Related), r.SupersededBy...) {
			if _, ok := ids[x.ID]; !ok {
				t.Errorf("%s points at unknown record %s", r.ID, x.ID)
			}
		}
	}
}

func TestMemoryHTTPReadsOnly(t *testing.T) {
	srv := httptest.NewServer(New(nil).API())
	defer srv.Close()
	reads := [][2]string{
		{"/memory/index", "memoryIndex"},
		{"/memory/recall?q=route", "memoryRecall"},
		{"/memory/due", "memoryDue"},
		{"/memory/decisions", "memoryDecisions"},
		{"/memory/shared", "memoryShared"},
		{"/memory/record/route-order-example-batch", "memoryRecord"},
	}
	for _, read := range reads {
		path, def := read[0], read[1]
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("%s = %d", path, resp.StatusCode)
			continue
		}
		valid(t, def)(raw, nil)
	}
	resp, err := http.Get(srv.URL + "/memory/record/missing")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown record = %d, want 404", resp.StatusCode)
	}
	resp, err = http.Post(srv.URL+"/memory/due", "application/json", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("POST to memory = %d, want 403", resp.StatusCode)
	}
}

func TestWorkPayloadsMatchTheContract(t *testing.T) {
	c := New(nil)
	for loop, lanes := range c.lanes {
		for _, f := range lanes {
			valid(t, "laneDoc")(c.WorkLane(ctx, loop, f.lane.ID))
			if f.report != "" {
				valid(t, "laneReport")(c.WorkReport(ctx, loop, f.lane.ID))
			} else if _, err := c.WorkReport(ctx, loop, f.lane.ID); err == nil {
				t.Errorf("%s/%s: a missing report.md must be refused", loop, f.lane.ID)
			}
		}
	}
	if _, err := c.WorkLane(ctx, "k-api", "bb-1"); err == nil {
		t.Error("a BB lane has no lane document")
	}
}

func TestWorkHTTPReadsLaneDocuments(t *testing.T) {
	c := New(nil)
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	for path, want := range map[string]int{
		"/work/k-api/lanes/usage-reading":        http.StatusOK,
		"/work/k-api/lanes/usage-reading/report": http.StatusOK,
		"/work/k-api/lanes/docs-page/report":     http.StatusNotFound,
		"/work/k-api/lanes/missing":              http.StatusNotFound,
		"/work/k-api/lanes/usage-reading/brief":  http.StatusNotFound,
	} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: %d, want %d", path, resp.StatusCode, want)
		}
	}
}

func TestSkillsMatchTheContractAndWithholdPaths(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	plain := valid(t, "skills")(c.Skills(ctx, false))
	if strings.Contains(string(plain), `"path"`) || strings.Contains(string(plain), "linkTarget") {
		t.Errorf("paths without identifiers: %s", plain)
	}
	shown := valid(t, "skills")(c.Skills(ctx, true))
	if !strings.Contains(string(shown), "~/.claude/skills/deploy/SKILL.md") {
		t.Errorf("paths with identifiers: %s", shown)
	}
}

func TestAccountsPrepareConfirmAndLoopRoutePin(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", form)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var raw json.RawMessage
		_ = json.NewDecoder(resp.Body).Decode(&raw)
		return resp, raw
	}
	resp, raw := postJSON("/accounts/prepare", `{"action":"set_default_route_order","enabled":true}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare default route order: %d", resp.StatusCode)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("want preview, got %s", raw)
	}
	badResp, _ := postJSON("/accounts/confirm", `{"action":"set_default_route_order","enabled":true}`, prep.Preview.Form)
	if badResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("confirm with extra field = %d, want 400", badResp.StatusCode)
	}
	resp, raw = postJSON("/accounts/confirm", `{"action":"set_default_route_order"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("confirm default route order = %d %s", resp.StatusCode, raw)
	}
	snapRaw := valid(t, "snapshot")(c.Snapshot(ctx))
	if !strings.Contains(string(snapRaw), `"defaultRouteOrder":true`) {
		t.Errorf("snapshot lacks defaultRouteOrder:true: %s", snapRaw)
	}
	c.SetPerson(false)
	_, raw = postJSON("/accounts/prepare", `{"action":"set_account_reserve","account":"acct-1","reservePercent":5}`, "form-session-1")
	if !strings.Contains(string(raw), `"refused"`) {
		t.Errorf("lowering reserve without person should be refused, got %s", raw)
	}
	_, raw = postJSON("/accounts/prepare", `{"action":"set_account_reserve","account":"acct-1","reservePercent":25}`, "form-session-1")
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("raising reserve without person should preview, got %s", raw)
	}
	_, raw = postJSON("/accounts/confirm", `{"action":"set_account_reserve"}`, prep.Preview.Form)
	if !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("confirm raised reserve failed: %s", raw)
	}
	c.SetPerson(true)
	_, raw = postJSON("/loops/k-api/prepare", `{"action":"own"}`, "form-session-1")
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("prepare loop own failed: %s", raw)
	}
	_, raw = postJSON("/loops/k-api/confirm", `{"action":"own"}`, prep.Preview.Form)
	if !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("confirm loop own failed: %s", raw)
	}
	snapRaw = valid(t, "snapshot")(c.Snapshot(ctx))
	if !strings.Contains(string(snapRaw), `"routeMode":"own"`) {
		t.Errorf("snapshot should reflect pinned loop: %s", snapRaw)
	}
}

func TestWorkNewPrepareConfirmAndStrongerRoute(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", form)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	resp, raw := postJSON("/work/new/prepare", `{"kind":"lane","parent":"k-api","repo":"/workspace/example-api","branch":"cb/docs-fix","brief":"Fix docs links."}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare work new: %d %s", resp.StatusCode, raw)
	}
	valid(t, "workNewReply")(raw, nil)
	var prep studio.WorkNewReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("want preview, got %s", raw)
	}
	if prep.Preview.StrongerRoute {
		t.Fatalf("standard sonnet route on opus parent should not be stronger")
	}
	resp, raw = postJSON("/work/new/confirm", `{"action":"launch_lane","confirmStrongerRoute":false}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm work new: %d %s", resp.StatusCode, raw)
	}
	valid(t, "workNewReply")(raw, nil)
	if !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("want done, got %s", raw)
	}

	resp, raw = postJSON("/work/new/prepare", `{"kind":"lane","parent":"k-docs","repo":"/workspace/example-docs","branch":"cb/opus-task","route":"claude-opus-high","brief":"Deep refactor."}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare stronger route: %d %s", resp.StatusCode, raw)
	}
	valid(t, "workNewReply")(raw, nil)
	var strongerPrep studio.WorkNewReply
	if err := json.Unmarshal(raw, &strongerPrep); err != nil || strongerPrep.Preview == nil || !strongerPrep.Preview.StrongerRoute {
		t.Fatalf("want strongerRoute preview, got %s", raw)
	}
	resp, raw = postJSON("/work/new/confirm", `{"action":"launch_lane","confirmStrongerRoute":false}`, strongerPrep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) {
		t.Fatalf("stronger route without confirmStrongerRoute should refuse: %d %s", resp.StatusCode, raw)
	}
	_, raw = postJSON("/work/new/prepare", `{"kind":"lane","parent":"k-docs","repo":"/workspace/example-docs","branch":"cb/opus-task","route":"claude-opus-high","brief":"Deep refactor."}`, "form-session-1")
	_ = json.Unmarshal(raw, &strongerPrep)
	resp, raw = postJSON("/work/new/confirm", `{"action":"launch_lane","confirmStrongerRoute":true}`, strongerPrep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("stronger route with confirmStrongerRoute:true failed: %d %s", resp.StatusCode, raw)
	}

	c.SetPerson(false)
	resp, _ = postJSON("/work/new/prepare", `{"kind":"lane","parent":"k-api","repo":"/workspace/example-api","branch":"cb/nope","brief":"Nope."}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-person work/new/prepare = %d, want 403", resp.StatusCode)
	}
}

func TestWorkEventsStreamAndActionsMatchContract(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/work/k-api/lanes/docs-page/events")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("events = %d %s", resp.StatusCode, raw)
	}
	valid(t, "laneEventsDoc")(raw, nil)
	var doc studio.LaneEventsDoc
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Events) == 0 || len(doc.Pending) != 2 {
		t.Fatalf("unexpected events doc: %v %+v", err, doc)
	}

	sctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	sreq, _ := http.NewRequestWithContext(sctx, http.MethodGet, srv.URL+"/work/k-api/lanes/docs-page/events/stream?after=0", nil)
	sresp, err := http.DefaultClient.Do(sreq)
	if err != nil {
		t.Fatal(err)
	}
	sc := bufio.NewScanner(sresp.Body)
	sc.Buffer(make([]byte, 0, 1<<16), 1<<20)
	sawEvent := false
	for sc.Scan() {
		line := sc.Text()
		if line == "event: worklog" {
			sawEvent = true
		}
		if data, ok := strings.CutPrefix(line, "data: "); ok && sawEvent {
			valid(t, "laneEventsDoc")(json.RawMessage(data), nil)
			break
		}
	}
	sresp.Body.Close()
	if !sawEvent {
		t.Fatal("expected initial worklog SSE frame")
	}

	postJSON := func(path, body, headerName, headerVal string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(headerName, headerVal)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r, b
	}

	base := "/work/k-api/lanes/docs-page"
	resp, raw = postJSON(base+"/prepare", `{"action":"approve","requestId":"perm-1","optionId":"allow_once"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local approve prepare = %d %s", resp.StatusCode, raw)
	}
	valid(t, "workActionReply")(raw, nil)
	var prep studio.WorkActionReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil || !prep.Preview.Elevated {
		t.Fatalf("want elevated preview, got %s", raw)
	}

	resp, raw = postJSON(base+"/confirm", `{"action":"approve","form":"`+prep.Form+`"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local approve confirm = %d %s", resp.StatusCode, raw)
	}
	valid(t, "workActionReply")(raw, nil)
	if !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("want done, got %s", raw)
	}

	resp, raw = postJSON(base+"/confirm", `{"action":"approve","form":"`+prep.Form+`"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"review_again"`) {
		t.Fatalf("replay should return review_again, got %d %s", resp.StatusCode, raw)
	}

	c.SetPerson(false)
	resp, _ = postJSON(base+"/prepare", `{"action":"reply","text":"hello"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-person reply = %d, want 403", resp.StatusCode)
	}
	resp, _ = postJSON(base+"/prepare", `{"action":"interrupt"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("non-person interrupt = %d, want 200", resp.StatusCode)
	}

	c.SetPerson(true)
	c.SetChanges("remote")
	resp, raw = postJSON(base+"/prepare", `{"action":"reply","text":"remote steer"}`, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remote reply prepare = %d %s", resp.StatusCode, raw)
	}
	valid(t, "workActionReply")(raw, nil)
	var rprep studio.WorkActionReply
	if err := json.Unmarshal(raw, &rprep); err != nil || !rprep.Passkey || rprep.Challenge == "" {
		t.Fatalf("remote reply must require passkey: %s", raw)
	}
	resp, _ = postJSON(base+"/confirm", `{"action":"reply","form":"`+rprep.Form+`","challenge":"`+rprep.Challenge+`"}`, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote reply without passkey credential = %d, want 403", resp.StatusCode)
	}
	resp, raw = postJSON(base+"/prepare", `{"action":"reply","text":"remote steer"}`, "X-Looptender-Form", "form-session-1")
	_ = json.Unmarshal(raw, &rprep)
	cred := `{"id":"pk1","rawId":"cGsx","type":"public-key","response":{"clientDataJSON":"Y2Q","authenticatorData":"YWQ","signature":"c2ln"}}`
	resp, raw = postJSON(base+"/confirm", `{"action":"reply","form":"`+rprep.Form+`","challenge":"`+rprep.Challenge+`","credential":`+cred+`}`, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("remote reply with passkey = %d %s", resp.StatusCode, raw)
	}
	resp, raw = postJSON(base+"/prepare", `{"action":"interrupt"}`, "X-Looptender-Form", "form-session-1")
	var iprep studio.WorkActionReply
	_ = json.Unmarshal(raw, &iprep)
	if iprep.Passkey {
		t.Fatalf("remote interrupt must not require passkey")
	}
	resp, raw = postJSON(base+"/confirm", `{"action":"interrupt","form":"`+iprep.Form+`"}`, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("remote interrupt confirm = %d %s", resp.StatusCode, raw)
	}
}

func TestWorkDiffMatchesContractAndEnforcesSessionGuards(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/work/k-api/lanes/docs-page/diff")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("work diff = %d %s", resp.StatusCode, raw)
	}
	valid(t, "laneDiffDoc")(raw, nil)
	var doc studio.LaneDiffDoc
	if err := json.Unmarshal(raw, &doc); err != nil || doc.Branch != "cb/docs-page" || len(doc.Files) != 3 || doc.PR.Number != 42 {
		t.Fatalf("unexpected diff doc: %v %+v", err, doc)
	}

	c.SetPerson(false)
	resp, _ = http.Get(srv.URL + "/work/k-api/lanes/docs-page/diff")
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-person work diff = %d, want 403", resp.StatusCode)
	}

	c.SetChanges("remote")
	resp, _ = http.Get(srv.URL + "/work/k-api/lanes/docs-page/diff")
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remote work diff = %d, want 200", resp.StatusCode)
	}
}

func TestAccountsRefreshQuotaAndReauthLifecycle(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", form)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}

	resp, raw := postJSON("/accounts/refresh", `{"account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("direct refresh = %d %s", resp.StatusCode, raw)
	}
	resp, _ = postJSON("/accounts/refresh", `{"account":"acct-missing"}`, "form-session-1")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown direct refresh = %d, want 404", resp.StatusCode)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"refresh_quota","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare refresh_quota = %d %s", resp.StatusCode, raw)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil || prep.Preview.Summary == "" || len(prep.Preview.Lines) == 0 || len(prep.Preview.Details) == 0 || !strings.Contains(prep.Preview.Lines[0][0].T, "Reviewed CLI context:") {
		t.Fatalf("expected summary, reviewed CLI context and details preview, got %s", raw)
	}
	resp, raw = postJSON("/accounts/confirm", `{"action":"refresh_quota"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("confirm refresh_quota = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"reauth","account":"acct-3"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare reauth = %d %s", resp.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil || prep.Preview.AttemptID == "" || prep.Preview.Summary == "" || len(prep.Preview.Details) == 0 {
		t.Fatalf("expected attemptId, summary and details in reauth preview, got %s", raw)
	}
	resp, raw = postJSON("/accounts/confirm", `{"action":"reauth"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm reauth = %d %s", resp.StatusCode, raw)
	}
	var started studio.ChangeReply
	if err := json.Unmarshal(raw, &started); err != nil || started.Connect == nil || started.Connect.State != "waiting" || started.Connect.SignInURL == "" {
		t.Fatalf("expected waiting connect state with signInURL, got %s", raw)
	}
	valid(t, "accountConnect")(json.Marshal(started.Connect))

	statusBody := `{"account":"acct-3","attemptId":"` + started.Connect.ID + `"}`
	resp, raw = postJSON("/accounts/reauth/status", statusBody, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"waiting"`) || !strings.Contains(string(raw), `"signInURL"`) {
		t.Fatalf("reauth status = %d %s", resp.StatusCode, raw)
	}
	resp, raw = postJSON("/accounts/reauth/cancel", statusBody, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"cancelled"`) {
		t.Fatalf("reauth cancel = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"reauth","account":"acct-5"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"refused"`) {
		t.Fatalf("canReauth=false account reauth = %d %s", resp.StatusCode, raw)
	}

	resp, _ = postJSON("/accounts/prepare", `{"action":"refresh_quota","account":"acct-missing"}`, "form-session-1")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown account = %d, want 404", resp.StatusCode)
	}

	c.SetPerson(false)
	resp, _ = postJSON("/accounts/refresh", `{"account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-person direct refresh = %d, want 403", resp.StatusCode)
	}
	resp, _ = postJSON("/accounts/prepare", `{"action":"reauth","account":"acct-3"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-person reauth = %d, want 403", resp.StatusCode)
	}
	c.SetPerson(true)
	c.SetChanges("remote")
	resp, _ = postJSON("/accounts/refresh", `{"account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote direct refresh = %d, want 403", resp.StatusCode)
	}
	resp, _ = postJSON("/accounts/prepare", `{"action":"refresh_quota","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote refresh_quota = %d, want 403", resp.StatusCode)
	}
}

func TestS5BulkControlsAndIgnoreLifecycle(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", form)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}

	resp, raw := postJSON("/loops/all/prepare", `{"action":"pause"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare pause all = %d %s", resp.StatusCode, raw)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil || prep.Preview.Key != "all" {
		t.Fatalf("expected bulk preview, got %s", raw)
	}
	resp, raw = postJSON("/loops/all/confirm", `{"action":"pause"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"partial","text":"Paused 3 loops. 2 loops were left out and not paused`) {
		t.Fatalf("confirm pause all = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/loops/k-api/prepare", `{"action":"ignore"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare ignore = %d %s", resp.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("expected ignore preview, got %s", raw)
	}
	resp, raw = postJSON("/loops/k-api/confirm", `{"action":"ignore"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("confirm ignore = %d %s", resp.StatusCode, raw)
	}

	c.SetChanges("controls")
	resp, _ = postJSON("/loops/k-api/prepare", `{"action":"unignore"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("controls-only unignore = %d, want 403", resp.StatusCode)
	}
	c.SetChanges("all")
	resp, raw = postJSON("/loops/k-api/prepare", `{"action":"unignore"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare unignore = %d %s", resp.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("expected unignore preview, got %s", raw)
	}
	resp, raw = postJSON("/loops/k-api/confirm", `{"action":"unignore"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"done"`) {
		t.Fatalf("confirm unignore = %d %s", resp.StatusCode, raw)
	}
}

func TestWorkCheckpointMatchesContractAndEnforcesGuards(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()

	postJSON := func(path, body, header, form string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if form != "" {
			req.Header.Set(header, form)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}

	rawLane, err := c.WorkLane(context.Background(), "k-api", "usage-reading")
	if err != nil {
		t.Fatal(err)
	}
	valid(t, "laneDoc")(rawLane, nil)

	resp, raw := postJSON("/work/k-api/lanes/docs-page/checkpoint/prepare", `{"route":"codex-high-a"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("mid-turn checkpoint prepare = %d %s, want 409", resp.StatusCode, raw)
	}
	valid(t, "workCheckpointReply")(raw, nil)

	resp, _ = postJSON("/work/k-api/lanes/usage-reading/checkpoint/prepare", `{"route":"unknown-route"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown route checkpoint prepare = %d, want 400", resp.StatusCode)
	}

	resp, raw = postJSON("/work/k-api/lanes/usage-reading/checkpoint/prepare", `{"route":"codex-high-a","note":"Carry over tests"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local checkpoint prepare = %d %s", resp.StatusCode, raw)
	}
	valid(t, "workCheckpointReply")(raw, nil)
	var prep studio.WorkCheckpointReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil || prep.Passkey {
		t.Fatalf("unexpected local prepare reply: %s", raw)
	}

	resp, raw = postJSON("/work/k-api/lanes/usage-reading/checkpoint/confirm", `{"form":"`+prep.Form+`"}`, "X-Keepgoing-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("local checkpoint confirm = %d %s", resp.StatusCode, raw)
	}
	valid(t, "workCheckpointReply")(raw, nil)
	if !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("expected done outcome, got %s", raw)
	}

	c.SetHeadlessRoutes()
	c.SetChanges("remote")
	resp, raw = postJSON("/work/k-api/lanes/usage-reading/checkpoint/prepare", `{"route":"claude-opus-headless","spawnSuccessor":true}`, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remote checkpoint prepare = %d %s", resp.StatusCode, raw)
	}
	valid(t, "workCheckpointReply")(raw, nil)
	var remPrep studio.WorkCheckpointReply
	if err := json.Unmarshal(raw, &remPrep); err != nil || !remPrep.Passkey || remPrep.Challenge == "" || remPrep.Preview == nil || !remPrep.Preview.SpawnSuccessor {
		t.Fatalf("expected remote passkey step-up reply, got %s", raw)
	}

	resp, _ = postJSON("/work/k-api/lanes/usage-reading/checkpoint/confirm", `{"form":"`+remPrep.Form+`"}`, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote confirm without passkey = %d, want 403", resp.StatusCode)
	}

	resp, raw = postJSON("/work/k-api/lanes/usage-reading/checkpoint/prepare", `{"route":"claude-opus-headless","spawnSuccessor":true}`, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remote checkpoint re-prepare = %d %s", resp.StatusCode, raw)
	}
	if err := json.Unmarshal(raw, &remPrep); err != nil {
		t.Fatal(err)
	}
	confirmBody := `{"form":"` + remPrep.Form + `","confirmStrongerRoute":true,"challenge":"` + remPrep.Challenge + `","credential":{"id":"pk-1"}}`
	resp, raw = postJSON("/work/k-api/lanes/usage-reading/checkpoint/confirm", confirmBody, "X-Looptender-Form", "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remote checkpoint confirm with passkey = %d %s", resp.StatusCode, raw)
	}
	valid(t, "workCheckpointReply")(raw, nil)
	if !strings.Contains(string(raw), `"status":"handed_off"`) {
		t.Fatalf("expected handed_off status, got %s", raw)
	}
}

func TestWorkCheckpointAsksBeforeAStrongerSuccessor(t *testing.T) {
	setup := func(t *testing.T) (*Core, func(string) studio.WorkCheckpointReply, func(string, string) studio.WorkCheckpointResult) {
		c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
		c.SetHeadlessRoutes()
		decode := func(raw json.RawMessage, err error) studio.WorkCheckpointReply {
			t.Helper()
			valid(t, "workCheckpointReply")(raw, err)
			var reply studio.WorkCheckpointReply
			if err := json.Unmarshal(raw, &reply); err != nil {
				t.Fatal(err)
			}
			return reply
		}
		prepare := func(body string) studio.WorkCheckpointReply {
			t.Helper()
			reply := decode(c.PrepareWorkCheckpoint(context.Background(), "", "k-api", "usage-reading", json.RawMessage(body), "form-session-1"))
			if reply.Preview == nil {
				t.Fatalf("no preview: %+v", reply)
			}
			return reply
		}
		confirm := func(form, extra string) studio.WorkCheckpointResult {
			t.Helper()
			body := `{"form":"` + form + `"` + extra + `}`
			valid(t, "workCheckpointConfirmRequest")(json.RawMessage(body), nil)
			reply := decode(c.ConfirmWorkCheckpoint(context.Background(), "", "k-api", "usage-reading", json.RawMessage(body), "form-session-1"))
			if reply.Result == nil {
				t.Fatalf("no result: %+v", reply)
			}
			return *reply.Result
		}
		return c, prepare, confirm
	}

	t.Run("refused until confirmed", func(t *testing.T) {
		_, prepare, confirm := setup(t)
		review := prepare(`{"route":"claude-opus-headless","spawnSuccessor":true}`)
		if !review.Preview.StrongerRoute || review.Preview.StrongerRouteWarning == "" {
			t.Fatalf("the review does not ask: %+v", review.Preview)
		}
		if res := confirm(review.Form, ""); res.Outcome != "refused" || !res.Retry || res.SuccessorLane != nil {
			t.Fatalf("unconfirmed: %+v", res)
		}
		if res := confirm(review.Form, `,"confirmStrongerRoute":true`); res.Outcome != "review_again" {
			t.Fatalf("a refused review was reused: %+v", res)
		}
		review = prepare(`{"route":"claude-opus-headless","spawnSuccessor":true}`)
		if res := confirm(review.Form, `,"confirmStrongerRoute":true`); res.Outcome != "done" || res.SuccessorLane == nil {
			t.Fatalf("confirmed: %+v", res)
		}
	})

	for name, body := range map[string]string{
		"weaker successor": `{"route":"claude-sonnet-headless","spawnSuccessor":true}`,
		"no successor":     `{"route":"claude-opus-headless"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, prepare, confirm := setup(t)
			review := prepare(body)
			if review.Preview.StrongerRoute || review.Preview.StrongerRouteWarning != "" {
				t.Fatalf("unexpected question: %+v", review.Preview)
			}
			if res := confirm(review.Form, ""); res.Outcome != "done" {
				t.Fatalf("confirm: %+v", res)
			}
		})
	}

	t.Run("parent changed since the review", func(t *testing.T) {
		c, prepare, confirm := setup(t)
		review := prepare(`{"route":"claude-sonnet-headless","spawnSuccessor":true}`)
		if err := c.SetParentModel("k-api", "claude-haiku-5-5"); err != nil {
			t.Fatal(err)
		}
		if res := confirm(review.Form, ""); res.Outcome != "review_again" || res.SuccessorLane != nil {
			t.Fatalf("a weaker parent: %+v", res)
		}
		if review = prepare(`{"route":"claude-sonnet-headless","spawnSuccessor":true}`); !review.Preview.StrongerRoute {
			t.Fatalf("the new review does not ask: %+v", review.Preview)
		}
	})
}

func TestWorkCheckpointAcceptsOnlyTheRoutesItNames(t *testing.T) {
	c := New(nil)
	c.SetHeadlessRoutes()
	prepare := func(body string) error {
		_, err := c.PrepareWorkCheckpoint(context.Background(), "", "k-api", "usage-reading", json.RawMessage(body), "form-session-1")
		return err
	}
	for body, accepted := range map[string]bool{
		`{"route":"primary"}`:                                    true,
		`{"route":"codex-high-a"}`:                               true,
		`{"route":"codex-headless"}`:                             true,
		`{"route":"cursor-grok"}`:                                false,
		`{"route":"claude-sonnet-high"}`:                         false,
		`{"route":"claude-opus-headless","spawnSuccessor":true}`: true,
		`{"route":"codex-headless","spawnSuccessor":true}`:       false,
		`{"route":"codex-high-a","spawnSuccessor":true}`:         false,
		`{"route":"primary","spawnSuccessor":true}`:              false,
	} {
		if err := prepare(body); (err == nil) != accepted {
			t.Errorf("%s: %v, want accepted %t", body, err, accepted)
		}
	}
}

func TestSchedulesAndSettingsContractAndGuards(t *testing.T) {
	c := New(nil)
	ts := httptest.NewServer(c.API())
	defer ts.Close()

	getRaw := func(path string) (*http.Response, []byte) {
		t.Helper()
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, raw
	}
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if form != "" {
			req.Header.Set("X-Keepgoing-Form", form)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, raw
	}

	resp, raw := getRaw("/schedules")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /schedules = %d %s", resp.StatusCode, raw)
	}
	valid(t, "schedulesDoc")(raw, nil)
	if strings.Contains(string(raw), "~/work/example-app") {
		t.Fatalf("GET /schedules leaked redacted workdir without identifiers=1: %s", raw)
	}

	resp, raw = getRaw("/schedules?identifiers=1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /schedules?identifiers=1 = %d %s", resp.StatusCode, raw)
	}
	valid(t, "schedulesDoc")(raw, nil)
	if !strings.Contains(string(raw), "~/work/example-app") {
		t.Fatalf("GET /schedules?identifiers=1 missing workdir: %s", raw)
	}

	resp, raw = postJSON("/schedules/prepare", `{"action":"enable","id":"nightly-audit","revision":"r1122334455667788"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /schedules/prepare = %d %s", resp.StatusCode, raw)
	}
	valid(t, "changeReply")(raw, nil)
	var schedPrep studio.ChangeReply
	if err := json.Unmarshal(raw, &schedPrep); err != nil || schedPrep.Preview == nil {
		t.Fatalf("schedule prepare missing preview: %s", raw)
	}
	resp, raw = postJSON("/schedules/confirm", `{"action":"enable","id":"nightly-audit"}`, schedPrep.Preview.Form)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /schedules/confirm = %d %s", resp.StatusCode, raw)
	}
	valid(t, "changeReply")(raw, nil)
	if !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("schedule confirm = %s", raw)
	}

	resp, raw = getRaw("/settings")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /settings = %d %s", resp.StatusCode, raw)
	}
	valid(t, "settingsDoc")(raw, nil)
	if !strings.Contains(string(raw), `"canEdit":true`) || !strings.Contains(string(raw), `"canRequest":true`) {
		t.Fatalf("local settings missing canEdit/canRequest: %s", raw)
	}

	resp, raw = postJSON("/settings/prepare", `{"action":"set_quiet_notifications","enabled":true}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /settings/prepare = %d %s", resp.StatusCode, raw)
	}
	valid(t, "changeReply")(raw, nil)
	var setPrep studio.ChangeReply
	if err := json.Unmarshal(raw, &setPrep); err != nil || setPrep.Preview == nil {
		t.Fatalf("settings prepare missing preview: %s", raw)
	}
	resp, raw = postJSON("/settings/confirm", `{"action":"set_quiet_notifications"}`, setPrep.Preview.Form)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /settings/confirm = %d %s", resp.StatusCode, raw)
	}
	valid(t, "changeReply")(raw, nil)
	if !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("settings confirm = %s", raw)
	}

	c.SetChanges("remote")
	resp, raw = getRaw("/schedules?identifiers=1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remote GET /schedules = %d", resp.StatusCode)
	}
	valid(t, "schedulesDoc")(raw, nil)
	if strings.Contains(string(raw), `"identifiers":true`) || strings.Contains(string(raw), "~/work/example-app") {
		t.Fatalf("remote schedules must force identifiers=false: %s", raw)
	}
	resp, raw = getRaw("/settings?identifiers=1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("remote GET /settings = %d", resp.StatusCode)
	}
	valid(t, "settingsDoc")(raw, nil)
	if !strings.Contains(string(raw), `"remote":true`) || !strings.Contains(string(raw), `"canEdit":false`) || !strings.Contains(string(raw), `"canRequest":false`) {
		t.Fatalf("remote settings must withhold editing and identifiers: %s", raw)
	}
	resp, _ = postJSON("/schedules/prepare", `{"action":"disable","id":"morning-digest"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote schedule prepare = %d, want 403", resp.StatusCode)
	}
	resp, _ = postJSON("/settings/prepare", `{"action":"set_browser_notifications","enabled":true}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote settings prepare = %d, want 403", resp.StatusCode)
	}

	c.SetChanges("controls")
	resp, _ = postJSON("/schedules/prepare", `{"action":"disable","id":"morning-digest"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("controls-only schedule prepare = %d, want 403", resp.StatusCode)
	}
	resp, _ = postJSON("/settings/prepare", `{"action":"set_browser_notifications","enabled":true}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("controls-only settings prepare = %d, want 403", resp.StatusCode)
	}
}

func TestRoutesAndApprovalsContractAndGuards(t *testing.T) {
	c := New(nil)
	c.SetApprovalsState("pending")
	srv := httptest.NewServer(c.API())
	defer srv.Close()

	getRaw := func(path string) (*http.Response, []byte) {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, raw
	}
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		if form != "" {
			req.Header.Set("X-Keepgoing-Form", form)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, raw
	}

	resp, raw := getRaw("/routes")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /routes = %d %s", resp.StatusCode, raw)
	}
	valid(t, "routes")(raw, nil)
	if strings.Contains(string(raw), "claude-opus-a") || strings.Contains(string(raw), "claude-pro-a") {
		t.Fatalf("GET /routes leaked identifiers without identifiers=1: %s", raw)
	}

	resp, raw = getRaw("/routes?identifiers=1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /routes?identifiers=1 = %d %s", resp.StatusCode, raw)
	}
	valid(t, "routes")(raw, nil)
	if !strings.Contains(string(raw), "claude-opus-a") {
		t.Fatalf("GET /routes?identifiers=1 missing route id: %s", raw)
	}

	resp, raw = getRaw("/routes/preview?scope=standard&limited=1&host=chat")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /routes/preview = %d %s", resp.StatusCode, raw)
	}
	valid(t, "routesPreview")(raw, nil)
	if !strings.Contains(string(raw), `"outcome":"switched"`) || !strings.Contains(string(raw), `"winnerRank":2`) {
		t.Fatalf("unexpected preview result: %s", raw)
	}
	resp, _ = getRaw("/routes/preview?scope=bogus")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid scope = %d, want 400", resp.StatusCode)
	}
	resp, _ = getRaw("/routes/preview?scope=loop&loop=missing")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown loop preview = %d, want 404", resp.StatusCode)
	}

	resp, raw = postJSON("/routes/prepare", `{"action":"timing_off"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /routes/prepare = %d %s", resp.StatusCode, raw)
	}
	valid(t, "changeReply")(raw, nil)
	var rPrep studio.ChangeReply
	if err := json.Unmarshal(raw, &rPrep); err != nil || rPrep.Preview == nil {
		t.Fatalf("routes prepare missing preview: %s", raw)
	}
	resp, raw = postJSON("/routes/confirm", `{"action":"timing_off"}`, rPrep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("POST /routes/confirm = %d %s", resp.StatusCode, raw)
	}
	valid(t, "changeReply")(raw, nil)

	resp, raw = getRaw("/approvals")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /approvals = %d %s", resp.StatusCode, raw)
	}
	valid(t, "approvals")(raw, nil)
	if !strings.Contains(string(raw), `"presenceAvailable":true`) {
		t.Fatalf("GET /approvals missing presenceAvailable: %s", raw)
	}
	if strings.Contains(string(raw), "thr_example_handoff_01") {
		t.Fatalf("GET /approvals leaked targetThread without identifiers=1")
	}

	c.SetPresence(false, "No helper.")
	resp, raw = postJSON("/approvals/prepare", `{"kind":"local_claim","action":"approve","key":"k-site","digest":"2222222222222222222222222222222222222222222222222222222222222222"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) {
		t.Fatalf("grant without presence must fail closed, got %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/approvals/prepare", `{"kind":"local_claim","action":"approve","key":"k-batch","digest":"3333333333333333333333333333333333333333333333333333333333333333"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("withdraw without presence must succeed, got %d %s", resp.StatusCode, raw)
	}
	var wPrep studio.ChangeReply
	if err := json.Unmarshal(raw, &wPrep); err != nil || wPrep.Preview == nil {
		t.Fatalf("withdraw prepare missing preview: %s", raw)
	}
	resp, raw = postJSON("/approvals/confirm", `{"kind":"local_claim","action":"approve","key":"k-batch","digest":"3333333333333333333333333333333333333333333333333333333333333333"}`, wPrep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("withdraw confirm = %d %s", resp.StatusCode, raw)
	}

	c.SetChanges("remote")
	resp, raw = getRaw("/routes?identifiers=1")
	if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), `"identifiers":true`) {
		t.Fatalf("remote routes must force identifiers=false: %d %s", resp.StatusCode, raw)
	}
	resp, _ = getRaw("/approvals")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote GET /approvals = %d, want 403", resp.StatusCode)
	}
	resp, _ = postJSON("/routes/prepare", `{"action":"timing_on"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote POST /routes/prepare = %d, want 403", resp.StatusCode)
	}
	resp, _ = postJSON("/approvals/prepare", `{"kind":"handoff","action":"approve","id":"hr-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote POST /approvals/prepare = %d, want 403", resp.StatusCode)
	}
}

func TestWorkLanesThatNeedAPersonAreNeverQuiet(t *testing.T) {
	c := New(nil)
	raw, err := c.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var snap studio.Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	old := 0
	for _, it := range snap.Work.Items {
		for _, l := range it.Lanes {
			if l.LastAt == nil || time.Since(*l.LastAt) < fixtureQuietAfter {
				continue
			}
			needs := !l.Stale && (l.State == "error" || l.State == "unknown" || l.State == "no_handoff" || l.State == "failed")
			if needs {
				old++
			}
			if needs && l.Quiet {
				t.Errorf("lane %s in %s needs a person but is quiet", l.ID, it.Loop)
			}
		}
	}
	if old == 0 {
		t.Fatal("the fixture has no old lane that needs a person")
	}
}

func TestMoveToAnotherProviderListsChoicesAndConfirmsOnlyTheReviewedPick(t *testing.T) {
	c := New(nil)
	opts := change(t)(c.Prepare(ctx, "", "k-docs", json.RawMessage(`{"action":"move_to_options"}`), form(t, c)))
	if opts.MoveChoices == nil || opts.MoveChoices.Current.Provider != "claude-code" || len(opts.MoveChoices.Providers) != 2 {
		t.Fatalf("choices = %+v", opts)
	}
	if r := change(t)(c.Prepare(ctx, "", "k-api", json.RawMessage(`{"action":"move_to_options"}`), form(t, c))); r.Result == nil || r.Result.Outcome != "refused" {
		t.Errorf("a loop not offered move_to gave choices: %+v", r)
	}
	if r := change(t)(c.Prepare(ctx, "", "k-docs", json.RawMessage(`{"action":"move_to","provider":"claude-code","model":"claude-opus-5-5","reasoning":"high"}`), form(t, c))); r.Result == nil || !strings.Contains(r.Result.Text, "already on claude-code") {
		t.Errorf("same provider: %+v", r)
	}
	if r := change(t)(c.Prepare(ctx, "", "k-docs", json.RawMessage(`{"action":"move_to","provider":"codex","model":"example-codex-model"}`), form(t, c))); r.Result == nil || !strings.Contains(r.Result.Text, "Pick an effort") {
		t.Errorf("missing effort: %+v", r)
	}
	if _, err := c.Prepare(ctx, "", "k-docs", json.RawMessage(`{"action":"move_to","provider":"codex","model":"example-codex-model","effort":"high"}`), form(t, c)); err == nil {
		t.Error("an unknown field was accepted")
	}
	pick := `{"action":"move_to","provider":"codex","model":"example-codex-model","reasoning":"high"}`
	p := change(t)(c.Prepare(ctx, "", "k-docs", json.RawMessage(pick), form(t, c)))
	if p.Preview == nil || p.Preview.Title != "Move example-docs to codex?" {
		t.Fatalf("preview = %+v", p)
	}
	other := `{"action":"move_to","provider":"codex","model":"example-codex-model","reasoning":"low"}`
	if r := change(t)(c.Confirm(ctx, "", "k-docs", json.RawMessage(other), p.Preview.Form)); r.Result.Outcome != "review_again" {
		t.Errorf("a different pick confirmed: %+v", r.Result)
	}
	p = change(t)(c.Prepare(ctx, "", "k-docs", json.RawMessage(pick), form(t, c)))
	if r := change(t)(c.Confirm(ctx, "", "k-docs", json.RawMessage(pick), p.Preview.Form)); r.Result.Outcome != "done" {
		t.Fatalf("confirm: %+v", r.Result)
	}
	var s studio.Snapshot
	_ = json.Unmarshal(valid(t, "snapshot")(c.Snapshot(ctx)), &s)
	i := slices.IndexFunc(s.Loops, func(l studio.Loop) bool { return l.Key == "k-docs" })
	if w := s.Loops[i].MoveWaiting; w == nil || w.Route != "move-codex-example" {
		t.Errorf("waiting = %+v", w)
	}
	c.SetPerson(false)
	if r := change(t)(c.Prepare(ctx, "", "k-docs", json.RawMessage(`{"action":"move_to_options"}`), form(t, c))); r.Result == nil || r.Result.Outcome != "refused" {
		t.Errorf("choices without a person: %+v", r)
	}
}

func TestRenewPersonMovesIsAPersonsAndResetsTheCount(t *testing.T) {
	c := New(nil)
	body := json.RawMessage(`{"action":"renew_person_moves"}`)
	p := change(t)(c.Prepare(ctx, "", "k-api", body, form(t, c)))
	if p.Preview == nil || p.Preview.Confirm != "Renew" {
		t.Fatalf("prepare = %+v", p)
	}
	if r := change(t)(c.Confirm(ctx, "", "k-api", body, p.Preview.Form)); r.Result.Outcome != "done" {
		t.Fatalf("confirm = %+v", r.Result)
	}
	var s studio.Snapshot
	_ = json.Unmarshal(valid(t, "snapshot")(c.Snapshot(ctx)), &s)
	i := slices.IndexFunc(s.Loops, func(l studio.Loop) bool { return l.Key == "k-api" })
	if pm := s.Loops[i].PersonMoves; pm == nil || pm.Used != 0 || pm.Renewals != 1 {
		t.Errorf("after renewal = %+v", pm)
	}
	c.SetPerson(false)
	if r := change(t)(c.Prepare(ctx, "", "k-api", body, form(t, c))); r.Result == nil || r.Result.Outcome != "refused" {
		t.Errorf("renewal without a person: %+v", r)
	}
	if _, err := c.Prepare(ctx, "", "k-api", json.RawMessage(`{"action":"renew_person_moves","used":0}`), form(t, c)); err == nil {
		t.Error("an unknown field was accepted")
	}
}

func TestLongNamesFixtureMatchesTheContract(t *testing.T) {
	c := New(nil)
	c.LongNames()
	raw := valid(t, "snapshot")(c.Snapshot(ctx))
	if !strings.Contains(string(raw), "Customer onboarding documentation refresh") {
		t.Fatalf("snapshot has no long-named loop:\n%s", raw)
	}
}

func TestRouteAddReviewNamesARouteWithNoModel(t *testing.T) {
	c := New(time.Now)
	loop := &fixtureLoopRouteConfig{mode: "own", ownRoutes: []fixtureStandardRoute{{id: "own-1", provider: "claude-code", providerName: "Claude Code", account: "acct-1", accountLabel: "claude-a"}}}
	rt := fixtureStandardRoute{id: "own-2", provider: "claude-code", providerName: "Claude Code", model: "example-model", account: "acct-2", accountLabel: "claude-b", group: "claude-pro-b"}
	_, _, _, lines := c.routeAddPreviewLocked(studio.RouteActionRequest{}, loop, "Example loop", rt, 0)
	if len(lines) < 2 || len(lines[1]) != 1 || lines[1][0].T != "Order before: 1. Claude Code · the CLI's default model on claude-a." {
		t.Fatalf("order before = %+v", lines)
	}
}

func TestWorkNewOptionsAndFieldRefusals(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	get := func(path string) (*http.Response, []byte) {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}
	prepare := func(body string) studio.WorkNewReply {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/work/new/prepare", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", "form-session-1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		valid(t, "workNewReply")(raw, nil)
		var rep studio.WorkNewReply
		if err := json.Unmarshal(raw, &rep); err != nil {
			t.Fatal(err)
		}
		return rep
	}

	resp, raw := get("/work/new/options?parent=k-api")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("options: %d %s", resp.StatusCode, raw)
	}
	valid(t, "workNewOptions")(raw, nil)
	var opts studio.WorkNewOptions
	if err := json.Unmarshal(raw, &opts); err != nil || len(opts.Repositories) != 2 || opts.Repositories[0].Path != "/workspace/example-api" {
		t.Fatalf("options: %v %s", err, raw)
	}
	if resp, _ := get("/work/new/options?parent=k-missing"); resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown parent = %d", resp.StatusCode)
	}

	rep := prepare(`{"kind":"lane","parent":"k-api","repo":"/workspace/example-api-site","branch":"lane/site","brief":"Fix the site."}`)
	if rep.Preview == nil || rep.Preview.Base != "origin/trunk" {
		t.Fatalf("default base from repository: %+v", rep)
	}
	for field, body := range map[string]string{
		"repo":   `{"kind":"lane","parent":"k-api","repo":"/workspace/elsewhere","branch":"lane/x","brief":"x"}`,
		"base":   `{"kind":"lane","parent":"k-api","repo":"/workspace/example-api","base":"bad..ref","branch":"lane/x","brief":"x"}`,
		"branch": `{"kind":"lane","parent":"k-api","repo":"/workspace/example-api","branch":"has space","brief":"x"}`,
		"brief":  `{"kind":"lane","parent":"k-api","repo":"/workspace/example-api","branch":"lane/x","brief":" "}`,
		"parent": `{"kind":"lane","parent":"k-paused","repo":"/workspace/example-paused","branch":"lane/x","brief":"x"}`,
	} {
		rep := prepare(body)
		if rep.Result == nil || rep.Result.Outcome != "refused" || rep.Result.Field != field {
			t.Fatalf("%s: %+v", field, rep.Result)
		}
	}

	c.SetPerson(false)
	if resp, _ := get("/work/new/options?parent=k-api"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-person options = %d", resp.StatusCode)
	}
}

func TestPrepareRoutesAddValidationParity(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	post := func(t *testing.T, payload map[string]any) (int, studio.ChangeReply, string) {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/routes/prepare", strings.NewReader(string(b)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", "form-session-1")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var rep studio.ChangeReply
		_ = json.Unmarshal(raw, &rep)
		return resp.StatusCode, rep, string(raw)
	}

	badRequests := []struct {
		name string
		body map[string]any
	}{
		{"account > 64 bytes", map[string]any{"action": "add", "account": strings.Repeat("a", 65), "model": "example-model", "limit": "pool-a", "behavior": "headless"}},
		{"model > 128 bytes", map[string]any{"action": "add", "account": "acct-1", "model": strings.Repeat("m", 129), "limit": "pool-a", "behavior": "headless"}},
		{"effort > 64 bytes", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "effort": strings.Repeat("e", 65), "limit": "pool-a", "behavior": "headless"}},
		{"limit > 128 bytes", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "limit": strings.Repeat("l", 129), "behavior": "headless"}},
		{"negative at", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "limit": "pool-a", "behavior": "headless", "at": -1}},
	}
	for _, tc := range badRequests {
		code, _, raw := post(t, tc.body)
		if code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400 (%s)", tc.name, code, raw)
		}
	}

	refusedCases := []struct {
		name string
		body map[string]any
	}{
		{"leading hyphen model", map[string]any{"action": "add", "account": "acct-1", "model": "-model", "limit": "pool-a", "behavior": "headless"}},
		{"slash in limit", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "limit": "pool/a", "behavior": "headless"}},
		{"space in model", map[string]any{"action": "add", "account": "acct-1", "model": "claude sonnet", "limit": "pool-a", "behavior": "headless"}},
		{"control char in model", map[string]any{"action": "add", "account": "acct-1", "model": "\x07model", "limit": "pool-a", "behavior": "headless"}},
		{"format char in model", map[string]any{"action": "add", "account": "acct-1", "model": "claude\u200bsonnet", "limit": "pool-a", "behavior": "headless"}},
		{"leading hyphen effort", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "effort": "-high", "limit": "pool-a", "behavior": "headless"}},
		{"slash in effort", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "effort": "a/b", "limit": "pool-a", "behavior": "headless"}},
		{"control char in effort", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "effort": "high\u200b", "limit": "pool-a", "behavior": "headless"}},
		{"unknown codex effort", map[string]any{"action": "add", "account": "acct-3", "model": "gpt-5.3-codex", "effort": "extreme", "limit": "pool-a", "behavior": "headless"}},
		{"unknown effort on a loop's own list", map[string]any{"action": "add", "loop": "k-batch", "account": "acct-1", "model": "example-model", "effort": "minimal", "limit": "pool-a", "behavior": "headless"}},
		{"limit invalid char @", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "limit": "bad@limit", "behavior": "headless"}},
		{"limit invalid char :", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "limit": "bad:limit", "behavior": "headless"}},
		{"at above len+1", map[string]any{"action": "add", "account": "acct-1", "model": "example-model", "limit": "pool-a", "behavior": "headless", "at": 6}},
		{"loop at above len+1", map[string]any{"action": "add", "loop": "k-batch", "account": "acct-1", "model": "example-model", "limit": "pool-a", "behavior": "headless", "at": 2}},
	}
	for _, tc := range refusedCases {
		code, rep, raw := post(t, tc.body)
		if code != http.StatusOK || rep.Result == nil || rep.Result.Outcome != "refused" {
			t.Errorf("%s: got %d %s, want refused", tc.name, code, raw)
		}
	}

	validCases := []struct {
		name string
		body map[string]any
	}{
		{"128-byte model, highest effort, 128-byte limit, at=5", map[string]any{"action": "add", "account": "acct-1", "model": strings.Repeat("m", 128), "effort": "max", "limit": strings.Repeat("l", 128), "behavior": "headless", "at": 5}},
		{"model with @ and +, leading-hyphen limit", map[string]any{"action": "add", "account": "acct-1", "model": "claude-sonnet-4-5@20250929+v1", "limit": "-pool_a.1", "behavior": "headless", "at": 1}},
		{"loop own list at=1", map[string]any{"action": "add", "loop": "k-batch", "account": "acct-3", "model": "gpt-5.3-codex", "limit": "codex-plus-a", "behavior": "headless", "at": 1}},
	}
	for _, tc := range validCases {
		code, rep, raw := post(t, tc.body)
		if code != http.StatusOK || rep.Preview == nil || rep.Preview.Form == "" {
			t.Errorf("%s: got %d %s, want preview", tc.name, code, raw)
		}
	}

	const model = "example-org/example-model"
	for _, tc := range []struct {
		name string
		loop string
	}{
		{"standard", ""},
		{"own list", "k-batch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, rep, raw := post(t, map[string]any{"action": "add", "loop": tc.loop, "account": "acct-1", "model": model, "limit": "pool-a", "behavior": "headless", "at": 1})
			if code != http.StatusOK || rep.Preview == nil || rep.Preview.Form == "" {
				t.Fatalf("expected preview, got %d %s", code, raw)
			}
			if !slices.ContainsFunc(rep.Preview.Lines, func(line []studio.TextPart) bool {
				return len(line) == 1 && strings.HasPrefix(line[0].T, "Model: "+model+". ")
			}) {
				t.Fatalf("missing model %q in preview lines: %+v", model, rep.Preview.Lines)
			}
			body, err := json.Marshal(studio.RouteActionRequest{Action: "add", Loop: tc.loop})
			if err != nil {
				t.Fatal(err)
			}
			reply := change(t)(c.ConfirmRoutes(ctx, "", body, rep.Preview.Form))
			if reply.Result == nil || reply.Result.Outcome != "done" {
				t.Fatalf("confirm: %+v", reply)
			}
			var doc studio.RoutesDoc
			if err := json.Unmarshal(valid(t, "routes")(c.Routes(ctx, false)), &doc); err != nil {
				t.Fatal(err)
			}
			if tc.loop == "" {
				if len(doc.Standard.Routes) == 0 || doc.Standard.Routes[0].Model != model {
					t.Fatalf("standard routes: %+v", doc.Standard.Routes)
				}
				return
			}
			for _, loop := range doc.Loops {
				if loop.Key == tc.loop && loop.Mode == "own" && len(loop.Routes) > 0 && loop.Routes[0].Model == model {
					return
				}
			}
			t.Fatalf("missing %q in %s own list", model, tc.loop)
		})
	}
}

func TestAccountRemoveLifecycle(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", form)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}

	c.SetRemoveRegistryIncomplete(true)
	resp, raw := postJSON("/accounts/prepare", `{"action":"remove","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare remove = %d %s", resp.StatusCode, raw)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("expected remove preview, got %s", raw)
	}
	if prep.Preview.Action != "remove" || prep.Preview.Key != "acct-1" || prep.Preview.Confirm == "" || prep.Preview.Form == "" {
		t.Fatalf("unexpected remove preview: %+v", prep.Preview)
	}
	if len(prep.Preview.Caveats) != 2 {
		t.Fatalf("expected 2 caveats (loop refs + incomplete registry), got %v in %+v", prep.Preview.Caveats, prep.Preview.Lines)
	}
	if !strings.Contains(string(raw), "example-api, example-docs") || !strings.Contains(string(raw), "full loop registry") {
		t.Fatalf("expected loop-ref and registry caveats in %s", raw)
	}
	c.SetRemoveRegistryIncomplete(false)

	resp, _ = postJSON("/accounts/confirm", `{"action":"remove","account":"acct-1"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("confirm with extra account field = %d, want 400", resp.StatusCode)
	}

	c.SetRemoveGuard("Account check is in progress. Try again in a moment.")
	resp, raw = postJSON("/accounts/confirm", `{"action":"remove"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) || !strings.Contains(string(raw), `"retry":true`) {
		t.Fatalf("check-guard refusal on confirm = %d %s", resp.StatusCode, raw)
	}
	resp, raw = postJSON("/accounts/prepare", `{"action":"remove","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) || !strings.Contains(string(raw), `"retry":true`) {
		t.Fatalf("check-guard refusal on prepare = %d %s", resp.StatusCode, raw)
	}
	c.SetRemoveGuard("")

	resp, raw = postJSON("/accounts/prepare", `{"action":"remove","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("re-prepare remove = %d %s", resp.StatusCode, raw)
	}
	prep = studio.ChangeReply{}
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("expected remove preview, got %s", raw)
	}
	if len(prep.Preview.Caveats) != 1 {
		t.Fatalf("expected 1 loop-ref caveat, got %v", prep.Preview.Caveats)
	}

	_, driftPrepRaw := postJSON("/accounts/prepare", `{"action":"set_account_reserve","account":"acct-2","reservePercent":25}`, "form-session-1")
	var driftPrep studio.ChangeReply
	_ = json.Unmarshal(driftPrepRaw, &driftPrep)
	_, _ = postJSON("/accounts/confirm", `{"action":"set_account_reserve"}`, driftPrep.Preview.Form)

	resp, raw = postJSON("/accounts/confirm", `{"action":"remove"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"review_again"`) || !strings.Contains(string(raw), `"retry":true`) {
		t.Fatalf("revision drift confirm = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"remove","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare remove after drift = %d %s", resp.StatusCode, raw)
	}
	prep = studio.ChangeReply{}
	_ = json.Unmarshal(raw, &prep)

	resp, raw = postJSON("/accounts/confirm", `{"action":"remove"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("confirm remove = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/confirm", `{"action":"remove"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"review_again"`) || !strings.Contains(string(raw), `"retry":true`) {
		t.Fatalf("replay confirm = %d %s", resp.StatusCode, raw)
	}

	resp, _ = postJSON("/accounts/prepare", `{"action":"remove","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("removed account prepare = %d, want 404", resp.StatusCode)
	}

	for _, tc := range []struct {
		name    string
		person  bool
		changes string
	}{
		{"non-person", false, "all"},
		{"controls-only", true, "controls"},
		{"read-only", true, "off"},
		{"remote", true, "remote"},
	} {
		c.SetPerson(tc.person)
		c.SetChanges(tc.changes)
		resp, _ = postJSON("/accounts/prepare", `{"action":"remove","account":"acct-2"}`, "form-session-1")
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s prepare remove = %d, want 403", tc.name, resp.StatusCode)
		}
	}
}

func TestAccountConnectLabelByteLimit(t *testing.T) {
	c := New(nil)
	prepare := func(label string) studio.ChangeReply {
		t.Helper()
		body := fmt.Sprintf(`{"action":"connect_another_account","provider":"codex","label":%q}`, label)
		raw, err := c.PrepareAccount(context.Background(), "", json.RawMessage(body), c.form)
		if err != nil {
			t.Fatal(err)
		}
		var reply studio.ChangeReply
		if err := json.Unmarshal(raw, &reply); err != nil {
			t.Fatal(err)
		}
		return reply
	}
	accounts := func() string {
		t.Helper()
		raw, err := json.Marshal(c.accounts)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}

	label := strings.Repeat("ก", 40)
	accepted := prepare(label)
	if accepted.Preview == nil || c.pending[accepted.Preview.Form].label != label {
		t.Fatalf("120-byte label did not produce a matching review: %+v", accepted)
	}
	before, nextForm := accounts(), c.nextForm
	rejected := prepare(label + "a")
	if rejected.Preview != nil || rejected.Connect != nil || rejected.Result == nil || rejected.Result.Outcome != "refused" || !strings.Contains(rejected.Result.Text, "120 UTF-8 bytes") {
		t.Fatalf("121-byte label should be refused with the byte limit: %+v", rejected.Result)
	}
	if accounts() != before || c.nextForm != nextForm || len(c.pending) != 1 || c.pending[accepted.Preview.Form].label != label || len(c.connectAttempts) != 0 {
		t.Fatal("refused label changed accounts, reviews or sign-in attempts")
	}
}

func TestAccountConnectFlowAndGuards(t *testing.T) {
	c := New(nil)
	srv := httptest.NewServer(c.API())
	defer srv.Close()

	postJSON := func(path, body, form string) (*http.Response, []byte) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if form != "" {
			req.Header.Set("X-Keepgoing-Form", form)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp, raw
	}

	snapRaw, err := c.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	var snap studio.Snapshot
	if err := json.Unmarshal(snapRaw, &snap); err != nil {
		t.Fatalf("unmarshal snapshot: %v", err)
	}
	if len(snap.Accounts.ConnectProviders) != 2 || snap.Accounts.ConnectProviders[0] != "claude-code" || snap.Accounts.ConnectProviders[1] != "codex" {
		t.Fatalf("default connectProviders = %v, want [claude-code codex]", snap.Accounts.ConnectProviders)
	}

	resp, raw := postJSON("/accounts/prepare", `{"action":"connect_another_account","provider":"codex","label":"   "}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) {
		t.Fatalf("empty label prepare = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"connect_another_account","provider":"codex","label":"codex-a"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) || !strings.Contains(string(raw), "already exists") {
		t.Fatalf("duplicate label prepare = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"connect_another_account","provider":"unknown","label":"work-codex"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) {
		t.Fatalf("unknown provider prepare = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"connect_another_account","provider":"codex","label":"work-codex"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("valid prepare = %d %s", resp.StatusCode, raw)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("decode preview: %v %s", err, raw)
	}
	if prep.Preview.Action != "connect_another_account" || prep.Preview.Key != "codex" || prep.Preview.AttemptID == "" {
		t.Fatalf("unexpected preview: %+v", prep.Preview)
	}
	if len(prep.Preview.Caveats) != 1 {
		t.Fatalf("expected duplicate-provider caveat, got %v", prep.Preview.Caveats)
	}

	resp, raw = postJSON("/accounts/confirm", `{"action":"connect_another_account"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("confirm connect = %d %s", resp.StatusCode, raw)
	}
	var conf studio.ChangeReply
	if err := json.Unmarshal(raw, &conf); err != nil || conf.Connect == nil {
		t.Fatalf("decode confirm: %v %s", err, raw)
	}
	if conf.Connect.ID != prep.Preview.AttemptID || conf.Connect.Provider != "codex" || conf.Connect.State != "waiting" || conf.Connect.AuthorizationURL == "" {
		t.Fatalf("unexpected connect reply: %+v", conf.Connect)
	}

	resp, raw = postJSON("/accounts/reauth/status", fmt.Sprintf(`{"account":"acct-3","attemptId":%q}`, conf.Connect.ID), "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) {
		t.Fatalf("connect attempt must be isolated from reauth status: %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/connect/status", fmt.Sprintf(`{"provider":"codex","attemptId":%q}`, conf.Connect.ID), "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"state":"waiting"`) {
		t.Fatalf("connect status waiting = %d %s", resp.StatusCode, raw)
	}

	if err := c.CompleteConnect(conf.Connect.ID); err != nil {
		t.Fatalf("CompleteConnect: %v", err)
	}
	resp, raw = postJSON("/accounts/connect/status", fmt.Sprintf(`{"provider":"codex","attemptId":%q}`, conf.Connect.ID), "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"state":"connected"`) || !strings.Contains(string(raw), `"connectedAccountId":"acct-`) {
		t.Fatalf("connect status connected = %d %s", resp.StatusCode, raw)
	}

	snapRaw, _ = c.Snapshot(context.Background())
	_ = json.Unmarshal(snapRaw, &snap)
	foundNew := false
	for _, a := range snap.Accounts.Items {
		if a.Label == "work-codex" && a.Provider == "codex" {
			foundNew = true
		}
	}
	if !foundNew {
		t.Fatalf("newly connected account work-codex not found in snapshot")
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"connect_another_account","provider":"claude-code","label":"work-claude"}`, "form-session-1")
	prep = studio.ChangeReply{}
	_ = json.Unmarshal(raw, &prep)
	resp, raw = postJSON("/accounts/confirm", `{"action":"connect_another_account"}`, prep.Preview.Form)
	conf = studio.ChangeReply{}
	_ = json.Unmarshal(raw, &conf)
	resp, raw = postJSON("/accounts/connect/cancel", fmt.Sprintf(`{"provider":"claude-code","attemptId":%q}`, conf.Connect.ID), "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"state":"cancelled"`) {
		t.Fatalf("connect cancel = %d %s", resp.StatusCode, raw)
	}

	for _, tc := range []struct {
		name    string
		person  bool
		changes string
	}{
		{"non-person", false, "all"},
		{"controls-only", true, "controls"},
		{"read-only", true, "off"},
		{"remote", true, "remote"},
	} {
		c.SetPerson(tc.person)
		c.SetChanges(tc.changes)
		resp, _ = postJSON("/accounts/prepare", `{"action":"connect_another_account","provider":"codex","label":"blocked-label"}`, "form-session-1")
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s prepare connect = %d, want 403", tc.name, resp.StatusCode)
		}
		resp, _ = postJSON("/accounts/connect/status", fmt.Sprintf(`{"provider":"claude-code","attemptId":%q}`, conf.Connect.ID), "form-session-1")
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s connect status = %d, want 403", tc.name, resp.StatusCode)
		}
		resp, _ = postJSON("/accounts/connect/cancel", fmt.Sprintf(`{"provider":"claude-code","attemptId":%q}`, conf.Connect.ID), "form-session-1")
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s connect cancel = %d, want 403", tc.name, resp.StatusCode)
		}
	}
}

func TestAccountPauseAndResumeUsageUpdatesLifecycle(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 1, 1, 12, 0, 0, 0, time.UTC) })
	srv := httptest.NewServer(c.API())
	defer srv.Close()
	postJSON := func(path, body, form string) (*http.Response, []byte) {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Keepgoing-Form", form)
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, b
	}
	readAccount := func(id string) studio.Account {
		t.Helper()
		raw, err := c.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		schema, err := contract.Load()
		if err != nil {
			t.Fatal(err)
		}
		if err := schema.Validate("snapshot", raw); err != nil {
			t.Fatalf("snapshot schema invalid: %v", err)
		}
		var snap studio.Snapshot
		if err := json.Unmarshal(raw, &snap); err != nil {
			t.Fatal(err)
		}
		for _, a := range snap.Accounts.Items {
			if a.ID == id {
				return a
			}
		}
		t.Fatalf("account %s not found", id)
		return studio.Account{}
	}

	before := readAccount("acct-1")
	if before.ObservedAt == nil || len(before.Windows) == 0 {
		t.Fatalf("expected acct-1 to have saved windows and timestamp: %+v", before)
	}

	resp, raw := postJSON("/accounts/prepare", `{"action":"pause_usage_updates","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare pause = %d %s", resp.StatusCode, raw)
	}
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("expected pause preview, got %s", raw)
	}
	if prep.Preview.Action != "pause_usage_updates" || prep.Preview.Key != "acct-1" || prep.Preview.Title != "Pause automatic usage updates?" || prep.Preview.Confirm != "Pause usage updates" || prep.Preview.Form == "" {
		t.Fatalf("unexpected pause preview: %+v", prep.Preview)
	}

	resp, _ = postJSON("/accounts/confirm", `{"action":"pause_usage_updates","account":"acct-1"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("confirm with extra account field = %d, want 400", resp.StatusCode)
	}

	_, driftPrepRaw := postJSON("/accounts/prepare", `{"action":"set_account_reserve","account":"acct-2","reservePercent":25}`, "form-session-1")
	var driftPrep studio.ChangeReply
	_ = json.Unmarshal(driftPrepRaw, &driftPrep)
	_, _ = postJSON("/accounts/confirm", `{"action":"set_account_reserve"}`, driftPrep.Preview.Form)

	resp, raw = postJSON("/accounts/confirm", `{"action":"pause_usage_updates"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"review_again"`) || !strings.Contains(string(raw), `"retry":true`) {
		t.Fatalf("revision drift confirm = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"pause_usage_updates","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("re-prepare pause = %d %s", resp.StatusCode, raw)
	}
	prep = studio.ChangeReply{}
	_ = json.Unmarshal(raw, &prep)

	resp, raw = postJSON("/accounts/confirm", `{"action":"pause_usage_updates"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) || !strings.Contains(string(raw), "Automatic usage updates paused. Saved evidence retains its time.") {
		t.Fatalf("confirm pause = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/confirm", `{"action":"pause_usage_updates"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"review_again"`) || !strings.Contains(string(raw), `"retry":true`) {
		t.Fatalf("replay confirm = %d %s", resp.StatusCode, raw)
	}

	paused := readAccount("acct-1")
	if paused.Updates == nil || paused.Updates.State != "off" || paused.Updates.Label != "paused" || paused.Updates.Action != "keep_usage_updated" {
		t.Fatalf("paused updates = %+v", paused.Updates)
	}
	if paused.ObservedAt == nil || !paused.ObservedAt.Equal(*before.ObservedAt) || len(paused.Windows) != len(before.Windows) {
		t.Fatalf("saved evidence changed on pause: before=%+v after=%+v", before, paused)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"pause_usage_updates","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"refused"`) {
		t.Fatalf("prepare pause on already-paused account = %d %s", resp.StatusCode, raw)
	}

	resp, raw = postJSON("/accounts/prepare", `{"action":"keep_usage_updated","account":"acct-1"}`, "form-session-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("prepare keep_usage_updated = %d %s", resp.StatusCode, raw)
	}
	prep = studio.ChangeReply{}
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("expected keep_usage_updated preview, got %s", raw)
	}
	resp, raw = postJSON("/accounts/confirm", `{"action":"keep_usage_updated"}`, prep.Preview.Form)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"outcome":"done"`) {
		t.Fatalf("confirm keep_usage_updated = %d %s", resp.StatusCode, raw)
	}
	resumed := readAccount("acct-1")
	if resumed.Updates == nil || resumed.Updates.State != "running" {
		t.Fatalf("resumed updates = %+v, want state running", resumed.Updates)
	}

	resp, _ = postJSON("/accounts/prepare", `{"action":"pause_usage_updates","account":"no-such-account"}`, "form-session-1")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown account prepare = %d, want 404", resp.StatusCode)
	}

	for _, tc := range []struct {
		name    string
		person  bool
		changes string
	}{
		{"non-person", false, "all"},
		{"controls-only", true, "controls"},
		{"read-only", true, "off"},
		{"remote", true, "remote"},
	} {
		c.SetPerson(tc.person)
		c.SetChanges(tc.changes)
		resp, _ = postJSON("/accounts/prepare", `{"action":"pause_usage_updates","account":"acct-1"}`, "form-session-1")
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s prepare pause = %d, want 403", tc.name, resp.StatusCode)
		}
	}
}

func TestFixtureListsLoopsNearTheirWakeLimit(t *testing.T) {
	loop := func(key string, used, max int) studio.Loop {
		return studio.Loop{Key: key, InternalName: "example-" + key, Sends: &studio.Sends{Used: used, Max: max}}
	}
	inactive, archived := loop("inactive", 200, 200), loop("archived", 200, 200)
	inactive.Inactive, archived.Archived = true, true
	got := loopsToReview([]studio.Loop{
		loop("a", 179, 200), loop("b", 180, 200), loop("c", 200, 200), loop("d", 13, 15), loop("e", 14, 15),
		loop("f", 5, 0), {Key: "g"}, inactive, archived,
	})
	var keys []string
	for _, r := range got {
		keys = append(keys, r.Key)
	}
	if strings.Join(keys, " ") != "b c e" {
		t.Errorf("listed %v, want b c e", keys)
	}
	var s studio.Snapshot
	_ = json.Unmarshal(valid(t, "snapshot")(New(nil).Snapshot(ctx)), &s)
	want := studio.Review{Key: "k-docs", Loop: "example-docs", Kind: "wake_limit", Reason: "It is close to its wake limit (186/200).", ThresholdPercent: 90}
	if len(s.ToReview) != 1 || s.ToReview[0] != want {
		t.Errorf("toReview = %+v, want %+v", s.ToReview, want)
	}
	c := New(nil)
	c.Empty()
	raw := valid(t, "snapshot")(c.Snapshot(ctx))
	if strings.Contains(string(raw), "toReview") {
		t.Error("an empty list is served; the core leaves it out")
	}
}
