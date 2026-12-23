package fixturecore

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/looptender/looptender-studio/studio"
)

type memoryRecord struct {
	record  studio.MemoryRecord
	summary string
	line    string
	indexed bool
}

func day(text string) time.Time {
	t, err := time.Parse(time.RFC3339, text)
	if err != nil {
		panic(err)
	}
	return t
}

func ref(id, title, summary string) studio.RecordRef {
	return studio.RecordRef{ID: id, Title: title, Summary: summary}
}

var memoryRecords = []memoryRecord{
	{
		summary: "Keep codex-a as the last route for example-batch; it carries the nightly report.",
		line:    "owner 2026-11-28: codex-a goes last; supersedes the 2026-11-20 order",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "route-order-example-batch", Kind: "decision", Status: "current",
			Title: "Route order for example-batch",
			Claim: "Keep codex-a as the last route for example-batch. It carries the nightly report, and its week resets on Mondays.",
			Words: "codex-a goes last for batch, it's the nightly one",
			Provenance: studio.Provenance{
				Source: "owner, in conversation", RecordedAt: day("2026-11-28T14:02:00Z"), By: "coordinator",
				File: "route-order-example-batch.md", Digest: "sha256:4f1c…e2a9",
			},
			Supersedes: []studio.RecordRef{ref("route-order-2026-11-20", "Route order (Nov 20)", "codex-a first for batch work")},
			Related: []studio.RecordRef{
				ref("preferred-routes", "Preferred routes", ""),
				ref("calm-by-default", "Calm by default", ""),
			},
		},
	},
	{
		summary: "Work does not stop while any route can take it; a loop returns to its most preferred route.",
		line:    "reference 2026-11-15: work goes on while any route can take it",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "preferred-routes", Kind: "reference", Status: "current",
			Title: "Preferred routes",
			Claim: "Work does not stop while any route can take it; a loop returns to its most preferred route.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-15T10:20:00Z"), By: "coordinator",
				File: "preferred-routes.md", Digest: "sha256:9a02…77c1",
			},
			Related: []studio.RecordRef{ref("route-order-example-batch", "Route order for example-batch", "")},
		},
	},
	{
		summary: "codex-a first for batch work.",
		record: studio.MemoryRecord{
			ID: "route-order-2026-11-20", Kind: "decision", Status: "superseded",
			Title: "Route order (Nov 20)",
			Claim: "codex-a first for batch work.",
			Words: "put codex-a first for the batch loop",
			Provenance: studio.Provenance{
				Source: "owner, in conversation", RecordedAt: day("2026-11-20T08:45:00Z"), By: "coordinator",
				File: "route-order-2026-11-20.md", Digest: "sha256:c3d8…0b14",
			},
			SupersededBy: []studio.RecordRef{ref("route-order-example-batch", "Route order for example-batch", "codex-a goes last")},
		},
	},
	{
		summary: "Block on Low findings; list nits for follow-up.",
		line:    "owner 2026-11-20: block on Low findings; list nits for follow-up",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "review-level-standard", Kind: "decision", Status: "current",
			Title: "Review level is standard",
			Claim: "Block on Low findings until each is fixed or answered; list nits for follow-up.",
			Words: "standard is fine, block on lows",
			Provenance: studio.Provenance{
				Source: "owner, in conversation", RecordedAt: day("2026-11-20T16:10:00Z"), By: "coordinator",
				File: "review-level-standard.md", Digest: "sha256:51be…a3f0",
			},
		},
	},
	{
		summary: "Brand blue for facts; amber only when you must act.",
		line:    "owner 2026-12-01: brand blue for facts; amber only when you must act",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "calm-by-default", Kind: "decision", Status: "current",
			Title: "Calm by default",
			Claim: "Use brand blue for facts. Use amber only when a person must act.",
			Words: "calm by default, colour only when I need to do something",
			Provenance: studio.Provenance{
				Source: "owner, in conversation", RecordedAt: day("2026-12-01T11:30:00Z"), By: "coordinator",
				File: "calm-by-default.md", Digest: "sha256:0e7a…19d2",
			},
		},
	},
	{
		summary: "A docs upkeep pass after every few merged pull requests.",
		line:    "owner 2026-12-06: docs upkeep pass after every few merges",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "docs-upkeep", Kind: "decision", Status: "current",
			Title: "Docs upkeep after every few merges",
			Claim: "After every few merged pull requests, one docs lane checks the roadmap and privacy statements.",
			Words: "keep the docs current as we go",
			Provenance: studio.Provenance{
				Source: "owner, in conversation", RecordedAt: day("2026-12-06T09:05:00Z"), By: "coordinator",
				File: "docs-upkeep.md", Digest: "sha256:7d44…b812",
			},
		},
	},
	{
		summary: "Reading private memory from another device needs a passkey sign-in.",
		line:    "owner 2026-12-07: private memory needs a passkey from another device",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "private-memory-passkey", Kind: "decision", Status: "current",
			Title: "Private memory needs a passkey remotely",
			Claim: "Memory stays on loopback. Reading it from another device needs a passkey sign-in.",
			Words: "memory is private, passkey if remote",
			Provenance: studio.Provenance{
				Source: "owner, in conversation", RecordedAt: day("2026-12-07T08:15:00Z"), By: "coordinator",
				File: "private-memory-passkey.md", Digest: "sha256:aa90…5c3e",
			},
		},
	},
	{
		summary: "Shared owner rules covering branches, commits, public fixtures and merge gates.",
		line:    "reference 2026-12-08: shared owner rules for branches, public fixtures, merge gates and review replies",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "shared-owner-rules-record", Kind: "reference", Status: "current",
			Title: "Shared owner rules record",
			Claim: "Canonical rules live at /home/example/workspace/example-project/docs/governance/SHARED_OWNER_RULES_AND_CHECKLIST.md and apply to every lane working on this repository.\n\nBranch and commit hygiene:\n- Sign off every commit with the contributor identity and keep Conventional Commit titles.\n- Never force-push to main, never squash merge, and never include AI attribution trailers.\n- Keep runtime state outside the checkout and never commit personal filesystem paths.\n\nPull request and review discipline:\n- Every required check must pass on the current head commit against the current base branch.\n- Name each review finding in its own words, describe the exact fix and cite the commit SHA.\n- Pin merges to the checked head commit so nothing pushed in between lands unchecked.\n\nFixture and documentation boundaries:\n- Use fictional loops, thread identifiers, hostnames and example.com addresses everywhere.\n- Update README.md in the same pull request whenever user-facing behavior or setup changes.\n- Distinguish compilation checks, fixture execution and live acceptance explicitly in every report.\n\nEscalation and holds:\n- Stop and pause win over every other rule on the next supervision check.\n- Unknown errors never trigger failover and always hold for a person to inspect.\n- Refusals and policy blocks never cause a move to another model or account.",
			Words: "keep every lane aligned to /home/example/workspace/example-project/docs/governance/SHARED_OWNER_RULES_AND_CHECKLIST.md\nnever guess on a hold",
			Provenance: studio.Provenance{
				Source: "owner rules ledger", RecordedAt: day("2026-12-08T09:30:00Z"), By: "coordinator",
				File: "/home/example/workspace/example-project/docs/governance/SHARED_OWNER_RULES_AND_CHECKLIST.md", Digest: "sha256:88f1c9a0e4b7d2136c5e0f41b9a2d8c7",
			},
			Related: []studio.RecordRef{
				ref("review-level-standard", "Review level is standard", ""),
				ref("calm-by-default", "Calm by default", ""),
			},
		},
	},
	{
		summary: "At takeover, read the shared rules in full and record a receipt.",
		record: studio.MemoryRecord{
			ID: "takeover-reads-shared-rules", Kind: "reference", Status: "current",
			Title:       "Takeover reads the shared rules",
			Claim:       "At takeover, read shared/memory/RULES.md in full, then record a receipt with the revision and the date in shared-owner-rules-record.md.",
			SharedRules: true,
			Provenance: studio.Provenance{
				Source: "owner, in conversation", RecordedAt: day("2026-12-09T08:15:00Z"), By: "coordinator",
				File: "takeover-reads-shared-rules.md", Digest: "sha256:5d0e…91c4",
			},
		},
	},
	{
		summary: "Coordinator handoffs report by pointer in at most five lines.",
		line:    "reference 2026-11-18: lanes report by pointer with path, commit and checks run",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "lane-handoff-pointer", Kind: "reference", Status: "current",
			Title: "Lane handoff pointer convention",
			Claim: "Each lane reports with a pointer path, pull request link, head commit and checks actually run.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-18T11:00:00Z"), By: "coordinator",
				File: "lane-handoff-pointer.md", Digest: "sha256:1b4e…90d2",
			},
		},
	},
	{
		summary: "Pause and stop controls win over every supervision rule on the next check.",
		line:    "reference 2026-11-19: stop and pause always win on the next check",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "pause-stop-precedence", Kind: "reference", Status: "current",
			Title: "Pause and stop precedence",
			Claim: "Stop and pause controls win over every other supervision rule on the next check.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-19T13:15:00Z"), By: "coordinator",
				File: "pause-stop-precedence.md", Digest: "sha256:2c5f…81e3",
			},
		},
	},
	{
		summary: "Structured signals only; unclassified failures become unknown and hold.",
		line:    "reference 2026-11-21: structured error signals only; unknown holds for a person",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "structured-signals-only", Kind: "reference", Status: "current",
			Title: "Structured error signals only",
			Claim: "Limit and error detection reads only exit codes, JSON fields, HTTP status and provider status output.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-21T09:40:00Z"), By: "coordinator",
				File: "structured-signals-only.md", Digest: "sha256:3d60…72f4",
			},
		},
	},
	{
		summary: "Stacked pull requests merge from the bottom up after each retarget passes CI.",
		line:    "reference 2026-11-22: merge stacked pull requests bottom-up after retargeted CI passes",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "stacked-pr-discipline", Kind: "reference", Status: "current",
			Title: "Stacked pull request discipline",
			Claim: "Merge stacked pull requests from the bottom up after waiting for the next branch to retarget and pass checks.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-22T15:20:00Z"), By: "coordinator",
				File: "stacked-pr-discipline.md", Digest: "sha256:4e71…6305",
			},
		},
	},
	{
		summary: "Loopback panels require explicit --allow-changes before mutating controls appear.",
		line:    "reference 2026-11-23: mutating panel controls stay gated behind --allow-changes",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "panel-change-gate", Kind: "reference", Status: "current",
			Title: "Panel change gate",
			Claim: "Studio stays read-only until a person starts the panel with --allow-changes.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-23T10:05:00Z"), By: "coordinator",
				File: "panel-change-gate.md", Digest: "sha256:5f82…5416",
			},
		},
	},
	{
		summary: "Ask turns run headless with read-only tools and keep no provider session.",
		line:    "reference 2026-11-24: Ask uses read-only tools with no retained provider session",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "ask-readonly-boundary", Kind: "reference", Status: "current",
			Title: "Ask read-only boundary",
			Claim: "Ask runs only when a person types a question locally, with built-in provider tools disabled.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-24T17:45:00Z"), By: "coordinator",
				File: "ask-readonly-boundary.md", Digest: "sha256:6093…4527",
			},
		},
	},
	{
		summary: "Owned schedules start disabled and activate only at a reviewed revision.",
		line:    "reference 2026-11-25: owned schedules require a reviewed revision before enabling",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "owned-schedule-review", Kind: "reference", Status: "current",
			Title: "Owned schedule review gate",
			Claim: "Owned schedules are created disabled, spaced at least 15 minutes apart, and hold on unknown outcomes.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-25T12:10:00Z"), By: "coordinator",
				File: "owned-schedule-review.md", Digest: "sha256:71a4…3638",
			},
		},
	},
	{
		summary: "Fictional example.com addresses and synthetic IDs keep public fixtures safe.",
		line:    "reference 2026-11-26: keep public fixtures free of real paths, tokens and transcripts",
		indexed: true,
		record: studio.MemoryRecord{
			ID: "public-fixture-hygiene", Kind: "reference", Status: "current",
			Title: "Public fixture hygiene",
			Claim: "Use fictional loops, thread IDs, hostnames and example.com addresses across all tests and docs.",
			Provenance: studio.Provenance{
				Source: "project docs", RecordedAt: day("2026-11-26T08:50:00Z"), By: "coordinator",
				File: "public-fixture-hygiene.md", Digest: "sha256:82b5…2749",
			},
		},
	},
}

var sharedRules = studio.MemoryShared{
	File:      "RULES.md",
	Title:     "Shared owner rules — every project",
	Intro:     "Rules the owner has given that apply to every example project. One short file, read in full at takeover and before briefing a lane.\n\nNothing here grants permission, lifts a hold or approves an action.",
	Revision:  "3",
	RevisedOn: "2026-12-09",
	Rules: []studio.SharedRule{
		{Number: 1, Title: "Models", Summary: "Coordinators and new lanes run the model the owner last chose for coordinating work.", Text: "Coordinators and new lanes run the model the owner last chose for coordinating work. Switch a model in place, never by starting a new thread.\n\nOwner, 2026-12-09: \"keep coordinators on one model so reports compare\"."},
		{Number: 2, Title: "One lane per task", Summary: "One lane per pull request or bounded task, and a fresh lane rather than a reused one.", Text: "One lane per pull request or bounded task, and a fresh lane rather than a reused one. Lanes wait for checks in one blocking command and report when a pull request opens, when blocked, or when done."},
		{Number: 3, Title: "Record owner decisions when made", Summary: "A durable owner decision goes into the project's memory in the same turn, quoted and dated.", Text: "A durable owner decision goes into the project's memory in the same turn, quoted and dated. A request to do a task is not a decision."},
		{Number: 4, Title: "No AI attribution, anywhere", Summary: "No AI trailer, footer or credit in commits, pull requests, comments or release notes.", Text: "No AI trailer, footer or credit in commits, pull requests, comments or release notes."},
		{Number: 5, Title: "Takeover checklist", Summary: "A coordinator that takes over reads this file, records a receipt and reports, in that order.", Text: "A coordinator that takes over does these in its first turn, in order:\n- read this file and record a receipt;\n- take over the loop and rename the thread;\n- report to the coordinating project."},
	},
	Receipts: &studio.SharedReceipts{
		File: "shared-owner-rules-record.md",
		Projects: []studio.SharedReceipt{
			{Project: "Example Project", Revision: "3", ReadOn: "2026-12-09"},
			{Project: "Example Docs", Revision: "2", ReadOn: "2026-12-06"},
		},
	},
}

func (c *Core) MemoryShared(context.Context) (json.RawMessage, error) {
	if err := c.memoryFailure("shared"); err != nil {
		return nil, err
	}
	doc := sharedRules
	doc.SchemaVersion = studio.SchemaVersion
	doc.ReadAt = c.now().UTC().Truncate(time.Second)
	doc.ModifiedAt = doc.ReadAt.Add(-26 * time.Hour)
	return memoryReply(doc)
}

func memoryReply(v any) (json.RawMessage, error) {
	return json.Marshal(v)
}

func (c *Core) MemoryIndex(context.Context) (json.RawMessage, error) {
	if err := c.memoryFailure("index"); err != nil {
		return nil, err
	}
	idx := studio.MemoryIndex{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        c.now().UTC().Truncate(time.Second),
		Store:         studio.MemoryStore{Name: memoryProject, Records: len(c.readableMemory()), Reach: "loopback"},
		File:          "MEMORY.md",
		Entries:       []studio.IndexEntry{},
		SharedRules:   &studio.SharedRulesLink{Title: "Shared owner rules — every project", Line: "read in full at takeover; one file for every project"},
		Unread:        c.memoryNotices(2, memoryLargeForIndex),
	}
	for _, m := range c.readableMemory() {
		if m.indexed {
			idx.Entries = append(idx.Entries, studio.IndexEntry{ID: m.record.ID, Title: m.record.Title, Line: m.line})
		}
	}
	return memoryReply(idx)
}

func (c *Core) MemoryRecall(_ context.Context, query string) (json.RawMessage, error) {
	if err := c.memoryFailure("recall"); err != nil {
		return nil, err
	}
	words := strings.Fields(strings.ToLower(query))
	type scored struct {
		score  int
		result studio.RecallResult
	}
	var found []scored
	for _, m := range c.readableMemory() {
		text := strings.ToLower(m.record.ID + " " + m.record.Title + " " + m.summary)
		score := 0
		for _, w := range words {
			if strings.Contains(text, w) {
				score++
			}
		}
		if score == 0 {
			continue
		}
		if m.record.Status == "current" {
			score *= 2
		}
		r := m.record
		found = append(found, scored{score, studio.RecallResult{
			ID: r.ID, Title: r.Title, Kind: r.Kind, Status: r.Status, Summary: m.summary,
			File: r.Provenance.File, RecordedAt: r.Provenance.RecordedAt,
		}})
	}
	slices.SortStableFunc(found, func(a, b scored) int { return b.score - a.score })
	out := studio.MemoryRecall{SchemaVersion: studio.SchemaVersion, Query: query, Results: []studio.RecallResult{}, Unread: c.memoryNotices(3, memoryLargeForFind)}
	for _, f := range found {
		out.Results = append(out.Results, f.result)
	}
	return memoryReply(out)
}

func (c *Core) MemoryDue(context.Context) (json.RawMessage, error) {
	if err := c.memoryFailure("due"); err != nil {
		return nil, err
	}
	if _, refused := c.memoryRecordsRefused(); refused {
		return nil, c.memoryRefusal("")
	}
	now := c.now().UTC().Truncate(time.Second)
	acts := []string{"resolve", "defer"}
	return memoryReply(studio.MemoryDue{
		SchemaVersion: studio.SchemaVersion,
		ReadAt:        now,
		Items: []studio.DueItem{
			{ID: "recheck-codex-reset", Title: "Re-check codex-a's weekly reset before the next example-batch handoff", State: "due", Label: "Due now", Trigger: "when example-batch waits on a limit", FiredAt: at(now.Add(-2 * time.Hour)), Actions: acts},
			{ID: "ask-tag-release", Title: "Ask about tagging v0.5.0", State: "upcoming", Label: "in 2d", Trigger: "on " + now.Add(48*time.Hour).Format("2006-01-02"), Actions: acts},
			{ID: "refresh-roadmap", Title: "Refresh the roadmap", State: "upcoming", Label: "1 PR to go", Trigger: "after 3 merged PRs · 2 so far", Actions: acts},
		},
	})
}

func (c *Core) MemoryDecisions(context.Context) (json.RawMessage, error) {
	if err := c.memoryFailure("decisions"); err != nil {
		return nil, err
	}
	items := []studio.DecisionItem{}
	for _, m := range c.readableMemory() {
		if m.record.Kind == "decision" && m.record.Status == "current" {
			items = append(items, studio.DecisionItem{ID: m.record.ID, Title: m.record.Title, DecidedAt: m.record.Provenance.RecordedAt})
		}
	}
	slices.SortStableFunc(items, func(a, b studio.DecisionItem) int { return b.DecidedAt.Compare(a.DecidedAt) })
	omitted := 0
	if len(items) > 4 {
		omitted = len(items) - 4
		items = items[:4]
	}
	return memoryReply(studio.MemoryDecisions{SchemaVersion: studio.SchemaVersion, Items: items, Omitted: omitted, Unread: c.memoryRefusedNotices()})
}

func (c *Core) MemoryRecord(_ context.Context, id string) (json.RawMessage, error) {
	if err := c.memoryFailure("record"); err != nil {
		return nil, err
	}
	for _, m := range c.readableMemory() {
		if m.record.ID == id {
			r := m.record
			r.SchemaVersion = studio.SchemaVersion
			r.Supersedes, r.SupersededBy, r.Related = c.readableRefs(r.Supersedes), c.readableRefs(r.SupersededBy), c.readableRefs(r.Related)
			return memoryReply(r)
		}
	}
	return nil, c.memoryRefusal("No such record.")
}
