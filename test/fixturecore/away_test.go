package fixturecore

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func awayDoc(t *testing.T, c *Core) AwayDoc {
	t.Helper()
	raw := valid(t, "awayDoc")(c.Away(ctx))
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
	for _, state := range []string{"none", "away", "back", "clear", "unreadable"} {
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
		`{"action":"start","level":"routine","scope":["project:example-api"]}`,
		`{"action":"start","level":"unleashed","scope":["project:example-api"]}`,
		`{"action":"start","level":"quiet","scope":["project:example-nowhere"]}`,
		`{"action":"start","level":"quiet","scope":["project:example-api","project:example-api"]}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"],"forMinutes":4400}`,
		`{"action":"start","level":"quiet","scope":["project:example-api"],"until":"2030-03-01T00:00:00Z"}`,
	} {
		r := awayStep(t, c, body, form)
		if r.Result == nil || r.Result.Outcome != "refused" {
			t.Fatalf("%s: %+v", body, r)
		}
	}
	if _, err := c.PrepareAway(ctx, session, json.RawMessage(`{"action":"start","level":"quiet","scope":["project:example-api"],"extra":1}`), form); err == nil {
		t.Fatal("an unknown field was accepted")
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
	for _, body := range []string{`{"action":"end","level":"quiet"}`, `{"action":"end","scope":["project:example-api"]}`, `{"action":"end","forMinutes":60}`, `{"action":"end","until":"2030-03-04T12:00:00Z"}`} {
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
