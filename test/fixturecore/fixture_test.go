package fixturecore

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
	want := studio.Summary{Loops: 5, Working: 2, NeedsYou: 2, AtLimit: 1, Lanes: 4, Inactive: 1, Archived: 1}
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
