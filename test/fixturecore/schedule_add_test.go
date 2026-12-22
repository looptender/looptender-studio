package fixturecore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func addRequest(trigger string) json.RawMessage {
	return json.RawMessage(`{"name":"Example digest","route":"claude-sonnet","workdir":"/workspace/example-api","promptText":"Summarise the day.\n","trigger":` + trigger + `}`)
}

func prepareAdd(t *testing.T, c *Core, body json.RawMessage) studio.ScheduleAddReply {
	t.Helper()
	var reply studio.ScheduleAddReply
	raw := valid(t, "scheduleAddReply")(c.PrepareScheduleAdd(context.Background(), session, body, form(t, c)))
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatal(err)
	}
	return reply
}

func confirmAdd(t *testing.T, c *Core, p *studio.ScheduleAddPreview) studio.ScheduleAddResult {
	t.Helper()
	var reply studio.ScheduleAddReply
	body := json.RawMessage(fmt.Sprintf(`{"action":"add_schedule","id":%q}`, p.ID))
	raw := valid(t, "scheduleAddReply")(c.ConfirmScheduleAdd(context.Background(), session, body, p.Form))
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Result == nil {
		t.Fatalf("no result: %v %s", err, raw)
	}
	return *reply.Result
}

const dailyBerlin = `{"kind":"cron","cron":"0 9 * * *","timezone":"Europe/Berlin"}`

func TestScheduleAddSavesOnceAndDisabled(t *testing.T) {
	now := time.Date(2026, 3, 27, 10, 0, 0, 0, time.UTC)
	c := New(func() time.Time { return now })
	c.EmptySchedules()
	preview := prepareAdd(t, c, addRequest(dailyBerlin)).Preview
	if preview == nil || preview.Enabled || preview.Prompt.Text != "Summarise the day.\n" || len(c.schedules) != 0 {
		t.Fatalf("preview: %+v, %d saved", preview, len(c.schedules))
	}
	want := []string{"2026-03-28T08:00:00Z", "2026-03-29T07:00:00Z", "2026-03-30T07:00:00Z"}
	for i, at := range preview.NextRuns {
		if at.Format(time.RFC3339) != want[i] {
			t.Fatalf("run %d is %s, want %s", i, at.Format(time.RFC3339), want[i])
		}
	}
	for _, code := range []string{"added", "already_added"} {
		if r := confirmAdd(t, c, preview); r.Outcome != "done" || r.Code != code || r.Revision != preview.Revision {
			t.Fatalf("want %s, got %+v", code, r)
		}
	}
	if len(c.schedules) != 1 || c.schedules[0].Enabled || c.schedules[0].State != "disabled" {
		t.Fatalf("saved: %+v", c.schedules)
	}
	valid(t, "schedulesDoc")(c.Schedules(context.Background(), true))
}

func TestScheduleAddReviewExpires(t *testing.T) {
	now := time.Date(2026, 3, 27, 10, 0, 0, 0, time.UTC)
	c := New(func() time.Time { return now })
	c.EmptySchedules()
	preview := prepareAdd(t, c, addRequest(dailyBerlin)).Preview
	now = now.Add(scheduleAddTTL)
	if r := confirmAdd(t, c, preview); r.Code != "review_gone" || len(c.schedules) != 0 {
		t.Fatalf("an expired review: %+v, %d saved", r, len(c.schedules))
	}
}

func TestScheduleAddRefusals(t *testing.T) {
	c := New(time.Now)
	for trigger, code := range map[string]string{
		`{"kind":"cron","cron":"*/5 * * * *","timezone":"UTC"}`:           "trigger_invalid",
		`{"kind":"cron","cron":"0 9 * *","timezone":"UTC"}`:               "trigger_invalid",
		`{"kind":"cron","cron":"0 9 31 2 *","timezone":"UTC"}`:            "trigger_invalid",
		`{"kind":"cron","cron":"0 9 * * *"}`:                              "timezone_invalid",
		`{"kind":"cron","cron":"0 9 * * *","timezone":"Example/Nowhere"}`: "timezone_invalid",
		`{"kind":"every","every":"10m"}`:                                  "trigger_invalid",
	} {
		r := prepareAdd(t, c, addRequest(trigger)).Result
		if r == nil || r.Outcome != "refused" || r.Code != code || r.Field+"_invalid" != code {
			t.Errorf("%s: want %s, got %+v", trigger, code, r)
		}
	}
}

func TestScheduleAddOptionsAndGuard(t *testing.T) {
	c := New(time.Now)
	for _, value := range []string{"", "no-route", "routes-unreadable", "store", "full"} {
		c.SetScheduleAdd(value)
		for _, state := range []string{"recent", "not_running", "never_ran"} {
			c.SetScheduleExecutor(state)
			valid(t, "scheduleAddOptions")(c.ScheduleAddOptions(context.Background()))
		}
	}
	c.SetPerson(false)
	if _, err := c.ScheduleAddOptions(context.Background()); err == nil || !strings.Contains(err.Error(), "person's local Studio session") {
		t.Fatalf("a session that is not a person's got %v", err)
	}
}
