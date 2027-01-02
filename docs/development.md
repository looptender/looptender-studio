# Developing Looptender Studio

## Run it

```sh
go run ./cmd/studio-dev
```

This serves Studio at `http://127.0.0.1:8787/s/dev/studio/` against an in-memory fixture core with fictional loops and accounts. `-churn 10s` advances fixture usage every ten seconds to watch live updates. It listens on loopback only.

### Hot reload

`go run ./cmd/studio-dev -dev` (from the repository root) serves `studio/templates` and `studio/assets` from the working tree instead of the embedded copies, through `studio.WithLiveFiles`. Templates are parsed on every request, so a template error shows as a page naming the file. The server checks those two directories every 300 ms by file size and modification time; on a change it logs the files and sends `event: reload` on `/dev/events`. The page loads `/dev/reload.js`, which listens there and reloads. After a restart the stream's `ready` event carries a new boot id, and the page reloads when it reconnects, so a Go change needs only a restart.

Without `-dev`, nothing changes: the files come from `embed.FS`, are parsed once, `/dev/*` does not exist, and no script is added. The reload script is added only to `studio-dev`'s own responses; the `studio` package never includes it.

The fixture core (`test/fixturecore`) implements `studio.Backend` and the core's HTTP API at `/s/dev/api/v2/`, with the same rules as the contract: same-origin requests only, a form value on every change, single-use reviews that expire after two minutes, a fresh review when the loop changed, and resume only for a person's session. Development controls (fixture only):

| Request | Effect |
| --- | --- |
| `POST /fixture/reset` | back to the starting data and the real time; with `?at=<RFC 3339 time>`, the fixture core and the pages Studio renders run from that time instead, until the next reset |
| `POST /fixture/advance` | move usage on by half an hour of burn |
| `POST /fixture/empty` | no loops and no accounts, as on a first run (`reset` restores them) |
| `POST /fixture/routes-empty` | no default route order written while account order is linked to it; loops that follow it stay counted and wait with no other route (`reset` restores it) |
| `POST /fixture/routes-written-empty` | a default route order written with no routes while account order is linked to it (`reset` restores it) |
| `POST /fixture/default-routes-differ` | account order is linked to a default route order written in another order, so Accounts offers the reviewed step that writes it (`reset` restores it) |
| `POST /fixture/coordinator-hold?reason=busy` | make New coordinator report a hold, in the core's words: `busy` (another launch running), `cap` (six launches in the last 24 hours), `record` (a launch record the core cannot use) or `lock` (the launch lock cannot be taken, which only `confirm` finds); an empty reason clears it |
| `POST /fixture/coordinator-runs-on?value=account` | set what New coordinator can run on: `accounts` (two accounts, no route), `account` (one account, no route), `none`, `some-unavailable` (as `account`, with two more accounts that cannot run one now), `all-unavailable` (only those two), `route-accounts` (three routes: one on a listed account, one on an unavailable account and one on an account in neither list), `older` (a core that sends routes and no `accounts` field) or `older-none` (the same without a route); an empty value restores two accounts and two routes |
| `POST /fixture/coordinator-outcome?value=uncertain` | make each confirmed coordinator launch end `uncertain` (held), `uncertain-unheld` (the hold could not be written; the text gives the stop command) or `failed` instead of `done` (empty restores `done`) |
| `POST /fixture/coordinator-changed?value=true` | make `confirm` find that something in the review changed, so it returns `review_again` |
| `POST /fixture/coordinator-telegram?value=true` | report Telegram as paired, so New coordinator offers Telegram reports (`value=false` turns it off) |
| `POST /fixture/schedules-empty` | no owned schedules (`reset` restores them) |
| `POST /fixture/schedule-executor?state=never_ran` | set when a schedule executor last made a pass: `recent`, `not_running` or `never_ran` |
| `POST /fixture/schedule-add?value=uncertain` | change how adding a schedule answers. For the choices: `older` (a core without it), `no-route`, `routes-unreadable`, `store` (the schedules cannot be read), `full` (200 schedules, also at confirm) or `route-gone` (`claude-sonnet` left the route list, so an open review of it must be redone). For `confirm`: `expired`, `changed`, `uncertain` (saved, with an error reported), `prompt-failed` or `failed`. An empty value restores normal answers |
| `POST /fixture/new-thread-cap` | Example API has used its new-thread cap, so at a limit it holds for you (`reset` restores it) |
| `POST /fixture/route-add-at-limit?value=unread` | change the `loopsAtLimit` rows of the next add-route review: `unread` (Example held's configuration and Example-site's records cannot be read; for a loop's own list, that loop's records), `many` (30 more loops, which Studio has no display name for) or `older` (a core that does not send the field). An empty value restores the normal rows |
| `POST /fixture/limits-plan?value=ready` | change what **When a limit hits** reads: `ready` (no gaps), `long` (seven steps with long names), `many` (six loops that are not coordinators), `headless` (no BB loops), `watched` (one session Looptender only watches), `fable` (coordinators on Fable 5.2, one already on Opus 5.6 and one watched, for setting fallbacks by asking), `empty` (no loops), `last-step` (a coordinator on its only fallback), `later-step` or `earlier-step` (one step, after or before the one that takes over, was never checked), `core` (the core's own example), `partial` (the read stopped early), `failed` (the read fails) or `older` (a core without it, so the view is hidden). An empty value restores a mix of BB and headless loops, two of them with a gap |
| `POST /fixture/limits-setup?value=changed` | change how setting fallbacks answers: `back` (Example API has no choice after the reset and Example mobile needs a configuration change), `before-back` (setup without that choice), `refused` (the first coordinator chosen is refused), `unknown` (whether the first one was saved is not known), `changed` (the next confirm finds a changed list, so it asks for a new review), `busy` (the next confirm finds the list of coordinators in use), `default-refused` (the default list cannot take the steps), `default-fixed` (the default list cannot be changed here), `default-missing` (there is no default list), `own-fixed` (one coordinator's own list cannot be changed here), `early` (Example docs and the default list have a step that switches early), `usual` (Codex has no saved account), `check-failed` (the first coordinator fails its check) or `older` (a core that cannot set fallbacks, so no button is shown). An empty value restores normal answers |
| `POST /fixture/headless-routes` | add three headless routes to the default route order: `claude-opus-headless`, `claude-sonnet-headless` and `codex-headless`. On a loop whose coordinator is not headless, a checkpoint can start a successor lane on the first two only (`reset` removes them) |
| `POST /fixture/headless-coordinator?key=k-api` | make a loop's coordinator headless, so its own route can start a successor lane and headless default routes join its list (`reset` restores it) |
| `POST /fixture/lane-provider?key=k-api&value=codex` | set the provider a loop's lanes run on, `claude-code` or `codex`. Checkpoint `prepare` refuses a successor lane on another provider, `confirm` asks for a new review, and the loop's own `startsLane` answers follow; the default route order's do not. An empty value removes the restriction |
| `POST /fixture/starts-lane?value=older` | answer as a core that omits `startsLane` from routes. An empty value restores it |
| `POST /fixture/route-add-efforts?value=ceiling` | change `addEfforts` and how an effort is checked when adding a route: `ceiling` (the owner's effort ceiling is medium, so `example-codex-deep` takes none), `ceiling-unread` (the ceiling cannot be read, so no effort is offered), `first` (the next read has no models, the one after it does), `no-models` (no read has models) or `older` (a core that omits the field and refuses an effort for Codex and for a loop's own list). An empty value restores every effort |
| `POST /fixture/memory-unread?value=record` | make the core report memory it could not read, in its own words: `record` (one record from a newer version, so every decision is left out and due items are refused), `file` (a file that cannot be read, with the same effect), `large` (files past the search size limit; records are complete) or `both` (`record` and `large`). An empty value restores a full read |
| `POST /fixture/memory-imports-unread?value=byte_limit` | make the core say that it compared the import proposals with only part of memory, in its own words: `memory_scan_incomplete` (`prepare` and `confirm` then refuse every accept, and reject works), `byte_limit` or `file_limit` (accepting works, and the review says so), or several separated by commas. An empty value restores a full read |
| `POST /fixture/memory-failed?value=decisions` | make one memory read fail: `index`, `due`, `imports`, `recall`, `decisions`, `record`, `shared`, or `all` of them. An empty value restores them. Studio keeps the last good lists across `reset`; open Memory with an unused `?project=` name to see a first read fail |
| `POST /fixture/memory-missing?value=stores` | make the core answer that memory is not there: `stores` (no memory store is named), `store` (no such memory store) or `shared` (no shared rules file). An empty value restores it |
| `POST /fixture/device?value=example-laptop` | set the device name the core sends in the snapshot and the away summary when identifiers are requested, at most 120 characters. The fixture starts without one, as an older core does; an empty value or `reset` removes it |
| `POST /fixture/notices?value=asked,limit` | set the notices the core sends in the snapshot, by name: `asked`, `asked-docs`, `limit`, `lane`, `hold` (with a sentence for its end) and `host`. `none` sends an empty list. With `&complete=false` the snapshot also says its read was cut off. A notice that stays keeps its id. The fixture starts without the list, as an older core does; an empty value or `reset` removes it |
| `POST /fixture/menu?notifying=false` | say whether the macOS menu is notifying. The fixture starts with it notifying, which keeps browser notifications quiet |
| `POST /fixture/menu-login?value=unasked` | say what the core sends about starting the macOS menu at login: `unasked` (offered, off, and the setup question not yet answered, so Overview asks it), `off`, `on` or `unreadable` (the saved setting cannot be read, so the switch is not offered). The fixture starts without it, as an older core or one off macOS does; an empty value or `reset` removes it |
| `POST /fixture/read-failed?value=schedules` | make one read fail: `schedules`, `routes` or `report` (a lane's report.md). An empty value restores it. As with memory, Studio keeps the last good answers across `reset` |
| `POST /fixture/route-billing?value=metered` | give Example API a metered and a local route after its first: `metered` ($3.20 of the route's $5.00 and the loop's $10.00 daily limit), `at-least` (the same with a running turn and two guessed prices), `at-limit` (the route's $5.00 spent, so it is held) or `unreadable` (the spend record cannot be read, so no amount is sent); `local` adds only a local route, and `older` answers as a core that sends no billing for any loop. An empty value or `reset` restores subscription routes only |
| `POST /fixture/lane-files?value=report-unreadable` | make one file of every Looptender lane unreadable, in the lane record and in the requests that read it, as the core does: `brief-unreadable`, `brief-too-large`, `report-unreadable`, `report-gone` (the record still lists report.md, but it is gone when opened), `transcript-unreadable`, `transcript-too-large`, `transcript-damaged` (listed as available, but `events` fails and the stream sends nothing) or `diff-unavailable` (no worktree). An empty value restores them |
| `POST /fixture/loop-history?value=all` | set the history fields of Example API and Example old: `all` (they continue each other, with a migration review, a permission request and a running Sessionpipe wake) or `unlisted` (the other loop is not listed, permission history is unavailable and the next wake is held). An empty value or `reset` removes them, as with an older core |
| `POST /fixture/unknown-error?value=limit` | make example-site wait on an error the core does not know: `limit` (its usage looks like a limit and the review names the step down), `unread` (its usage could not be read), `no-fields` (the same without a code or status, as with identifiers off) or `not-offered` (the question does not take the limit answer). `replaced` (another question is open), `closed`, `window-reset` (the shown window has reset) and `unsaved` (the answer cannot be saved) change the core without telling the page. An empty value or `reset` removes it, as with an older core |
| `POST /fixture/approvals?state=pending` | set the waiting approvals: `pending` (a handoff, an enrollment and a withdrawal), `cleanup` (one lane cleanup, with the lane disk total) or `cleanup-older` (the same from a core that sends no total). An empty state removes them |
| `POST /fixture/host?level=unknown` | set the host level: `ok`, `warning`, `critical` or `unknown` (neither load nor disk could be read) |
| `POST /fixture/carry-on?value=ready` | put example-docs, as an observed session, at its usage limit: `ready` (a command, no brief yet), `brief` (the brief is there), `next-lane` (another command), `no-reset` (no known reset time), `needs-setup` or `routes-spent` (the sentence only). An empty value or `reset` removes it, as with an older core |
| `POST /fixture/telegram?value=unreachable` | answer as a core that cannot reach Telegram: the computer notice on Overview and the notifications section of Settings carry the sentence (an empty value or `reset` removes it) |
| `POST /fixture/switching?value=true` | subscription switching on, as after its review, so Claude Code loops' at-limit tooltips name the router (`value=false` turns it off) |
| `POST /fixture/person?value=false` | treat the session as not a person's, so resume is refused; unless changes are `off` or `remote`, the session info also carries the core's `nonPersonReason` |
| `POST /fixture/changes?value=controls` | set what the session may change: `all`, `controls`, `off` or `remote`; any other value stands in for one a newer core might send |
| `POST /fixture/touch?key=k-site` | change a loop's control record, so an open review must be redone |
| `POST /fixture/lanes-unread?key=k-api` | answer as a core whose last check has no lane list for that loop, so Overview shows a dash (`reset` restores it) |
| `POST /fixture/parent-model?key=k-api&value=claude-haiku-5-5` | change a loop's model, so an open checkpoint review whose successor is now on a stronger route must be redone |
| `POST /fixture/move-check?key=k-api&outcome=moved` | stand in for the loop's next check taking a waiting move: `moved`, `not_moved`, `held`, `failed` or `refused` |
| `POST /fixture/move-block?key=k-api&reason=network_down` | make core refuse the next move review for a reason the snapshot did not show yet: `network_down` or `held` (an empty reason clears it) |
| `POST /fixture/person-moves?key=k-api&used=3&unreadable=false` | set a loop's count of threads started by a person's move, or mark it unreadable, as core reports it |
| `POST /fixture/move-to-unreadable?provider=codex` | make BB's model list for that provider unreadable, so Move to another provider shows it unavailable (`&value=false` clears it) |
| `POST /fixture/move-drop?key=k-api&drop=expired` | mark the waiting move as one the next check will drop: `expired`, `stopped`, `held` or `inactive` |
| `POST /fixture/turn-end?key=k-batch` | stand in for a headless loop's running turn ending, so continue ways are offered once the loop is paused |
| `POST /fixture/reauth-complete?attempt=<id>` | finish a pending Re-auth sign-in successfully |
| `POST /fixture/reauth-fail?attempt=<id>&reason=<reason>` | fail a pending Re-auth sign-in with that reason |
| `POST /fixture/build?value=<build>&installed=<build>` | set the build the core reports (the fixture starts at `v0.5.0-fixture`); with `installed`, a loop with a build line says the installed build differs |
| `POST /fixture/default-login-mark?value=acct-1` | mark an account as the default login (an empty value clears the mark) |
| `POST /fixture/default-login-readings-disagree?value=true` | make the core say that the default login's readings and the marked account's are too far apart to be one subscription. It does nothing without a mark; `value=false`, moving the mark or clearing it removes it |
| `POST /fixture/account-holds?value=provider` | hold after a refusal: `account` (one account), `provider` (every Claude Code account; it can be narrowed), `several` (as `provider`, but a second route was refused, so it cannot), `unlisted` (an account no longer listed) or `unread` (a hold record could not be read). An empty value removes them |
| `POST /fixture/away?state=away` | set the person's away state: `none`, `away` (a hold after a refusal needs you; BB push took the start notice), `away-clear` (as `away`, but ending it reports all clear), `away-unnoticed` (as `away`, but no channel took the start notice), `back` (just ended, with a summary), `clear` (ended with nothing to report), `clear-unread` (as `clear`, but some records could not be read while `allClear` still says true, which the core does not send, to check that Studio does not trust it), `quiet-only` (as `none`, but Routine is not available), `away-routine` (as `away`, at Routine, with one queued question and one decision recorded under the absence), `back-routine` (ended an hour ago at Routine, with two queued questions, one of them unreadable, and a decision recorded after the return; ending `away-routine` gives the same summary), `away-extended` (as `away`, at Extended with all three extras), `back-extended` (as `back`, after that), `back-lowered` (as `back`, after an agent lowered Routine to Quiet), `back-telegram` (as `back`, with two notices Telegram did not confirm and three held back over the Telegram limit), `away-notices` (as `away`, with eight permission notice entries: two are tried again, three are not and are in the Telegram count, and three are about prompts not sent or not read), `back-notices` (as `back`, with the same entries, none of them tried again and all five notices counted), `away-no-summary` and `back-no-summary` (as `away` and `back`, but the document has no summary, as when the core takes too long to build it) or `unreadable`. `away` has two digests built every 2 hours, the first not accepted by any channel, and one due within the hour; `back` has one, numbered 2. The away document honours `?identifiers=1` as the core does: without it, scope, decision files and the text of queued questions are withheld, and projects are named only to a session that may start away mode |

Both **Add route** forms (standard and a headless loop’s own list) accept a model such as `example-org/example-model`. The trimmed model is required and limited to 128 UTF-8 bytes. It cannot start with a hyphen or contain whitespace, control or format characters. The forms reject slashes in limit labels. Effort is a list built from `addEfforts`; with a core that omits the field it is typed, for a Claude Code route on the default route order only, and rejects slashes too.

The fixture offers headless routes for Claude Code and Codex subscription accounts only. `claude-d` (`acct-7`) stands for an account the catalog records as metered, so it is left out and counted in `addAccountsOmitted`, and a review request that names it is refused. For an editable list, Studio requests identifiers even when the display setting is off. The form pre-fills the first available limit label from the selected account’s standard routes when the response includes it. Only Nightly report (`k-batch`), a headless loop without its own list, can take a route of its own; BB loops say why they cannot, and loops that follow the default order show only Pin own list.

New coordinator's fixture projects are `/workspace/example-api` (a confirmed Standard agreement and a coordinator, so a slice is needed), `/workspace/example-site` (no agreement yet) and `/workspace/example-docs` (an agreement changed outside a person's review). Typed folders under `/workspace/` stand for the refusals the core gives: `example-submodules`, `example-worktrees` (per-worktree settings), `example-filter`, `example-hooks`, `example-partial`, `example-alternates`, `example-dirty` and `example-again` (a folder left by an earlier launch); `example-app` is a clean new project. Any other path is a folder the core cannot find. Refusals, holds and results use the core's exact texts and fields, including the " Nothing was started." it appends to refusals; a confirmed launch marks its loop's folder as existing, so a second review of the same project is refused as the core refuses it, until `reset`.

Add schedule's fixture folders are `/workspace/example-api` and `/workspace/example-site`; `/workspace/example-app` can be typed, and `/workspace/prompts/digest.md` is the one readable prompt file. Reviews last ten minutes. The fixture works out the next runs from the cron expression and time zone, so a reset with `at` near a clock change shows how a daily time behaves. It uses the core's texts and codes; its cron reader covers `*`, lists, ranges and steps only.

The fixture core also serves the read-only Work lane documents (without route, repository or branch names, which the core withholds) at `/s/dev/api/v2/work/<loop>/lanes/<lane>` and `…/report`, with fictional lanes under `example-api` and `example-site`.

The fixture serves `deviceActivity` at `GET /s/dev/api/v2/activity` in local sessions. It returns fictional totals for the registered loops and omits `counts` when the fixture is empty. The request takes no query parameters. Overview makes it after the page has loaded and keeps the totals in the page's memory until another view opens. A live update shows the kept totals, and reads again only ten minutes after the last answer or one minute after a failed read. A failed read shows nothing. The UI checks the UTC period, safe integers, withheld subset and coverage, including the rule that `counts` must be present exactly when `counted` is positive. An older core can return 404. There is no automatic fallback.

The `loopDiagnostics` and `loopDiagnosticCapture` definitions describe the local, on-demand `GET work/<key>/diagnostics?identifiers=1` read. The fixture core has no saved diagnostic records. The browser tests in `e2e/tests/diagnostics.spec.mjs` intercept the request with fictional responses and use the fixture’s existing loop keys in place of the opaque keys issued by core. The drawer reports a missing endpoint on older cores. There is no fallback to the full usage report.

The optional `usage.breakdown` explains positive totals in that same response. Studio checks the order, unique kinds and exact sums of the withheld reasons and message types before displaying the report. It carries “At least” from each total to its rows, independently of the history note. Opening the breakdown makes no request. Older responses without it still show totals. The browser tests cover keyboard use, live updates, a malformed refresh and counts up to the signed 64-bit maximum.

A compatible core can include up to seven `usage.days` in the same 16 KiB response. The drawer accepts responses without this field and keeps the latest context reading visible when the array is absent or empty. The [contract fixture](../test/fixturecore/diagnostics_test.go) covers a day when the window shrank. The last reading can be zero and the high can exceed the final window. The browser tests cover daily readings in Overview and Work, complete labeled counts when the drawer is too narrow for columns, and clearing a report on refresh failure or a selection change.

For daily readings, the schema patterns check comma grouping and require a positive window size. The shared contract checker also enforces the `grouped-token-count` format on all four counts. It removes the commas and checks the range from zero through `9,223,372,036,854,775,807` using integer arithmetic. Validators that ignore custom formats need a separate range check. The browser uses `BigInt` so that it can distinguish the maximum from the next integer.

The fixture core also serves the read-only memory documents at `/s/dev/api/v2/memory/index`, `memory/recall?q=`, `memory/due`, `memory/decisions`, `memory/shared` and `memory/record/<id>`, from a small fictional store.

## Contract

`test/contract/limits-plan.schema.json` and `test/fixturecore/limits-plan.example.json` are the core's `docs/schemas/limits-plan-v1.schema.json` and `docs/examples/limits-plan.json`, for the `limits/plan` read, copied from `a63d53e4598e325dd6f53a8fef20b87f83e894af`. `test/contract/schema.json` is the core's Studio API schema (JSON Schema 2020-12, schema 2), copied from `docs/studio-api.schema.json` in the Looptender repository; Studio reads snapshots of schema 1 and 2, and on schema 1 the Work page says the core does not list work yet. `test/contract` validates documents against it; the fixture tests validate every payload the fixture produces. The validator supports exactly the keywords the schema uses and fails on any other, so a schema change that needs more is noticed. Update the copy when the core's schema changes. The core requires its copy to equal the one in the Studio build it pins, so a field the core starts serving first, such as `toReview`, is described here first and reaches the core's copy with the pin.

## Checks

```sh
gofmt -l .
go vet ./...
go run ./tools/commentcheck .
node --test test/review.test.mjs
go test ./...
```

Browser tests run Playwright with axe against `studio-dev`, at 1440px (desktop) and 390px (phone) wide, in light and dark, on every page:

```sh
cd e2e
npm ci
npx playwright install chromium
npx playwright test
```

Playwright starts its own `studio-dev` and never uses a server that is already running, because the tests change the fixture and would change it for whoever else is using that server. It listens on port 8787; if that is taken, the run stops before any test. Set `STUDIO_PORT` to a port of your own when several checkouts run tests on one machine.

A computer that goes to sleep during a run fails whichever test was running, with a timeout and often no failed step, because Playwright's clock keeps counting through the sleep. The test then shows minutes instead of seconds, and its trace has a gap in which nothing was waiting. On a Mac, compare that gap with `pmset -g log` before looking for a fault in the page, and keep the Mac awake for a run you leave alone:

```sh
caffeinate -i npx playwright test
```

This stops idle sleep only; closing the lid still sleeps the Mac.

Set `SCREENSHOT_DIR` to also save screenshots there.

### Against a real core

```sh
test/realcore/run.sh ../looptender origin/main
```

This runs the fallback editor and its review against the core's own code instead of the fixture. When the commit has fallback setup in Ask, it also runs Ask's card with the core's own handling of ticks and a stand-in for the model that returns fixed forms; with an older commit those tests are skipped. It needs a checkout of the core, takes the commit named (default `HEAD`) from it without changing the checkout, and builds that commit's test world with fictional coordinators, stand-ins for `bb`, `claude` and `codex` that only fail, and an empty home folder. Everything it builds is in a temporary folder that it removes. It uses ports 8787 and 8899; set `STUDIO_PORT` and `CORE_PORT` for others. CI does not run it. Run it when the editor, the review or the core's `limits/` calls change: `test/realcore/testdata/serve_limits_test.go` uses the core's test helpers, so a build error there means those have changed.

A third project, `phone-wide-font`, runs the tests tagged `@layout` on the phone viewport with DejaVu Sans standing in for Studio's font. Studio ships no font file, so Linux draws its text in a much wider fallback font than macOS does, and a layout that fits on a Mac can overflow on CI. The fonts and their license are in `e2e/fonts`. Tests that depend on a font name it with `useFont(page, "wide")` or `useFont(page, "condensed")`; the helper adds only `font-src 'self'` to the page's content security policy.

In CI the browser job runs as six shards, each on its own machine with its own fixture server. `fullyParallel` is on so that Playwright can divide the suite between any two tests; with it off, `studio.spec.mjs` on the phone stays in one piece and that shard takes most of the time. `workers: 1` still runs the tests of a shard one after another, in file order, because they share a fixture server. A shard can start at any test, so every test must pass from a fresh fixture and never rely on the test before it.

Playwright gives each shard the same number of tests, not the same time, so one shard can take much longer than another. When the slowest shard comes near 8 minutes, add a number to `matrix.shard` in `.github/workflows/ci.yml`; the total follows from the list. Before running, each job runs `e2e/check-shards.sh`, which fails if its shard is empty or out of sequence, or if the tests listed by all the shards are not exactly the tests of the whole suite, each once. To check a split locally, give it a shard, that shard's position counted from 0, and the total:

```sh
cd e2e
./check-shards.sh 6 5 6
```

The job does not run `playwright install-deps`. The GitHub runner image already has every library Chromium needs, and that step only added fallback fonts for other scripts, downloaded from a mirror that sometimes took minutes. If a new runner image lacks a library, Chromium does not start and every browser job fails.

### Against the real core

The fixture core says what the core is expected to say. To see what it does say, let a core commit serve this checkout's pages, for the **Unknown error** question in a loop's detail:

```sh
test/realcore/run-studio.sh ../looptender <commit>
```

The script copies that commit to a temporary folder, points its Studio module at this checkout, and starts it on a port of its own (`CORE_PORT`, 8899 by default) with a temporary home and fictional loops. It then runs `e2e/real-studio` on desktop and phone and removes the copy. The core checkout is only read, and no agent, account or live loop is used. CI does not run it: run it when either side of that contract changes, and name the core commit in the pull request.

## No comments

Code carries no comments: not in Go, JavaScript, CSS, HTML templates, YAML or `.gitignore`. Names and structure explain the code; explanations go in `docs/` or the pull request. Only what a tool needs is allowed: Go directives such as `//go:embed` and `//go:build`, and a shebang. `tools/commentcheck` enforces this in CI and in `go test ./...`. The Go checks in CI (`gofmt`, `go vet`) do not ask for doc comments; no linter that does is configured.
