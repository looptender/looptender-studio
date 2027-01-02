package contract

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestValidateAcceptsTheContractExample(t *testing.T) {
	s := mustLoad(t)
	doc := `{"schemaVersion":2,"readAt":"2026-12-07T09:00:00Z","complete":true,
	"summary":{"loops":1,"working":1,"needsYou":0,"atLimit":0,"lanes":0,"inactive":0,"archived":0},
	"needsYou":[],"loops":[],"accounts":{"state":"available","complete":true,"items":[]},
	"work":{"availability":"available","usage":"not_reported","pullRequests":"not_looked_up","quietAfterSeconds":86400,"items":[]}}`
	if err := s.Validate("snapshot", []byte(doc)); err != nil {
		t.Fatalf("valid snapshot refused: %v", err)
	}
	proposal := `{"kind":"loop","action":"pause","key":"k-api","target":"example-api","title":"Pause example-api","summary":"Not paused yet · review and confirm on this device.","preparePath":"api/v2/loops/k-api/prepare","confirmPath":"api/v2/loops/k-api/confirm","prepareBody":{"action":"pause"},"confirmBody":{"action":"pause"}}`
	if err := s.Validate("askProposal", []byte(proposal)); err != nil {
		t.Fatalf("valid askProposal refused: %v", err)
	}
	acctProposal := `{"kind":"account","action":"set_account_reserve","account":"acct-1","reservePercent":25,"target":"claude-a","title":"Set personal reserve on claude-a to 25%","summary":"Not changed yet · review and confirm on this device.","preparePath":"api/v2/accounts/prepare","confirmPath":"api/v2/accounts/confirm","prepareBody":{"action":"set_account_reserve","account":"acct-1","reservePercent":25},"confirmBody":{"action":"set_account_reserve"},"requiresAllowChanges":true}`
	if err := s.Validate("askProposal", []byte(acctProposal)); err != nil {
		t.Fatalf("valid account askProposal refused: %v", err)
	}
	for name, doc := range map[string]string{
		"end away":             `{"kind":"away","action":"end","target":"Away mode","title":"End away mode","summary":"Not ended yet · review and confirm on this device.","preparePath":"api/v2/away/prepare","confirmPath":"api/v2/away/confirm","prepareBody":{"action":"end"},"confirmBody":{"action":"end"}}`,
		"disable a schedule":   `{"kind":"schedule","action":"disable","id":"sch-nightly","target":"Nightly triage","title":"Disable the schedule Nightly triage","summary":"Not disabled yet · review and confirm on this device.","preparePath":"api/v2/schedules/prepare","confirmPath":"api/v2/schedules/confirm","prepareBody":{"action":"disable","id":"sch-nightly"},"confirmBody":{"action":"disable","id":"sch-nightly"}}`,
		"start at login off":   `{"kind":"settings","action":"set_menu_start_at_login","enabled":false,"target":"Start at login","title":"Stop starting the menu at login","summary":"Not changed yet · review and confirm on this device.","preparePath":"api/v2/settings/prepare","confirmPath":"api/v2/settings/confirm","prepareBody":{"action":"set_menu_start_at_login","enabled":false},"confirmBody":{"action":"set_menu_start_at_login"}}`,
		"turn a step off":      `{"kind":"loop","action":"step_off","key":"k-api","target":"example-api","title":"Turn off the step Codex gpt-5-codex for example-api","summary":"Not changed yet · review and confirm on this device.","preparePath":"api/v2/routes/prepare","confirmPath":"api/v2/routes/confirm","prepareBody":{"action":"off","loop":"k-api","rank":2,"model":"gpt-5-codex"},"confirmBody":{"action":"off","loop":"k-api"},"requiresAllowChanges":true}`,
		"turn a step on":       `{"kind":"loop","action":"step_on","key":"k-api","target":"example-api","title":"Turn on the step Codex gpt-5-codex for example-api","summary":"Not changed yet · review and confirm on this device.","preparePath":"api/v2/routes/prepare","confirmPath":"api/v2/routes/confirm","prepareBody":{"action":"on","loop":"k-api","rank":2,"model":"gpt-5-codex"},"confirmBody":{"action":"on","loop":"k-api"},"requiresAllowChanges":true}`,
		"pause several loops":  `{"kind":"loops","action":"pause","loops":[{"key":"k-api","name":"example-api"},{"key":"k-docs","name":"example-docs"}],"target":"2 loops","title":"Pause 2 loops","summary":"Not paused yet · review and confirm on this device.","preparePath":"api/v2/loops/all/prepare","confirmPath":"api/v2/loops/all/confirm","prepareBody":{"action":"pause","only":["k-api","k-docs"]},"confirmBody":{"action":"pause"}}`,
		"lower send allowance": `{"kind":"loop","action":"set_send_allowance","key":"k-api","allowance":40,"target":"example-api","title":"Lower the send allowance for example-api to 40","summary":"Not changed yet · review and confirm on this device.","preparePath":"api/v2/routes/prepare","confirmPath":"api/v2/routes/confirm","prepareBody":{"action":"set_send_allowance","loop":"k-api","allowance":40,"lowerOnly":true},"confirmBody":{"action":"set_send_allowance","loop":"k-api"},"requiresAllowChanges":true}`,
	} {
		if err := s.Validate("askProposal", []byte(doc)); err != nil {
			t.Fatalf("valid askProposal to %s refused: %v", name, err)
		}
	}
	for def, doc := range map[string]string{
		"askPointer":         `{"page":"routes","section":"fallbacks","loop":"k-api","target":"example-api","title":"Open Routes · Fallbacks · example-api"}`,
		"askPreparedOutcome": `{"outcome":"confirmed","at":"2026-12-08T09:00:00Z"}`,
	} {
		if err := s.Validate(def, []byte(doc)); err != nil {
			t.Fatalf("valid %s refused: %v", def, err)
		}
	}
	laneEvents := `{"schemaVersion":2,"readAt":"2026-12-08T09:00:00Z","loop":"k-api","lane":"docs-page","eventsVersion":1,"events":[{"version":1,"seq":1,"at":"2026-12-08T09:00:00Z","provider":"acp","kind":"message.assistant","text":"Ready."}],"lastSeq":1,"hasMore":false,"pending":[]}`
	if err := s.Validate("laneEventsDoc", []byte(laneEvents)); err != nil {
		t.Fatalf("valid laneEventsDoc refused: %v", err)
	}
	workReply := `{"preview":{"action":"approve","loop":"k-api","lane":"docs-page","requestId":"perm-1","optionId":"allow_once","risk":"elevated","elevated":true,"summary":"execute: go test","digest":"abc123","form":"f1","expiresAt":"2026-12-08T09:02:00Z"},"form":"f1","passkey":true,"challenge":"c1","options":{"publicKey":{}}}`
	if err := s.Validate("workActionReply", []byte(workReply)); err != nil {
		t.Fatalf("valid workActionReply refused: %v", err)
	}
	laneDiff := `{"schemaVersion":2,"readAt":"2026-12-08T09:00:00Z","loop":"k-api","lane":"docs-page","header":{"provider":"claude-code","providerName":"Claude Code","model":"claude-sonnet-5-5","effort":"high","accountId":"acct-1","accountLabel":"claude-a","quotaState":"reported","reservePercent":15,"reserveStatus":"ok","windows":[{"name":"5h","usedPercent":64}]},"branch":"cb/docs-page","base":"origin/main","baseResolved":true,"ahead":2,"behind":0,"dirty":false,"stagedFiles":0,"unstagedFiles":0,"untrackedFiles":0,"files":[{"path":"docs/index.md","status":"modified","additions":12,"deletions":3}],"diff":"@@ -1,2 +1,3 @@\n+hello\n","diffBytes":21,"diffLines":2,"truncated":false,"pr":{"status":"open","repo":"example-org/example-app","number":42,"url":"https://github.com/example-org/example-app/pull/42","prState":"OPEN","draft":false,"checks":{"summary":"all_passed","passed":9,"failed":0,"running":0,"unknown":0,"total":9}}}`
	if err := s.Validate("laneDiffDoc", []byte(laneDiff)); err != nil {
		t.Fatalf("valid laneDiffDoc refused: %v", err)
	}
	reauthReq := `{"account":"acct-3","attemptId":"0123456789abcdef0123456789abcdef"}`
	if err := s.Validate("accountReauthAttemptRequest", []byte(reauthReq)); err != nil {
		t.Fatalf("valid accountReauthAttemptRequest refused: %v", err)
	}
	connectReq := `{"provider":"codex","attemptId":"0123456789abcdef0123456789abcdef"}`
	if err := s.Validate("accountConnectAttemptRequest", []byte(connectReq)); err != nil {
		t.Fatalf("valid accountConnectAttemptRequest refused: %v", err)
	}
	if err := s.Validate("accountConnectAttemptRequest", []byte(`{"provider":"unknown","attemptId":"0123456789abcdef0123456789abcdef"}`)); err == nil {
		t.Fatalf("invalid accountConnectAttemptRequest provider accepted")
	}
	snapWithConnect := `{"schemaVersion":2,"readAt":"2026-12-07T09:00:00Z","complete":true,
	"summary":{"loops":0,"working":0,"needsYou":0,"atLimit":0,"lanes":0,"inactive":0,"archived":0},
	"needsYou":[],"loops":[],"accounts":{"state":"available","complete":true,"connectProviders":["claude-code","codex"],"items":[]},
	"work":{"availability":"available","usage":"not_reported","pullRequests":"not_looked_up","quietAfterSeconds":86400,"items":[]}}`
	if err := s.Validate("snapshot", []byte(snapWithConnect)); err != nil {
		t.Fatalf("valid snapshot with connectProviders refused: %v", err)
	}
	reauthConnect := `{"id":"0123456789abcdef0123456789abcdef","accountId":"acct-3","provider":"codex","state":"waiting","expiresAt":"2026-12-08T09:10:00Z","authorizationUrl":"https://auth.example.com/login","signInURL":"https://auth.example.com/login"}`
	if err := s.Validate("accountConnect", []byte(reauthConnect)); err != nil {
		t.Fatalf("valid accountConnect refused: %v", err)
	}
	refreshReq := `{"account":"acct-1"}`
	if err := s.Validate("accountRefreshRequest", []byte(refreshReq)); err != nil {
		t.Fatalf("valid accountRefreshRequest refused: %v", err)
	}
	s5Loop := `{"key":"k-1","name":"example-api","state":"supervising","phrase":"Supervising","reason":"Working.","needsYou":false,"supervisor":"answering","can":["pause","stop"],"lanes":{"availability":"none","items":[],"omitted":0,"usage":"not_reported"},"inactive":false,"archived":false,"ignored":false,"limits":[{"label":"Send allowance","phrase":"10 of 200 used","used":10,"max":200}],"buildFreshness":{"state":"fresh","text":"Current build","running":"v0.5.0","installed":"v0.5.0"},"assignments":{"availability":"available","coverage":"complete","revision":1,"text":"Tracked."},"repository":{"path":"~/work/example-app","url":"https://github.com/example-org/example-app"}}`
	if err := s.Validate("loop", []byte(s5Loop)); err != nil {
		t.Fatalf("valid S5 loop refused: %v", err)
	}
	chkMeta := `{"atTurnBoundary":true,"suggestCheckpoint":true,"suggestReason":"Account usage has reached its 15% personal reserve.","reserveStatus":"at_reserve","reservePercent":15,"lastCheckpointId":"chk-123456","lastCheckpointAt":"2026-12-08T09:05:00Z"}`
	if err := s.Validate("laneCheckpointMeta", []byte(chkMeta)); err != nil {
		t.Fatalf("valid laneCheckpointMeta refused: %v", err)
	}
	chkPrep := `{"route":"codex-gpt-5.3","note":"Carry over docs checks","spawnSuccessor":true,"successorId":"docs-page-c-123456","successorBranch":"lt/docs-page-c-123456"}`
	if err := s.Validate("workCheckpointPrepareRequest", []byte(chkPrep)); err != nil {
		t.Fatalf("valid workCheckpointPrepareRequest refused: %v", err)
	}
	chkConfirm := `{"form":"f1","challenge":"c1","credential":{"id":"pk-1"}}`
	if err := s.Validate("workCheckpointConfirmRequest", []byte(chkConfirm)); err != nil {
		t.Fatalf("valid workCheckpointConfirmRequest refused: %v", err)
	}
	chkReply := `{"schemaVersion":2,"preview":{"action":"checkpoint","loop":"k-api","lane":"usage-reading","elevated":true,"summary":"Checkpoint usage-reading and hand off to codex-gpt-5.3","digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","form":"f1","expiresAt":"2026-12-08T09:10:00Z","packet":{"version":1,"id":"chk-123456","createdAt":"2026-12-08T09:08:00Z","loop":"k-api","lane":"usage-reading","source":{"route":"claude-sonnet-high"},"destination":{"route":"codex-gpt-5.3"},"turnBoundary":{"clean":true,"lastEventSeq":6,"eventCount":6},"recentEvents":[{"seq":6,"at":"2026-12-08T09:00:00Z","kind":"turn.ended","summary":"Turn ended (end_turn)"}],"diff":{"available":true,"branch":"cb/usage-reading","base":"origin/main","ahead":1,"behind":0,"dirty":false,"stagedFiles":0,"unstagedFiles":0,"untrackedFiles":0,"additions":18,"deletions":4,"files":[]},"cortex":{"configured":true,"project":"example-app","indexFile":"MEMORY.md"},"carryOver":["Destination route: codex-gpt-5.3."],"summaryText":"# Checkpoint chk-123456","digest":"sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}},"form":"f1","passkey":true,"challenge":"c1","options":{"publicKey":{}}}`
	if err := s.Validate("workCheckpointReply", []byte(chkReply)); err != nil {
		t.Fatalf("valid workCheckpointReply refused: %v", err)
	}
	schedules := `{"schemaVersion":2,"readAt":"2026-12-08T09:00:00Z","identifiers":false,"executor":"recent","lastPass":"2026-12-08T08:59:00Z","caps":{"maxConcurrent":1,"minSpacingMinutes":15,"maxPerDay":96,"runningOnDevice":false},"schedules":[{"id":"morning-digest","name":"Morning digest","enabled":true,"state":"enabled","revision":"r0123456789abcdef","currentRevision":"r0123456789abcdef","enabledRevision":"r0123456789abcdef","createdAt":"2026-12-01T08:00:00Z","missed":"skip","timeout":"30m","trigger":{"kind":"cron","cron":"0 9 * * 1-5","timezone":"UTC","summary":"0 9 * * 1-5 (UTC)"},"nextRunAt":"2026-12-09T09:00:00Z","nextRunBasis":"cron","nextRuns":["2026-12-09T09:00:00Z"],"lastRun":{"kind":"scheduled","state":"succeeded","recordedAt":"2026-12-08T09:00:00Z"},"caps":{"runsLast24h":1,"maxPerDay":96,"atDailyCap":false},"target":{"provider":"claude-code","providerName":"Claude Code","model":"claude-sonnet-5-5","effort":"medium"},"can":["disable"]}],"omitted":0}`
	if err := s.Validate("schedulesDoc", []byte(schedules)); err != nil {
		t.Fatalf("valid schedulesDoc refused: %v", err)
	}
	schedReq := `{"action":"enable","id":"morning-digest","revision":"r0123456789abcdef"}`
	if err := s.Validate("scheduleActionRequest", []byte(schedReq)); err != nil {
		t.Fatalf("valid scheduleActionRequest refused: %v", err)
	}
	settings := `{"schemaVersion":2,"readAt":"2026-12-08T09:00:00Z","canEdit":true,"host":{"level":"ok","session":"available","load":{"level":"ok","load1":1.5,"cores":8,"perCore":0.19,"memoryFreePercent":42,"deferAt":"high","message":"1.5 load on 8 cores (42% memory free)"},"disk":{"level":"ok","availableBytes":100000000000,"totalBytes":500000000000,"message":"100 GB free of 500 GB."},"notices":[]},"notifications":{"browser":false,"quiet":false,"menu":{"notifying":true,"lastRunningAt":"2026-12-08T08:59:00Z"},"kinds":[{"kind":"needs_you","label":"Needs you","enabled":true,"defaultOn":true}],"channels":[{"name":"Telegram","preset":"telegram","scheme":"telegram-bot","scope":"device","mode":"alerts","enabled":true,"events":["alerts"]}]},"identifiers":{"shown":false,"defaultShown":false,"canRequest":true,"queryParam":"identifiers=1","appliesTo":["api/v2/snapshot","api/v2/events","api/v2/skills"],"withheldSummary":"Identifiers are withheld by default."}}`
	if err := s.Validate("settingsDoc", []byte(settings)); err != nil {
		t.Fatalf("valid settingsDoc refused: %v", err)
	}
	settingsWithMenuLogin := strings.Replace(settings, `"identifiers":{`, `"menuLogin":{"offered":true,"startAtLogin":false,"asked":false,"problem":"The Start at login setting cannot be read."},"identifiers":{`, 1)
	if err := s.Validate("settingsDoc", []byte(settingsWithMenuLogin)); err != nil || settingsWithMenuLogin == settings {
		t.Fatalf("valid settingsDoc with menuLogin refused: %v", err)
	}
	for _, menuLoginReq := range []string{`{"action":"set_menu_start_at_login","enabled":true}`, `{"action":"answer_menu_start_at_login_not_now"}`} {
		if err := s.Validate("settingsActionRequest", []byte(menuLoginReq)); err != nil {
			t.Fatalf("valid settingsActionRequest %s refused: %v", menuLoginReq, err)
		}
	}
	settingsReq := `{"action":"set_notification_kind","kind":"needs_you","enabled":true}`
	if err := s.Validate("settingsActionRequest", []byte(settingsReq)); err != nil {
		t.Fatalf("valid settingsActionRequest refused: %v", err)
	}
	routesDoc := `{"schemaVersion":2,"readAt":"2026-12-08T09:00:00Z","identifiers":false,"timingSwitch":{"state":"on","off":false,"can":["timing_off"],"history":[]},"standard":{"state":"ok","revision":"rev-1","defaultRouteOrder":false,"routes":[{"rank":1,"provider":"claude-code","providerName":"Claude Code","model":"claude-opus-5-5","effort":"high","enter":"same_conversation","accountLabel":"claude-a","switchAt":0.85,"disabled":false}],"followers":["k-api"],"can":["ladder","move","off","on"]},"loops":[{"key":"k-api","name":"example-api","mode":"standard","handoff":"on","allowsNewConversation":false,"routes":[],"skipped":[],"warnings":[],"sendAllowance":{"configured":true,"used":59,"max":200,"remaining":141},"can":["own","set_send_allowance"]}],"omitted":0}`
	if err := s.Validate("routes", []byte(routesDoc)); err != nil {
		t.Fatalf("valid routes refused: %v", err)
	}
	routesPreview := `{"schemaVersion":2,"readAt":"2026-12-08T09:00:00Z","identifiers":false,"plan":{"schemaVersion":1,"scope":"standard","ladder":[],"armed":{"state":"armed","label":"Armed"},"simulation":{"outcome":"switched","winnerRank":2,"verdict":"Switches to rank 2."}}}`
	if err := s.Validate("routesPreview", []byte(routesPreview)); err != nil {
		t.Fatalf("valid routesPreview refused: %v", err)
	}
	approvalsDoc := `{"schemaVersion":2,"readAt":"2026-12-08T09:00:00Z","canApprove":true,"canGrant":true,"presenceAvailable":true,"items":[{"kind":"local_claim","subkind":"enroll","key":"k-site","loop":"example-site","digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","principal":"owner-mac","generation":1,"summary":"Enroll owner-mac as local owner of example-site (generation 1).","grants":true,"requiresPresence":true,"actions":["approve","reject"]}],"omitted":0}`
	if err := s.Validate("approvals", []byte(approvalsDoc)); err != nil {
		t.Fatalf("valid approvals refused: %v", err)
	}
	approvalReq := `{"kind":"local_claim","action":"approve","key":"k-site","digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}`
	if err := s.Validate("approvalRequest", []byte(approvalReq)); err != nil {
		t.Fatalf("valid approvalRequest refused: %v", err)
	}
	approvalNeed := `{"key":"k-site","loop":"example-site","kind":"local_claim_approval","reason":"Enroll owner-mac as local owner of example-site (generation 1).","actions":["approve","reject"],"approvalKind":"local_claim","approvalAction":"enroll","digest":"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef","principal":"owner-mac","generation":1,"grants":true,"requiresPresence":true}`
	if err := s.Validate("need", []byte(approvalNeed)); err != nil {
		t.Fatalf("valid approval need refused: %v", err)
	}
}

func TestValidateReportsEachKindOfMistake(t *testing.T) {
	s := mustLoad(t)
	cases := []struct {
		name, def, doc, want string
	}{
		{"missing required", "info", `{"schemaVersion":2,"changes":"controls","person":true}`, `missing required "presence"`},
		{"wrong const", "info", `{"schemaVersion":1,"changes":"controls","person":true,"presence":false}`, "want 2"},
		{"bad enum", "info", `{"schemaVersion":2,"changes":"everything","person":true,"presence":false}`, "is not one of"},
		{"wrong type", "lane", `{"number":"one","state":"working","phrase":"Working"}`, "want integer"},
		{"bad time", "need", `{"key":"k","loop":"l","kind":"waiting","reason":"r","actions":[],"since":"yesterday"}`, "is not a date-time"},
		{"below minimum", "summary", `{"loops":-1,"working":0,"needsYou":0,"atLimit":0,"lanes":0,"inactive":0,"archived":0}`, "below the minimum"},
		{"above maximum", "account", `{"label":"a","provider":"codex","state":"reported","windows":[],"loops":[],"reservePercent":55}`, "above the maximum"},
		{"not multipleOf", "account", `{"label":"a","provider":"codex","state":"reported","windows":[],"loops":[],"reservePercent":7}`, "not a multiple of"},
		{"bad nested item", "need", `{"key":"k","loop":"l","kind":"waiting","reason":"r","actions":["delete"]}`, "need.actions[0]"},
		{"lane id pattern", "workLane", `{"id":"../x","kind":"native","name":"x","harness":"codex","state":"running","phrase":"Running"}`, "does not match"},
		{"lane kind", "workLane", `{"id":"x","kind":"thread","name":"x","harness":"codex","state":"running","phrase":"Running"}`, "is not one of"},
		{"pattern", "memoryRef", `{"id":"../secret","title":"t"}`, "does not match"},
		{"null for optional field", "loop", `{"key":"k","name":"n","state":"off","phrase":"Off","reason":"","needsYou":false,"supervisor":"none_recorded","can":[],"lanes":{"availability":"none","items":[],"omitted":0,"usage":"not_reported"},"inactive":false,"archived":false,"checkedAt":null}`, "loop.checkedAt: want string"},
		{"bad ask proposal path", "askProposal", `{"kind":"loop","action":"pause","target":"example-api","title":"Pause","summary":"Review","preparePath":"../evil/prepare","confirmPath":"api/v2/loops/k1/confirm","prepareBody":{"action":"pause"},"confirmBody":{"action":"pause"}}`, "does not match"},
		{"ask proposal of an unknown kind", "askProposal", `{"kind":"work","action":"end","target":"t","title":"t","summary":"s","preparePath":"api/v2/away/prepare","confirmPath":"api/v2/away/confirm","prepareBody":{},"confirmBody":{}}`, "is not one of"},
		{"ask proposal of an unknown action", "askProposal", `{"kind":"schedule","action":"enable","target":"t","title":"t","summary":"s","preparePath":"api/v2/schedules/prepare","confirmPath":"api/v2/schedules/confirm","prepareBody":{},"confirmBody":{}}`, "is not one of"},
		{"ask proposal to a path outside the list", "askProposal", `{"kind":"schedule","action":"disable","target":"t","title":"t","summary":"s","preparePath":"api/v2/schedules/add/prepare","confirmPath":"api/v2/schedules/confirm","prepareBody":{},"confirmBody":{}}`, "does not match"},
		{"ask proposal for a list of one loop", "askProposal", `{"kind":"loops","action":"pause","loops":[{"key":"k-api","name":"example-api"}],"target":"2 loops","title":"Pause 2 loops","summary":"Not paused yet · review and confirm on this device.","preparePath":"api/v2/loops/all/prepare","confirmPath":"api/v2/loops/all/confirm","prepareBody":{"action":"pause","only":["k-api","k-docs"]},"confirmBody":{"action":"pause"}}`, "fewer than"},
		{"ask proposal for a loop with no name", "askProposal", `{"kind":"loops","action":"pause","loops":[{"key":"k-api","name":"example-api"},{"key":"k-docs","name":""}],"target":"2 loops","title":"Pause 2 loops","summary":"Not paused yet · review and confirm on this device.","preparePath":"api/v2/loops/all/prepare","confirmPath":"api/v2/loops/all/confirm","prepareBody":{"action":"pause","only":["k-api","k-docs"]},"confirmBody":{"action":"pause"}}`, "does not match"},
		{"ask proposal to remove a step", "askProposal", `{"kind":"loop","action":"step_remove","key":"k-api","target":"example-api","title":"Turn off the step Codex gpt-5-codex for example-api","summary":"Not changed yet · review and confirm on this device.","preparePath":"api/v2/routes/prepare","confirmPath":"api/v2/routes/confirm","prepareBody":{"action":"off","loop":"k-api","rank":2,"model":"gpt-5-codex"},"confirmBody":{"action":"off","loop":"k-api"},"requiresAllowChanges":true}`, "is not one of"},
		{"ask proposal with an allowance of zero", "askProposal", `{"kind":"loop","action":"set_send_allowance","key":"k-api","allowance":0,"target":"t","title":"t","summary":"s","preparePath":"api/v2/routes/prepare","confirmPath":"api/v2/routes/confirm","prepareBody":{},"confirmBody":{}}`, "minimum"},
		{"ask pointer to an unknown page", "askPointer", `{"page":"ask","title":"Open Ask"}`, "is not one of"},
		{"ask pointer with an address", "askPointer", `{"page":"routes","title":"Open Routes","href":"https://example.com/"}`, "href"},
		{"ask pointer with a path as the loop", "askPointer", `{"page":"work","title":"Open Work","loop":"../accounts"}`, "does not match"},
		{"ask outcome that is a sentence", "askPreparedOutcome", `{"outcome":"Paused by a person","at":"2026-12-08T09:00:00Z"}`, "is not one of"},
		{"bad work new action", "workNewConfirmRequest", `{"action":"delete_lane"}`, "want launch_lane"},
		{"bad work action", "workActionPrepareRequest", `{"action":"approve_all"}`, "is not one of"},
		{"bad work event kind", "workEvent", `{"version":1,"seq":1,"at":"2026-12-08T09:00:00Z","provider":"acp","kind":"unknown.kind"}`, "is not one of"},
		{"bad lane reserveStatus", "laneHeader", `{"provider":"codex","providerName":"Codex","quotaState":"reported","reserveStatus":"broken","windows":[]}`, "is not one of"},
		{"bad reauth attemptId", "accountReauthAttemptRequest", `{"account":"acct-3","attemptId":"not-hex"}`, "does not match"},
		{"bad checkpoint successorId", "workCheckpointPrepareRequest", `{"route":"codex-gpt-5.3","successorId":"../evil"}`, "does not match"},
		{"bad checkpoint outcome", "workCheckpointResult", `{"outcome":"auto_handoff","text":"bad"}`, "is not one of"},
		{"bad schedule action", "scheduleActionRequest", `{"action":"run_now","id":"morning-digest"}`, "is not one of"},
		{"bad schedule revision", "scheduleActionRequest", `{"action":"enable","id":"morning-digest","revision":"bad"}`, "does not match"},
		{"bad settings action", "settingsActionRequest", `{"action":"reset_all"}`, "is not one of"},
		{"menu login without asked", "menuLoginSettings", `{"offered":true,"startAtLogin":false}`, "asked"},
		{"menu login with an unknown field", "menuLoginSettings", `{"offered":true,"startAtLogin":false,"asked":true,"registered":true}`, "registered"},
		{"bad host level", "hostNotice", `{"level":"panic","session":"available","load":{"level":"ok"},"disk":{"level":"ok"},"notices":[]}`, "is not one of"},
		{"bad route timing state", "routeTimingSwitch", `{"state":"broken","off":false,"can":[],"history":[]}`, "is not one of"},
		{"bad approval kind", "approvalRequest", `{"kind":"sudo","action":"approve"}`, "is not one of"},
		{"bad approval action", "approvalRequest", `{"kind":"handoff","action":"grant"}`, "is not one of"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := s.Validate(tc.def, []byte(tc.doc))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error containing %q, got %v", tc.want, err)
			}
		})
	}
}

func TestValidateRejectsUnknownStringFormat(t *testing.T) {
	s := &Schema{defs: map[string]any{
		"example": map[string]any{"type": "string", "format": "unknown-format"},
	}}
	err := s.Validate("example", []byte(`"123"`))
	if err == nil || !strings.Contains(err.Error(), `unsupported format "unknown-format"`) {
		t.Fatalf("want an unsupported format error, got %v", err)
	}
}

func TestEveryKeywordInTheSchemaIsSupported(t *testing.T) {
	onlySupportedKeywords(t, mustLoad(t))
}

func onlySupportedKeywords(t *testing.T, s *Schema) {
	t.Helper()
	supported := map[string]bool{
		"$ref": true, "type": true, "required": true, "properties": true,
		"additionalProperties": true, "items": true, "enum": true, "const": true,
		"format": true, "minimum": true, "maximum": true, "multipleOf": true, "pattern": true,
		"maxProperties": true, "minItems": true, "maxItems": true,
	}
	var walk func(path string, node map[string]any)
	walk = func(path string, node map[string]any) {
		for keyword, arg := range node {
			if !supported[keyword] && !ignoredKeywords[keyword] {
				t.Errorf("%s: keyword %q is not supported by this checker", path, keyword)
			}
			switch keyword {
			case "properties":
				for name, sub := range arg.(map[string]any) {
					walk(path+"."+name, sub.(map[string]any))
				}
			case "items":
				walk(path+"[]", arg.(map[string]any))
			}
		}
	}
	for _, name := range s.Definitions() {
		walk(name, s.defs[name].(map[string]any))
	}
}

func mustLoad(t *testing.T) *Schema {
	t.Helper()
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDocumentIsTheSchemaItValidatesWith(t *testing.T) {
	doc := Document()
	var root struct {
		Defs map[string]json.RawMessage `json:"$defs"`
	}
	if err := json.Unmarshal(doc, &root); err != nil {
		t.Fatal(err)
	}
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(root.Defs) != len(s.Definitions()) {
		t.Fatalf("document has %d definitions, schema %d", len(root.Defs), len(s.Definitions()))
	}
	doc[0] = 'x'
	if Document()[0] != '{' {
		t.Fatal("Document returns the embedded bytes")
	}
	loop := `{"key":"k","name":"example","state":"supervising","phrase":"Supervising","reason":"r","needsYou":false,"supervisor":"answering","can":[],"lanes":{"availability":"none","items":[],"omitted":0,"usage":"not_reported"},"inactive":false,"archived":false,"accountBasis":"guessed"}`
	if err := s.Validate("loop", []byte(loop)); err == nil {
		t.Fatal("an unknown accountBasis was accepted")
	}
}

func TestSendAllowanceDescribesRenewals(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	ok := `{"configured":true,"used":3,"max":10,"remaining":7,"reserve":2,"holdingIdleWakes":true,"renewals":1,"renewedBy":"resume","renewedAt":"2030-01-01T12:00:00Z","lifetime":13}`
	if err := s.Validate("loopSendAllowance", []byte(ok)); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		`{"configured":true,"used":3,"renewedBy":"timer"}`,
		`{"configured":true,"used":3,"renewedAt":"yesterday"}`,
		`{"configured":true,"used":3,"renewals":-1}`,
	} {
		if err := s.Validate("loopSendAllowance", []byte(bad)); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestALaneSessionMustBeAnID(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	lane := func(session string) []byte {
		b, _ := json.Marshal(map[string]any{"id": "docs", "kind": "native", "name": "docs", "harness": "codex", "state": "settled", "phrase": "Settled", "sessionId": session, "sessionHome": "route"})
		return b
	}
	if err := s.Validate("workLane", lane("00000000-0000-4000-8000-0000000000c1")); err != nil {
		t.Fatalf("a session ID is refused: %v", err)
	}
	for _, bad := range []string{"--help", "/example/state/session", "00000000-0000-4000-8000-0000000000c1; rm", "example-session"} {
		if s.Validate("workLane", lane(bad)) == nil {
			t.Errorf("sessionId %q is accepted", bad)
		}
	}
}

func TestReviewItemsFollowTheContract(t *testing.T) {
	s := mustLoad(t)
	snapshot := func(field string) []byte {
		return []byte(`{"schemaVersion":2,"readAt":"2026-12-07T09:00:00Z","complete":true,
	"summary":{"loops":0,"working":0,"needsYou":0,"atLimit":0,"lanes":0,"inactive":0,"archived":0},
	"needsYou":[],` + field + `"loops":[],"accounts":{"state":"available","complete":true,"items":[]},
	"work":{"availability":"available","usage":"not_reported","pullRequests":"not_looked_up","quietAfterSeconds":86400,"items":[]}}`)
	}
	for _, field := range []string{
		"",
		`"toReview":[{"key":"k2","loop":"example-docs","kind":"wake_limit","reason":"It is close to its wake limit (186/200).","thresholdPercent":90}],`,
		`"toReview":[{"key":"k2","loop":"example-docs","kind":"another_kind","reason":"Have a look."}],`,
	} {
		if err := s.Validate("snapshot", snapshot(field)); err != nil {
			t.Errorf("%s refused: %v", field, err)
		}
	}
	for _, field := range []string{
		`"toReview":[],`,
		`"toReview":[{"key":"k2","loop":"example-docs","kind":"wake_limit"}],`,
		`"toReview":[{"key":"k2","loop":"example-docs","kind":"wake_limit","reason":"r","thresholdPercent":101}],`,
	} {
		if err := s.Validate("snapshot", snapshot(field)); err == nil {
			t.Errorf("%s accepted", field)
		}
	}
}
