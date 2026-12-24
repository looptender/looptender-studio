package studio_test

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/looptender/looptender-studio/studio"
	"github.com/looptender/looptender-studio/test/contract"
	"github.com/looptender/looptender-studio/test/fixturecore"
)

type editedCore struct {
	*fixturecore.Core
	edit func(snap map[string]any)
}

func (c editedCore) Snapshot(ctx context.Context) (json.RawMessage, error) {
	raw, err := c.Core.Snapshot(ctx)
	if err != nil {
		return nil, err
	}
	var snap map[string]any
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	c.edit(snap)
	return json.Marshal(snap)
}

func editLoop(key string, fields map[string]any) func(map[string]any) {
	return func(snap map[string]any) {
		for _, item := range snap["loops"].([]any) {
			if l := item.(map[string]any); l["key"] == key {
				for name, value := range fields {
					l[name] = value
				}
			}
		}
	}
}

var (
	pageTags  = regexp.MustCompile(`<[^>]*>`)
	pageSpace = regexp.MustCompile(`\s+`)
	pagePops  = regexp.MustCompile(`(?s)<button type="button" class="note".*?</button><span id="[^"]*" class="note-pop" popover>.*?</span>`)
)

func part(body, from, to string) string {
	_, rest, ok := strings.Cut(body, from)
	if !ok {
		return ""
	}
	rest, _, _ = strings.Cut(rest, to)
	_, rest, _ = strings.Cut(rest, ">")
	return strings.TrimSpace(pageSpace.ReplaceAllString(pageTags.ReplaceAllString(pagePops.ReplaceAllString(rest, ""), " "), " "))
}

func detailOf(t *testing.T, b studio.Backend, key string) string {
	t.Helper()
	body := get(t, studio.New(b), "/?loop="+key).Body.String()
	_, detail, ok := strings.Cut(body, `<aside class="loop-detail"`)
	if !ok {
		t.Fatalf("no loop detail for %s", key)
	}
	return detail
}

func historyCore(t *testing.T, value string) *fixturecore.Core {
	t.Helper()
	core := fixturecore.New(nil)
	core.SetLoopHistory(value)
	schema, err := contract.Load()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := core.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Validate("snapshot", raw); err != nil {
		t.Fatal(err)
	}
	return core
}

func TestLoopDetailShowsHistoryMigrationPermissionAndWake(t *testing.T) {
	core := historyCore(t, "all")
	api := detailOf(t, core, "k-api")
	for from, want := range map[string]string{
		"data-loop-history":   "Earlier loop Example old · 2 earlier in all",
		"data-loop-migration": "Unfinished 3 of 8 Dormant 2 Unresolved 1 Direct lanes seen 6 Not in the lane list 4 Last read 5h ago",
		"data-loop-signals":   "Permission request seen this turn Sessionpipe wake running for 12m",
	} {
		if got := part(api, from, "</ul>"); got != want {
			t.Errorf("%s = %q, want %q", from, got, want)
		}
	}
	for _, want := range []string{
		`href="?loop=k-old" data-nav`,
		"the latest of 2 earlier loops of the same work",
		"No request is saved for a reply",
		"A wake has been running since",
		"it does not show which lanes work now",
	} {
		if !strings.Contains(api, want) {
			t.Errorf("the detail lacks %q", want)
		}
	}
	old := detailOf(t, core, "k-old")
	if got := part(old, "data-loop-history", "</ul>"); got != "Later loop Example API · Coordinator · 3d ago" {
		t.Errorf("later loop = %q", got)
	}
	if !strings.Contains(old, `href="?loop=k-api" data-nav`) || !strings.Contains(old, "Do not resume this one") {
		t.Error("the later loop is not linked or explained")
	}
}

func TestLoopDetailDoesNotLinkOrNameALoopThatIsNotListed(t *testing.T) {
	core := historyCore(t, "unlisted")
	api := detailOf(t, core, "k-api")
	if got := part(api, "data-loop-history", "</ul>"); got != "Earlier loop a loop not listed here" {
		t.Errorf("earlier loop = %q", got)
	}
	if got := part(api, "data-loop-signals", "</ul>"); got != "Permission request unknown Sessionpipe wake next one held for 20m" {
		t.Errorf("signals = %q", got)
	}
	if strings.Contains(api, "k-gone") {
		t.Error("the key of a loop that is not listed is on the page")
	}
	named := editedCore{core, editLoop("k-old", map[string]any{"continuedIn": map[string]any{"key": "k-gone", "loop": "example-private", "thread": "thr_example_private"}})}
	old := detailOf(t, named, "k-old")
	if got := part(old, "data-loop-history", "</ul>"); got != "Later loop a loop not listed here" {
		t.Errorf("later loop = %q", got)
	}
	if strings.Contains(old, "example-private") || strings.Contains(old, "thr_example_private") {
		t.Error("a name or thread the contract leaves out is on the page")
	}
}

func TestLoopDetailIsUnchangedWithoutTheHistoryFields(t *testing.T) {
	quiet := map[string]any{"availability": "available", "text": "0 unfinished assignments declared", "counts": map[string]any{"assignments": 8, "unfinished": 0, "dormant": 0, "unresolved": 0, "directLanes": 6, "absentAssignments": 0}}
	for name, fields := range map[string]map[string]any{
		"absent":                nil,
		"nothing unfinished":    {"migrationReview": quiet},
		"no review saved":       {"migrationReview": map[string]any{"availability": "not_recorded", "text": "None saved."}},
		"review not readable":   {"migrationReview": map[string]any{"availability": "unavailable", "text": "Unavailable."}},
		"unknown history value": {"permissionHistory": "something_newer"},
	} {
		body := detailOf(t, editedCore{fixturecore.New(nil), editLoop("k-api", fields)}, "k-api")
		for _, no := range []string{"data-loop-history", "data-loop-migration", "data-loop-signals", "Earlier and later loops", "Migration review", "Turn and wake"} {
			if strings.Contains(body, no) {
				t.Errorf("%s: the detail has %q", name, no)
			}
		}
	}
}

func TestAHeldWakeWithTheCoresZeroTimeShowsNoAge(t *testing.T) {
	core := editedCore{fixturecore.New(nil), editLoop("k-api", map[string]any{"sessionpipeWake": map[string]any{"since": "0001-01-01T00:00:00Z", "forSeconds": 0, "held": true, "text": "last wake refused"}})}
	if got := part(detailOf(t, core, "k-api"), "data-loop-signals", "</ul>"); got != "Sessionpipe wake next one held" {
		t.Errorf("signals = %q", got)
	}
}

func cleanupRow(t *testing.T, b studio.Backend) (string, string) {
	t.Helper()
	body := get(t, studio.New(b), "/").Body.String()
	_, row, ok := strings.Cut(body, `data-approval-subkind="lane-cleanup"`)
	if !ok {
		t.Fatal("no cleanup request")
	}
	row, _, _ = strings.Cut(row, "</li>")
	return row, body
}

func TestACleanupRequestSaysItFreesDiskSpace(t *testing.T) {
	for _, tc := range []struct{ summary, want string }{
		{"Free 2.4 GiB from example-api's finished lanes: 3 worktrees, 2 caches.", "Frees 2.4 GiB of disk space"},
		{"Free 28 GiB from example-api's finished lanes: 3 worktrees, 2 caches.", "Frees 28 GiB of disk space"},
		{"Free 0 KiB from example-api's finished lanes: 1 worktrees, 0 caches.", "Frees disk space"},
		{"Finished lanes can go.", "Frees disk space"},
	} {
		core := fixturecore.New(nil)
		core.SetApprovalsState("cleanup")
		row, _ := cleanupRow(t, editedCore{core, func(snap map[string]any) {
			for _, n := range snap["needsYou"].([]any) {
				if need := n.(map[string]any); need["approvalKind"] == "lane-cleanup" {
					need["reason"] = tc.summary
				}
			}
		}})
		if !strings.Contains(row, `<span class="chip">`+tc.want+`</span>`) {
			t.Errorf("%q: no chip %q", tc.summary, tc.want)
		}
		if strings.Contains(row, "handoff · ") {
			t.Errorf("%q: the row calls a cleanup a handoff", tc.summary)
		}
	}
}

func TestLaneDiskShowsOnlyWhenTheCoreSendsIt(t *testing.T) {
	core := fixturecore.New(nil)
	core.SetApprovalsState("cleanup")
	_, body := cleanupRow(t, core)
	if got := part(body, "data-lane-disk", "</p>"); got != "Lane disk: 12 GiB used, 2.4 GiB can be freed" {
		t.Errorf("lane disk = %q", got)
	}
	if !strings.Contains(body, "pending cleanup requests of 1 loop; lanes of other loops are not in it. Measured 6m ago.") {
		t.Error("the note does not say what the total covers")
	}
	core.SetApprovalsState("cleanup-older")
	if _, body := cleanupRow(t, core); strings.Contains(body, "data-lane-disk") {
		t.Error("an older core gets a lane disk line")
	}
}
