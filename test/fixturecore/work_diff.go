package fixturecore

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

func initialWorkDiffs(now time.Time, accounts []studio.Account) map[string]studio.LaneDiffDoc {
	var claudeA, codexA studio.Account
	for _, a := range accounts {
		if a.ID == "acct-1" {
			claudeA = a
		}
		if a.ID == "acct-3" {
			codexA = a
		}
	}
	docsDiff := strings.Join([]string{
		"diff --git a/docs/index.md b/docs/index.md",
		"index 1122334..5566778 100644",
		"--- a/docs/index.md",
		"+++ b/docs/index.md",
		"@@ -1,4 +1,6 @@",
		" # Example App Docs",
		" ",
		"-See the old setup guide.",
		"+See the updated quickstart and CLI reference.",
		"+- [Quickstart](quickstart.md)",
		" ",
		"diff --git a/docs/quickstart.md b/docs/quickstart.md",
		"new file mode 100644",
		"index 0000000..99aabb1",
		"--- /dev/null",
		"+++ b/docs/quickstart.md",
		"@@ -0,0 +1,4 @@",
		"+# Quickstart",
		"+",
		"+Run `example-app serve` to start locally.",
		"",
	}, "\n")
	draftFalse := false
	draftTrue := true
	return map[string]studio.LaneDiffDoc{
		"k-api/docs-page": {
			SchemaVersion: studio.SchemaVersion,
			ReadAt:        now,
			Loop:          "k-api",
			Lane:          "docs-page",
			Header: studio.LaneHeader{
				Provider:       "claude-code",
				ProviderName:   "Claude Code",
				Route:          "claude-sonnet-high",
				Model:          "claude-sonnet-5-5",
				Effort:         "high",
				AccountID:      claudeA.ID,
				AccountLabel:   claudeA.Label,
				QuotaState:     claudeA.State,
				Freshness:      claudeA.Freshness,
				ObservedAt:     claudeA.ObservedAt,
				ReservePercent: claudeA.ReservePercent,
				ReserveStatus:  "ok",
				Windows:        claudeA.Windows,
			},
			Branch:         "cb/docs-page",
			Base:           "origin/main",
			BaseResolved:   true,
			Ahead:          2,
			Behind:         0,
			Dirty:          true,
			StagedFiles:    1,
			UnstagedFiles:  1,
			UntrackedFiles: 0,
			Files: []studio.LaneDiffFile{
				{Path: "docs/index.md", Status: "modified", Additions: 2, Deletions: 1},
				{Path: "docs/quickstart.md", Status: "added", Additions: 3, Deletions: 0},
				{Path: "docs/diagram.png", Status: "added", Additions: 0, Deletions: 0, Binary: true},
			},
			Diff:      docsDiff,
			DiffBytes: len(docsDiff),
			DiffLines: strings.Count(docsDiff, "\n"),
			Truncated: false,
			PR: studio.LanePR{
				Status:         "open",
				Repo:           "example-org/example-app",
				Number:         42,
				URL:            "https://github.com/example-org/example-app/pull/42",
				PRState:        "OPEN",
				Draft:          &draftFalse,
				Mergeable:      "MERGEABLE",
				MergeState:     "CLEAN",
				ReviewDecision: "APPROVED",
				Freshness:      "fresh",
				ObservedAt:     at(now.Add(-2 * time.Minute)),
				Checks: &studio.LanePRChecks{
					Summary:      "all_passed",
					Completeness: "complete",
					Passed:       9,
					Failed:       0,
					Running:      0,
					Unknown:      0,
					Total:        9,
				},
			},
		},
		"k-api/usage-reading": {
			SchemaVersion: studio.SchemaVersion,
			ReadAt:        now,
			Loop:          "k-api",
			Lane:          "usage-reading",
			Header: studio.LaneHeader{
				Provider:          "claude-code",
				ProviderName:      "Claude Code",
				Route:             "claude-sonnet-high",
				Model:             "claude-sonnet-5-5",
				Effort:            "medium",
				AccountID:         claudeA.ID,
				AccountLabel:      claudeA.Label,
				QuotaState:        claudeA.State,
				Freshness:         claudeA.Freshness,
				ObservedAt:        claudeA.ObservedAt,
				ReservePercent:    claudeA.ReservePercent,
				ReserveStatus:     "at_reserve",
				SuggestCheckpoint: true,
				SuggestReason:     "Account usage has reached its 15% personal reserve. You may checkpoint at a turn boundary to continue on another route.",
				Windows:           claudeA.Windows,
			},
			Branch:       "cb/usage-reading",
			Base:         "origin/main",
			BaseResolved: true,
			Ahead:        1,
			Behind:       0,
			Dirty:        false,
			Files: []studio.LaneDiffFile{
				{Path: "internal/usage/read.go", Status: "modified", Additions: 18, Deletions: 4},
			},
			Diff:      "diff --git a/internal/usage/read.go b/internal/usage/read.go\n@@ -10,2 +10,4 @@\n+func Read() {}\n",
			DiffBytes: 94,
			DiffLines: 3,
			Truncated: true,
			PR: studio.LanePR{
				Status:    "open",
				Repo:      "example-org/example-app",
				Number:    43,
				URL:       "https://github.com/example-org/example-app/pull/43",
				PRState:   "OPEN",
				Draft:     &draftTrue,
				Freshness: "fresh",
				Checks: &studio.LanePRChecks{
					Summary: "running",
					Passed:  4,
					Failed:  0,
					Running: 2,
					Unknown: 0,
					Total:   6,
				},
			},
		},
		"k-api/flaky-test": {
			SchemaVersion: studio.SchemaVersion,
			ReadAt:        now,
			Loop:          "k-api",
			Lane:          "flaky-test",
			Header: studio.LaneHeader{
				Provider:      "codex",
				ProviderName:  "Codex",
				Model:         "gpt-5.3-codex",
				AccountID:     codexA.ID,
				AccountLabel:  codexA.Label,
				QuotaState:    codexA.State,
				ReserveStatus: "not_set",
				Windows:       codexA.Windows,
			},
			Branch:       "cb/flaky-test",
			Base:         "origin/main",
			BaseResolved: true,
			Files:        []studio.LaneDiffFile{},
			PR:           studio.LanePR{Status: "not_tracked"},
		},
	}
}

func (c *Core) WorkDiff(_ context.Context, loop, lane string) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.person && c.changes != "remote" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "Only a person's local Studio session or authenticated remote session can read lane diffs."}
	}
	if c.changes == "off" {
		return nil, &Refusal{Status: http.StatusForbidden, Text: "This panel is read-only."}
	}
	var found *fixtureLane
	for i := range c.lanes[loop] {
		if c.lanes[loop][i].lane.ID == lane {
			found = &c.lanes[loop][i]
			break
		}
	}
	if found == nil {
		return nil, errNoLane
	}
	key := loop + "/" + lane
	if doc, ok := c.workDiffs[key]; ok {
		doc.ReadAt = c.now().UTC().Truncate(time.Second)
		if doc.Files == nil {
			doc.Files = []studio.LaneDiffFile{}
		}
		if doc.Header.Windows == nil {
			doc.Header.Windows = []studio.Window{}
		}
		return json.Marshal(c.withoutWorktreeLocked(doc))
	}
	doc := studio.LaneDiffDoc{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        c.now().UTC().Truncate(time.Second),
		Loop:          loop,
		Lane:          lane,
		Header: studio.LaneHeader{
			Provider:      found.lane.Harness,
			ProviderName:  found.lane.Harness,
			QuotaState:    "not_reported",
			ReserveStatus: "not_set",
			Windows:       []studio.Window{},
		},
		Branch:       "cb/" + lane,
		Base:         "origin/main",
		BaseResolved: true,
		Files:        []studio.LaneDiffFile{},
		PR:           studio.LanePR{Status: "not_tracked"},
	}
	return json.Marshal(c.withoutWorktreeLocked(doc))
}

func (c *Core) SetWorkDiff(loop, lane string, doc studio.LaneDiffDoc) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	found := false
	for _, f := range c.lanes[loop] {
		if f.lane.ID == lane {
			found = true
			break
		}
	}
	if !found {
		return errNoLane
	}
	doc.SchemaVersion = studio.SchemaVersion
	doc.Loop = loop
	doc.Lane = lane
	if doc.Header.Provider == "" {
		doc.Header.Provider = "claude-code"
		doc.Header.ProviderName = "Claude Code"
	}
	if doc.Header.QuotaState == "" {
		doc.Header.QuotaState = "not_reported"
	}
	if doc.Header.ReserveStatus == "" {
		doc.Header.ReserveStatus = "not_set"
	}
	if doc.Header.Windows == nil {
		doc.Header.Windows = []studio.Window{}
	}
	if doc.Files == nil {
		doc.Files = []studio.LaneDiffFile{}
	}
	if doc.PR.Status == "" {
		doc.PR.Status = "not_tracked"
	}
	c.workDiffs[loop+"/"+lane] = doc
	return nil
}
