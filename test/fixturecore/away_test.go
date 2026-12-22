package fixturecore

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func awayDoc(t *testing.T, c *Core) AwayDoc {
	t.Helper()
	raw := valid(t, "awayDoc")(c.Away(ctx, true))
	var d AwayDoc
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func awayStep(t *testing.T, c *Core, body, form string) studio.ChangeReply {
	t.Helper()
	raw := valid(t, "changeReply")(c.PrepareAway(ctx, session, json.RawMessage(body), form))
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil {
		t.Fatal(err)
	}
	if prep.Preview == nil {
		return prep
	}
	raw = valid(t, "changeReply")(c.ConfirmAway(ctx, session, json.RawMessage(body), prep.Preview.Form))
	var done studio.ChangeReply
	if err := json.Unmarshal(raw, &done); err != nil {
		t.Fatal(err)
	}
	return done
}

func TestAwayDocsMatchTheContractInEveryState(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	for _, state := range []string{"none", "away", "back", "away-routine", "away-extended", "away-notices", "back-routine", "back-lowered", "back-extended", "back-telegram", "back-notices", "clear", "clear-unread", "quiet-only", "unreadable"} {
		if err := c.SetAway(state); err != nil {
			t.Fatal(err)
		}
		d := awayDoc(t, c)
		valid(t, "snapshot")(c.Snapshot(ctx))
		valid(t, "awayState")(json.Marshal(d.State))
		if state == "away" && (!d.State.Active || d.Summary == nil || !d.Summary.Ongoing) {
			t.Fatalf("%s: %+v", state, d)
		}
		if state == "back" && (d.State.Active || d.Summary == nil || d.Summary.AllClear || d.Summary.Counts.NeedsYou != 2) {
			t.Fatalf("%s: %+v", state, d)
		}
		if state == "clear" && (d.Summary == nil || !d.Summary.AllClear) {
			t.Fatalf("%s: %+v", state, d)
		}
	}
	if err := c.SetAway("sideways"); err == nil {
		t.Fatal("an unknown state was accepted")
	}
}

func TestAwayPermissionNoticesAreCountedOnceTheyAreNotSentAgain(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	for _, tc := range []struct {
		state           string
		failed, retried int
	}{{"away-notices", 3, 2}, {"back-notices", 5, 0}} {
		if err := c.SetAway(tc.state); err != nil {
			t.Fatal(err)
		}
		s := awayDoc(t, c).Summary
		retried := 0
		for _, n := range s.PermissionNotices {
			if !n.RetryAt.IsZero() {
				retried++
			}
		}
		if len(s.PermissionNotices) != 8 || s.ForwardsFailed != tc.failed || retried != tc.retried {
			t.Fatalf("%s: %d entries, %d failed, %d to retry", tc.state, len(s.PermissionNotices), s.ForwardsFailed, retried)
		}
	}
}

func TestAwayStartAndEnd(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	form := c.form
	done := awayStep(t, c, `{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":120}`, form)
	if done.Result == nil || done.Result.Outcome != "done" {
		t.Fatalf("start = %+v", done)
	}
	d := awayDoc(t, c)
	if !d.State.Active || d.State.Level != "quiet" || !d.State.Until.Equal(time.Date(2030, 3, 4, 11, 0, 0, 0, time.UTC)) {
		t.Fatalf("state = %+v", d.State)
	}
	done = awayStep(t, c, `{"action":"end"}`, form)
	if done.Result == nil || done.Result.Outcome != "done" {
		t.Fatalf("end = %+v", done)
	}
	d = awayDoc(t, c)
	if d.State.Active || d.State.EndedBy != "person" || d.Summary == nil || d.Summary.Ongoing {
		t.Fatalf("after end = %+v", d)
	}
	again := awayStep(t, c, `{"action":"end"}`, form)
	if again.Result == nil || again.Result.Outcome != "unchanged" {
		t.Fatalf("second end = %+v", again)
	}
}

func TestAwayStartRefusals(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	form := c.form
	for _, body := range []string{
		`{"action":"start","level":"extended","scope":["project:example-api"]}`,
		`{"action":"start","level":"unleashed","scope":["project:example-api"]}`,
		`{"action":"start","level":"quiet","scope":["project:example-nowhere"]}`,
		`{"action":"start","level":"quiet","scope":["project:example-api","project:example-site"]}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":4400}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"],"until":"2030-03-01T00:00:00Z"}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":60,"until":"2030-03-04T12:00:00Z"}`,
	} {
		r := awayStep(t, c, body, form)
		if r.Result == nil || r.Result.Outcome != "refused" {
			t.Fatalf("%s: %+v", body, r)
		}
	}
	if _, err := c.PrepareAway(ctx, session, json.RawMessage(`{"action":"start","level":"quiet","scope":["project:example-api"],"extra":1}`), form); err == nil {
		t.Fatal("an unknown field was accepted")
	}
	for _, empty := range []string{`""`, `null`} {
		if _, err := c.PrepareAway(ctx, session, json.RawMessage(`{"action":"start","level":"quiet","scope":["project:example-api"],"digestEvery":`+empty+`}`), form); err == nil {
			t.Fatalf("a digest cadence of %s was accepted", empty)
		}
	}
	if _, err := c.PrepareAway(ctx, session, json.RawMessage(`{"action":"end"}`), "wrong-form"); err == nil {
		t.Fatal("a wrong form value was accepted")
	}
	c.SetPerson(false)
	if r := awayStep(t, c, `{"action":"start","level":"quiet","scope":["project:example-api"]}`, form); r.Result == nil || r.Result.Outcome != "refused" {
		t.Fatalf("not a person: %+v", r)
	}
	if awayDoc(t, c).CanStart {
		t.Fatal("canStart for a session that is not a person's")
	}
	c.SetPerson(true)
	if err := c.SetAway("away"); err != nil {
		t.Fatal(err)
	}
	c.SetPerson(false)
	if r := awayStep(t, c, `{"action":"end"}`, form); r.Result == nil || r.Result.Outcome != "done" {
		t.Fatalf("ending must not need a person: %+v", r)
	}
	if d := awayDoc(t, c); d.State.EndedBy != "agent_lowered" {
		t.Fatalf("ended by = %q", d.State.EndedBy)
	}
}

func TestAwayEndRefusesExtras(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	if err := c.SetAway("away"); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"action":"end","level":"quiet"}`, `{"action":"end","scope":["project:example-api"]}`, `{"action":"end","forMinutes":60}`, `{"action":"end","until":"2030-03-04T12:00:00Z"}`, `{"action":"end","digestEvery":"2h"}`} {
		if _, err := c.PrepareAway(ctx, session, json.RawMessage(body), c.form); err == nil {
			t.Fatalf("%s was accepted", body)
		}
	}
}

func TestAwayConfirmChecksThePersonAgain(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	body := json.RawMessage(`{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":120}`)
	raw := valid(t, "changeReply")(c.PrepareAway(ctx, session, body, c.form))
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("prepare = %s %v", raw, err)
	}
	c.SetPerson(false)
	raw = valid(t, "changeReply")(c.ConfirmAway(ctx, session, body, prep.Preview.Form))
	var done studio.ChangeReply
	if err := json.Unmarshal(raw, &done); err != nil || done.Result == nil || done.Result.Outcome != "refused" {
		t.Fatalf("confirm from a session that stopped being a person's = %s", raw)
	}
	if awayDoc(t, c).State.Active {
		t.Fatal("away mode started without a person at confirm time")
	}
}

func TestAwayConfirmMustMatchTheReviewedRequest(t *testing.T) {
	reviewed := `{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":120}`
	for _, sent := range []string{
		`{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":60}`,
		`{"action":"start","level":"quiet","scope":["project:example-site"],"forMinutes":120}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"],"until":"2030-03-04T12:00:00Z"}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"]}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":120,"digestEvery":"off"}`,
	} {
		c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
		raw := valid(t, "changeReply")(c.PrepareAway(ctx, session, json.RawMessage(reviewed), c.form))
		var prep studio.ChangeReply
		if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
			t.Fatalf("prepare = %s %v", raw, err)
		}
		raw = valid(t, "changeReply")(c.ConfirmAway(ctx, session, json.RawMessage(sent), prep.Preview.Form))
		var done studio.ChangeReply
		if err := json.Unmarshal(raw, &done); err != nil || done.Result == nil || done.Result.Outcome != "review_again" {
			t.Fatalf("%s confirmed against a different review: %s", sent, raw)
		}
		if awayDoc(t, c).State.Active {
			t.Fatalf("%s started away mode", sent)
		}
	}
}

func TestAwayDocWithholdsIdentifiersWithoutTheFlag(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	if err := c.SetAway("back"); err != nil {
		t.Fatal(err)
	}
	read := func(identifiers bool) AwayDoc {
		t.Helper()
		raw := valid(t, "awayDoc")(c.Away(ctx, identifiers))
		var d AwayDoc
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	masked := read(false)
	if len(masked.State.Scope) != 0 || masked.Summary == nil || len(masked.Summary.Scope) != 0 {
		t.Fatalf("scope shown without identifiers: state %v, summary %+v", masked.State.Scope, masked.Summary)
	}
	if len(masked.Summary.Decisions) == 0 {
		t.Fatal("the fixture has no decisions to withhold")
	}
	for _, d := range masked.Summary.Decisions {
		if d.File != "withheld" {
			t.Fatalf("decision file shown without identifiers: %q", d.File)
		}
	}
	if !masked.CanStart || len(masked.Projects) == 0 || masked.DefaultScope == "" {
		t.Fatalf("a person's session needs the chooser's projects without identifiers: canStart %v, projects %v, default %q", masked.CanStart, masked.Projects, masked.DefaultScope)
	}
	shown := read(true)
	if len(shown.State.Scope) != 1 || len(shown.Summary.Scope) != 1 || shown.Summary.Decisions[0].File == "withheld" {
		t.Fatalf("identifiers asked for but withheld: %+v", shown)
	}
	c.SetPerson(false)
	if d := read(false); d.CanStart || len(d.Projects) != 0 || d.DefaultScope != "" {
		t.Fatalf("projects named to a session that may not start, without identifiers: %+v", d)
	}
	if d := read(true); len(d.Projects) == 0 {
		t.Fatal("projects withheld when identifiers were asked for")
	}
}

func TestAwayDigestCadence(t *testing.T) {
	for _, tc := range []struct{ sent, want, line string }{
		{"", "2h", "every 2 hours"},
		{`,"digestEvery":"4h"`, "4h", "every 4 hours"},
		{`,"digestEvery":"1h"`, "1h", "every hour"},
		{`,"digestEvery":"off"`, "off", "No digests"},
	} {
		c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
		body := json.RawMessage(`{"action":"start","level":"quiet","scope":["project:example-api"]` + tc.sent + `}`)
		raw := valid(t, "changeReply")(c.PrepareAway(ctx, session, body, c.form))
		if !strings.Contains(string(raw), tc.line) {
			t.Fatalf("%s: the review does not say %q: %s", tc.sent, tc.line, raw)
		}
		if done := awayStep(t, c, string(body), c.form); done.Result == nil || done.Result.Outcome != "done" {
			t.Fatalf("%s: %+v", tc.sent, done)
		}
		d := awayDoc(t, c)
		if d.State.Digest == nil || d.State.Digest.Every != tc.want || d.State.Digest.Sent != 0 || len(d.Digests) != 0 {
			t.Fatalf("%s: digest %+v, digests %+v", tc.sent, d.State.Digest, d.Digests)
		}
	}
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	if r := awayStep(t, c, `{"action":"start","level":"quiet","scope":["project:example-api"],"digestEvery":"3h"}`, c.form); r.Result == nil || r.Result.Outcome != "refused" {
		t.Fatalf("a cadence not offered: %+v", r)
	}
	if err := c.SetAway("away"); err != nil {
		t.Fatal(err)
	}
	d := awayDoc(t, c)
	if len(d.Digests) != 2 || d.State.Digest == nil || d.State.Digest.Sent != 2 || !d.State.Digest.LastAt.Equal(d.Digests[1].At) {
		t.Fatalf("away: digest %+v, digests %+v", d.State.Digest, d.Digests)
	}
	if r := awayStep(t, c, `{"action":"start","level":"quiet","scope":["project:example-api"],"digestEvery":"8h"}`, c.form); r.Result == nil || r.Result.Outcome != "done" {
		t.Fatalf("stay away: %+v", r)
	}
	if d := awayDoc(t, c); d.State.Digest.Every != "8h" || d.State.Digest.Sent != 2 || len(d.Digests) != 2 {
		t.Fatalf("staying away must keep the digests sent: %+v %+v", d.State.Digest, d.Digests)
	}
}

func TestAwayDocWithoutASummaryKeepsTheStateAndDigests(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	for _, tc := range []struct {
		state   string
		active  bool
		digests int
	}{{"away-no-summary", true, 2}, {"back-no-summary", false, 1}} {
		if err := c.SetAway(tc.state); err != nil {
			t.Fatal(err)
		}
		if d := awayDoc(t, c); d.Summary != nil || d.State.Active != tc.active || d.State.ID == "" || len(d.Digests) != tc.digests {
			t.Fatalf("%s: %+v", tc.state, d)
		}
	}
	if err := c.SetAway("back"); err != nil {
		t.Fatal(err)
	}
	if awayDoc(t, c).Summary == nil {
		t.Fatal("the summary stayed missing after another state was set")
	}
	if err := c.SetAway("none-no-summary"); err == nil {
		t.Fatal("an unknown state was accepted")
	}
}

func TestAwayRoutineStartsOnlyWhereItIsAvailable(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	body := `{"action":"start","level":"routine","scope":["project:example-api"],"forMinutes":120}`
	if err := c.SetAway("quiet-only"); err != nil {
		t.Fatal(err)
	}
	if d := awayDoc(t, c); d.Levels[1].Level != "routine" || d.Levels[1].Available {
		t.Fatalf("levels = %+v", d.Levels)
	}
	if r := awayStep(t, c, body, c.form); r.Result == nil || r.Result.Outcome != "refused" {
		t.Fatalf("Routine started where it is not available: %+v", r)
	}
	if err := c.SetAway("none"); err != nil {
		t.Fatal(err)
	}
	if d := awayDoc(t, c); !d.Levels[0].Available || !d.Levels[1].Available || d.Levels[2].Available || d.Levels[3].Available {
		t.Fatalf("levels = %+v", d.Levels)
	}
	raw := valid(t, "changeReply")(c.PrepareAway(ctx, session, json.RawMessage(body), c.form))
	for _, want := range []string{"Routine", "project's own rules", "No permission, route, control or hold changes."} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("the review does not say %q: %s", want, raw)
		}
	}
	if strings.Contains(string(raw), "no agent is told") {
		t.Fatalf("the review says no agent is told: %s", raw)
	}
	if r := awayStep(t, c, body, c.form); r.Result == nil || r.Result.Outcome != "done" {
		t.Fatalf("start = %+v", r)
	}
	if d := awayDoc(t, c); d.State.Level != "routine" {
		t.Fatalf("level = %q", d.State.Level)
	}
	quiet := strings.Replace(body, "routine", "quiet", 1)
	raw = valid(t, "changeReply")(c.PrepareAway(ctx, session, json.RawMessage(body), c.form))
	var prep studio.ChangeReply
	if err := json.Unmarshal(raw, &prep); err != nil || prep.Preview == nil {
		t.Fatalf("prepare = %s %v", raw, err)
	}
	raw = valid(t, "changeReply")(c.ConfirmAway(ctx, session, json.RawMessage(quiet), prep.Preview.Form))
	if !strings.Contains(string(raw), "review_again") {
		t.Fatalf("another level confirmed than the one reviewed: %s", raw)
	}
}

func TestAwayQuestionTextIsForThePersonWithIdentifiersOnly(t *testing.T) {
	c := New(func() time.Time { return time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC) })
	if err := c.SetAway("back-routine"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		person, identifiers bool
		text                bool
		withheld            string
	}{{true, true, true, ""}, {true, false, false, "identifiers_off"}, {false, true, false, "person_only"}, {false, false, false, "person_only"}} {
		c.SetPerson(tc.person)
		raw := valid(t, "awayDoc")(c.Away(ctx, tc.identifiers))
		var d AwayDoc
		if err := json.Unmarshal(raw, &d); err != nil {
			t.Fatal(err)
		}
		if len(d.Summary.Questions) != 2 || d.Summary.Counts.Questions != 2 || d.Summary.Counts.NeedsYou != 4 {
			t.Fatalf("%+v: questions %+v, counts %+v", tc, d.Summary.Questions, d.Summary.Counts)
		}
		for _, q := range d.Summary.Questions {
			if (q.Text == "") == (q.Withheld == "") {
				t.Fatalf("%+v: a question needs text or a reason, never both: %+v", tc, q)
			}
		}
		if q := d.Summary.Questions[0]; (q.Text != "") != tc.text || q.Withheld != tc.withheld {
			t.Fatalf("%+v: %+v", tc, q)
		}
		if strings.Contains(string(raw), "retry a failed upload") != tc.text {
			t.Fatalf("%+v: text in the document: %s", tc, raw)
		}
	}
	c.SetPerson(true)
	d := awayDoc(t, c)
	if q := d.Summary.Questions[1]; q.Text != "" || q.Withheld != "unreadable" {
		t.Fatalf("an unreadable question = %+v", q)
	}
	var after, under int
	for _, dec := range d.Summary.Decisions {
		if dec.AfterReturn {
			after++
			if !dec.At.After(d.Summary.EndedAt) {
				t.Fatalf("marked after return, but recorded before the end: %+v", dec)
			}
		} else if dec.Away != "" {
			under++
		}
	}
	if after != d.Summary.Counts.AfterReturn || under != d.Summary.Counts.Delegated || len(d.Summary.Decisions)-after != d.Summary.Counts.Decided {
		t.Fatalf("decisions %+v, counts %+v", d.Summary.Decisions, d.Summary.Counts)
	}
}
