# How Looptender Studio works

Studio is one Go package, `github.com/looptender/looptender-studio/studio`. It renders its pages on the server with `html/template`, embeds its templates and assets with `embed.FS`, and keeps the page current over server-sent events. It has no third-party Go dependencies.

## Mounting

The Looptender runtime imports the package and mounts the handler at `/s/<segment>/studio/`, behind its own request guard and session:

```go
mux.Handle("/s/<segment>/studio/", http.StripPrefix("/s/<segment>/studio", studio.New(backend)))
```

Studio never handles authentication, cookies or the listener. A request for `/s/<segment>/studio` without the trailing slash is redirected to `studio/`, so every URL the page uses can be relative.

## Reading: the Backend

`studio.Backend` is the interface the runtime implements in-process. Its payloads are the JSON of the core's Studio API (schema 2): `Info`, `Snapshot`, `Subscribe` (each new snapshot until the context ends), `Prepare` and `Confirm`. Studio decodes snapshots into the typed structs in `api.go` and refuses a snapshot whose `schemaVersion` it does not read (it reads 1 and 2); the page then shows an error line instead of guessing. A core that also implements the optional `studio.WorkBackend` (`WorkLane`, `WorkReport`) serves the Work page's lane documents; without it the Work list still shows, and a lane's brief says the core does not serve lane documents.

| Path under the mount | What |
| --- | --- |
| `/` | Overview; `?loop=<key>` adds that loop's detail |
| `/accounts` | Accounts |
| `/memory` | Memory; `?q=` searches, `?record=<id>` shows a record |
| `/board?view=…&loop=…` | a view's live content alone, for a refresh or an in-page move to a loop's detail |
| `/events?view=…&loop=…` | `event: board` frames with freshly rendered content: once at connect, after each snapshot from `Subscribe`, and every 15 seconds so ages stay current; `: keep-alive` every 25 seconds; `retry: 5000`. For Memory a frame carries only the counts the sidebar shows. |
| `/assets/…` | `tokens.css`, `studio.css`, `studio.js` |

Every other method than `GET` and `HEAD` is answered with `405`. Studio serves nothing that changes anything. The Memory search is a `GET` form, so the content security policy allows `form-action 'self'`.

### Memory reads

A backend that also implements `studio.MemoryBackend` (`MemoryIndex`, `MemoryRecall`, `MemoryDue`, `MemoryDecisions`, `MemoryRecord`) feeds the Memory page. Their payloads are the proposed read-only `memory/*` documents of the core's Studio API; the fixture core implements them, and `test/contract/schema.json` carries their definitions. A backend without them gets a Memory page that says the core does not serve memory reads yet. Studio asks only for record ids that match `^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`, drops invalid UTF-8 from a search and cuts it to 200 bytes on a character boundary.

## Changing: straight to the core

Approve (a resume, in schema 1) goes from the browser to the core's own API at `../api/v2/`, never through a Studio route:

1. `GET ../api/v2/` for the session's form value.
2. `POST ../api/v2/loops/<key>/prepare` with `X-Keepgoing-Form` and `{"action":"resume"}`. The core answers with a review of the exact change, or a refusal.
3. The page shows the review in a dialog. Confirming sends `POST ../api/v2/loops/<key>/confirm` with the review's single-use form value.
4. The page shows the core's result text. A `review_again` result offers a fresh review.

So the core's guard sees the person's own browser request, and its person-only checks (a person's session on a panel a person started, an unchanged control record, a presence check where one applies) decide. Studio holds no form value, token or credential of its own.

## The pages

A labelled sidebar holds Overview, Accounts, Memory, Skills and Ask, with counts for what needs the person and what is due. Below 760px it becomes a tab bar along the bottom.

- **Overview**: a Needs you count in the header that links to Work filtered to Needs you (with an older core that sends no Work data, to the loops table); a neutral To review list of approval requests and loops whose wakes used are at 90% or more of their cap, each under its loop's display name (the core's raw name in a tooltip) and route; a usage strip with one card per account, naming its provider (the core's `providerName`) unless the label already is it, then its two tightest windows, each a label (`5h`, `Week`, `Gemini 5h`), a percentage and its own bar. The label is a button that opens what the window is ("5-hour window for Gemini models") in a popover, by tap, click or keyboard, with the same text as its tooltip. Every card has the same rows (name, provider, two windows), so bars line up across cards; a missing window or no reading keeps its row with an empty track; and the loops-and-lanes table: loop, state, route (account and model, or harness), lanes, burn of its account and last check, with lanes nested under their loop. A lane is named by its conversation's title, or "Lane N" without one, and the core's short `reason` is a note on its state. Failed lanes, and every lane of a list recorded before the loop was held (`stale`), fold behind one "Finished or failed N" row. Inactive and archived loops are one collapsed row.
- **Cadence track**: beside each loop's state, eleven marks drawn from the state alone: a filled mark for supervising, a gate for waiting for a person, a limit mark, a failure mark, all empty for a resting loop. It repeats the state by shape, so a hold or a limit does not rely on colour; it is not a history of checks, which the API does not carry, and its tooltip says so.
- **Loop titles**: everywhere a person sees a loop, Studio titles it project and role, `Project · Role` (`Example API · Coordinator`), from the core's `name`, `project`, `nameSource` and `internalName`. Studio splits a display name at its separator (` · `, ` — `, ` – `, ` - `, ` | `; a colon is not one) or at the project's name, writes a lower-case project with a capital and an all-caps or all-lower role in sentence case, keeps all-caps words of two to four letters as written (`ACP`, `API`, `CI`, `QA`), and uses one spelling of a project across its loops, never an all-caps one when another exists. A name that is only the internal name becomes a tidy form of it (`example-docs` → `Example docs`). When two loops would share a title, each gets its route (`Nightly report · codex-a`); when title and route still match, as for a successor coordinator on the same account, each gets its internal name too. The internal name shows in the loop's detail panel, as a small identifier with a Copy button, and under the title of a loop's review dialog ("Loop name: …"). Review titles and results the core writes with the internal name show the title instead, replacing the name only where it stands as a whole word. A core that sends no `internalName` gets no identifier row and no Copy button, since its `name` may be a display name the CLI does not accept. Stored names are never changed.
- **Loop detail**: state, reason, last check, burn, lanes (with each reason written out, and finished or failed ones folded), "Wakes used N of M" (the snapshot's `sends`, explained in a note), route, the reason's age ("note from 41h ago"), and the changes the core lists in `can`. Work's coordinator detail shows the same controls from the same template, so both share one review path, and a "To review N" link to Overview's To review list when the loop has approval requests waiting. From 1180px wide it is a pane in the right-hand column, in place of Ask; narrower, it is a drawer over the page. Escape or the close button goes back to the overview.
- **Accounts**: every account from every provider, with the provider's display name: its Tightest and Next windows (each named, the name opening what the window is in a popover by tap, click or keyboard, with a used percentage and a bar; windows past the two tightest are not shown, though the runs-out cell names any window that runs out first; Studio orders windows tightest first, as the core does), soonest reset, burn (the highest rate across the account's windows, in points per hour), when a window runs out before its reset, loops on the account, and when it was read. When the core reports `accounts.providers`, a line per provider above the table says which accounts are in use and which is next at a limit, as the core worded it (accounts loops run on, and the router's last answer beside them when switching is on), with next as the router's own answer when switching is on, or the first with room in the person's order otherwise, each account with the age of what placed it, and the two rows carry a small "in use" or "next" chip. Rows stay in the person's order; a used-up account skipped over stays in its place, marked used up by its own reading. Unknown is shown as unknown. An account without a reading says "no reading" with the core's reason in a note. When the core reports `accounts.switching`, a "Switch subscriptions at a limit" switch sits above the table with the core's one-line state and any login problems it names; turning it on or off is a person-only account action (`set_subscription_switching`, prepare and confirm), hidden in remote mode like the default route order switch. Turning it on also installs or repairs the router's background service when the core's review says it will, so the person never needs a terminal; Studio shows the core's review lines and result as sent and adds no command text of its own.
- **Skills** (read-only): the agent skills in each harness's folders (Claude Code, Codex, Gemini, Antigravity, `~/.agents`, and project folders), grouped by name, from the core's `GET api/v2/skills` through the optional `SkillsBackend`. Each skill names the folders it is in, the way a person knows them (the core's `folder`: `~/.claude/skills`, or `example-app/.claude/skills` for a project), with the harness and "Your Folder" or "Project · name". A skill in several folders says "2 Folders · Identical" or "2 Folders · Contents Differ"; when they differ and the core sends `modifiedAt`, the newest copy is marked Newest and each copy says when it was modified. The content hash is only behind each copy's Identical / Same as / Differs button, and the caveats (SKILL.md only; being in a folder does not prove a harness loads it) behind the note beside Contents. Labels are Title Case; filters read All, Differ and In Several Folders. A partial read names the folders that could not be read. An older core without `folder` falls back to harness and scope. Full paths are identifiers and are not shown until Studio has a "Show identifiers" switch. Nothing on the page installs, moves, copies, syncs, deletes or enables a skill.
- **Memory**: the private reach marker, a `cortex recall` search, `cortex due` obligations, recent decisions and the `MEMORY.md` index on the left, and the selected record on the right: claim, the person's words, provenance, supersession and related records. Resolve and Defer only open the note "Confirm on your device · nothing changed"; Studio has no route that changes memory.
- **Ask**: docked on the right of the overview from 1180px wide, opened from the sidebar or an Ask button elsewhere, and full screen on a phone. It reads "Not connected yet · Nothing is sent · no answers"; its input is disabled.

Every value comes from the core. A missing reading is a dash with the core's reason in a note, never a zero. Lane rows show a dash for burn while the core reports `lanes.usage` as `not_reported`.

## Look

Tokens live in `studio/assets/tokens.css` and match the Looptender brand's Direction B ("Orbital Control") values used on the public site. Ordinary facts use neutrals and the brand blue; amber marks only what needs the person, red only what is wrong. Panels have uniform 1px borders. The theme follows the system and can be set to light or dark from the sidebar (the top bar on a phone); the choice is kept in local storage. Notes open as popovers from a small button, so they work by touch and keyboard as well as by hover.

The page has no inline script or style, so its content security policy allows only its own assets.
