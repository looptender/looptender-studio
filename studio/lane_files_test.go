package studio_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

const (
	usageLane   = "/work?loop=k-api&lane=usage-reading"
	logUnread   = "This lane's event log could not be read."
	needsLog    = "Reply, queue, interrupt and checkpoint need it."
	composeForm = "data-wt-form"
)

func lanePage(t *testing.T, files, path string) string {
	t.Helper()
	c := fixturecore.New(nil)
	if !c.SetLaneFiles(files) {
		t.Fatalf("unknown setting %q", files)
	}
	return page(t, c, path)
}

func TestLaneBriefSaysWhyItIsNotShown(t *testing.T) {
	wantPage(t, lanePage(t, "brief-too-large", usageLane), []string{"too large to read"}, []string{"could not be read"})
	wantPage(t, lanePage(t, "brief-unreadable", usageLane), []string{"could not be read"}, []string{"too large to read"})
	wantPage(t, lanePage(t, "", usageLane), []string{"copied at start"}, []string{"too large to read", "could not be read"})
}

func TestLaneReportIsMissingOnlyByTheCoresText(t *testing.T) {
	const none, unread = "No report.md yet.", "Can't read report.md."
	opened := usageLane + "&report=1"
	wantPage(t, lanePage(t, "report-gone", opened), []string{none}, []string{unread, "Open report.md"})
	for _, path := range []string{usageLane, opened} {
		wantPage(t, lanePage(t, "report-unreadable", path), []string{unread, tryAgain}, []string{none, "Open report.md"})
	}
}

func TestLaneReportThatWentMissingWhenOpenedIsForgotten(t *testing.T) {
	c, opened := fixturecore.New(nil), usageLane+"&report=1"
	h := studio.New(c)
	wantPage(t, served(t, h, opened), []string{`class="report-text"`}, nil)
	c.SetLaneFiles("report-gone")
	wantPage(t, served(t, h, opened), []string{"No report.md yet."}, []string{`class="report-text"`})
	c.SetLaneFiles("")
	c.SetReadFailed("report")
	wantPage(t, served(t, h, opened), []string{"Can't read report.md."}, []string{`class="report-text"`, "Not current"})
}

type olderReport struct{ *fixturecore.Core }

func (olderReport) WorkReport(context.Context, string, string) (json.RawMessage, error) {
	return nil, errors.New("This lane has no report.md yet.")
}

func TestOlderCoreThatCallsAnUnreadableReportMissing(t *testing.T) {
	c := fixturecore.New(nil)
	c.SetLaneFiles("report-unreadable")
	wantPage(t, page(t, olderReport{c}, usageLane+"&report=1"), []string{"Can't read report.md."}, []string{"No report.md yet."})
}

func TestUnreadableTranscriptOffersNothingToSend(t *testing.T) {
	for _, files := range []string{"transcript-unreadable", "transcript-too-large"} {
		body := lanePage(t, files, usageLane)
		wantPage(t, body, []string{logUnread, needsLog, tryAgain, "Turn boundary unknown", `data-at-boundary="false"`},
			[]string{composeForm, "data-wt-interrupt", "data-work-transcript", "No transcript recorded", "Turn boundary ready"})
		if open, disabled := strings.Count(body, "data-wc-open"), strings.Count(body, " disabled>Checkpoint"); open == 0 || open != disabled {
			t.Errorf("%s: %d of %d checkpoint buttons are disabled", files, disabled, open)
		}
	}
	wantPage(t, lanePage(t, "", usageLane), []string{composeForm, "Turn boundary ready"}, []string{logUnread})
}

type olderLane struct {
	*fixturecore.Core
	drop string
}

func (b olderLane) WorkLane(ctx context.Context, loop, lane string) (json.RawMessage, error) {
	raw, err := b.Core.WorkLane(ctx, loop, lane)
	var doc map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &doc) != nil {
		return raw, err
	}
	delete(doc, b.drop)
	return json.Marshal(doc)
}

func TestOlderCoreWithoutATranscriptStateKeepsTheMessageBox(t *testing.T) {
	wantPage(t, page(t, olderLane{fixturecore.New(nil), "transcript"}, usageLane), []string{composeForm, "Turn boundary ready"}, []string{logUnread})
}

func TestUnreadableTranscriptWithoutCheckpointDataSaysWhy(t *testing.T) {
	c := fixturecore.New(nil)
	c.SetLaneFiles("transcript-unreadable")
	wantPage(t, page(t, olderLane{c, "checkpoint"}, usageLane), []string{"The lane event log could not be read.", "Turn boundary unknown"}, []string{"Checkpoint metadata is not available"})
}
