# Looptender Studio

**One calm place for all your agent work.**

[Looptender](https://github.com/looptender/looptender) keeps coding agents working across the harnesses, accounts and models you already use. Looptender Studio is its own interface: the place you open to see what is running, what it is costing your subscriptions, and what is waiting for you.

Use Studio to supervise work across your tools and respond when an agent needs you.

> **Alpha.** Looptender Studio is alpha software until version 1.0, like Looptender itself. Its screens and the API it reads can change between releases. Report bugs on the [issue tracker](https://github.com/looptender/looptender-studio/issues) and security problems as described in [SECURITY.md](SECURITY.md).

## The goal

Open one page, on your desk or on your phone, and know at a glance whether everything is fine. If it is, there is nothing to read. If something needs you, the count is at the top and one click away.

## What it shows

- **Overview.** See what needs you first, including approvals and wake-limit warnings. Below that you can read device activity, check account usage and inspect loops and lanes. Each loop shows its state in words, with a small track that shows a hold or a limit by its shape as well as its colour. Select a loop for its detail: lanes, route, wakes used and its pause, stop or resume. **Move to…** appears only in a person's local session and lists only the routes Looptender's review would allow now; picking one opens that review. **Move to another provider…** appears for a loop whose first route is a BB thread on its own route list: it lists the providers, models and efforts BB offers, so nothing is typed, and opens Looptender's review, which adds the route and asks one move to a new BB thread in the same BB project and environment. The detail then shows the move waiting for the loop's next check (or that the check will drop it) and, from that check, whether it moved, did not move, was held, failed or was dropped, in Looptender's own fixed words.
- **Work.** Select a coordinator to review the available actions, such as Pause or Stop. In the wide table, the coordinator row shows the route and, when available, wakes used against the limit. The PR and Report cells are blank. Lane rows show the report outcome when available and dashes for Route, PR and Usage.
  - **Find earlier work.** Use **Earlier lanes** for stale BB listings. For a BB lane, **Last** shows when the list was recorded. Check **Retired** for retired coordinators missing from **All**.
  - **Organize the list.** By default, each group lists coordinators by most recent activity. In **All**, drag the grip to move coordinators within a group or lanes within a coordinator. You can also tap the grip for controls or focus it and use the arrow keys. **Reset order** restores automatic sorting. Preferences stay in this browser. BB lanes without stable keys reset on refresh.
  - **Clean up failed and settled lanes.** In **All**, choose **Hide** on a row or use **Hide failed** or **Hide settled** above the table. Close the selected lane first if you want to hide it. Use **Show hidden** and **Restore** to bring one back, or **Restore all** for the whole list. Hiding a row leaves supervision unchanged. Waiting reports stay visible and **Needs you** keeps every match.
  - **Inspect a lane.** Open a Looptender lane to see its brief file name and short digest, recorded transcript, diff and PR details when available. Choose **Open report.md** to read the report. BB lane briefs, reports and transcripts stay in BB.
  - **Start a coordinator.** In a person’s local session with changes enabled, **New coordinator…** lets you review the project, route, working agreement, lanes, messaging permissions, commands, writable folders and first message before starting a headless Claude Code coordinator.
- **Device activity.** In Overview with a compatible local core, choose **Read activity** to see seven UTC days of checks that sent nothing, wakes withheld, messages sent and session resets. Withheld wakes are included in checks that sent nothing. The report shows how many registered loops contributed, including inactive and archived loops. Missing histories are excluded. If a contributing history is incomplete, each affected count shows “At least” or “0 recorded”. **Refresh** reads again. **Hide** clears the report. This works with identifiers hidden and changes off. It does not measure cost or token use.
- **Loop diagnostics.** With a compatible local core, show identifiers in Settings, select a loop in Overview or a coordinator in Work, then choose **Read diagnostics**. This works even with changes off. The drawer separates checks that sent nothing, wakes withheld and messages sent over seven UTC days. “At least” marks a lower bound. The latest context reading shows how full the window was. Saved PR checks and reviews can include the repository, PR number and short commit ID. **Refresh diagnostics** reads local records again without contacting GitHub. Studio keeps these results out of browser storage and clears them from the drawer when you hide diagnostics, hide identifiers or switch loops.
- **Open session.** A headless loop's detail shows whether a turn is running now and its saved session. **Open session**, in the drawer's actions under Resume… and Pause…, lists how to open it in the provider's app or a terminal. Every way lets you type, so each waits until the loop is held and no turn is running: **Pause for me…** pauses a loop that is not held (an existing hold is never changed), and **Hand back…**, the main action while the loop is paused for you, lifts only that pause. Pause before you type: a wake on a running loop resumes the same session ([looptender#1103](https://github.com/looptender/looptender/issues/1103)). Ways nobody has tried yet are marked Unverified. The session is read only while a loop's detail is open, on Overview and Work; with changes off it is shown read-only with the reason. Studio opens apps only; terminal commands are for copying.
- **Needs you.** Held loops, pending approvals and lanes that need a person, under Work's Needs you filter; one count, shown on Work in the sidebar and linked from Overview.
- **Accounts.** Every account you use, from every provider, with its two tightest usage windows, the soonest reset, burn and when it runs out. A window's short label (`5h`, `Week`, `Gemini 5h`) opens what it is ("Weekly window for Gemini models") on a tap, click or Enter. An account Looptender cannot read yet says "no reading" instead of disappearing. Accounts are grouped by provider, and each group says whether its sessions can switch accounts at a limit: a switch for Claude Code, turned on or off after a review, and "CLI only" or "n/a" for the others. The default route order has its own strip, with the loops that follow it and a switch that links it to your account order; when the two differ, Studio says so and offers the reviewed step that writes it. Each loop's detail, and the Routes page, show one line of what it does at a limit: the next route, waiting for the reset, or held. Each provider says which account is in use and which is next at a limit, without reordering your list. **Re-auth…** shows the provider's sign-in address with Copy link and Open link, so you can sign in from the browser profile that holds that account; the dialog closes by itself when the sign-in finishes.
- **Remove an account.** Open Accounts in a person’s local session with changes enabled. Choose **Remove…** under the account name, review the loops and routes that reference it, then confirm. Removing the catalog entry leaves your provider login and credentials in place.
- **Skills.** Select a skill and choose **Read instructions** beside a personal copy. Drag the divider or use the arrow keys to make more room. On a phone, use **Back to list** to return to the selected row. With a compatible local core and changes enabled, **New skill** and **Edit skill** show a review before saving one personal SKILL.md. Synced copies stay read-only.
- **Memory.** A read-only window into your project's Cortex memory: the index, search, what is due, recent decisions, and each record with where it came from and what it replaced. A Shared entry shows the rules that apply to every project and which projects have read the current revision.
- **Reading space.** On desktop, close Ask for a wider Overview or Work table. Drag the right panel divider or use the arrow keys to resize it. Double-click or press Enter to reset it. Your browser remembers the width and whether Ask is closed.
- **Navigation.** Jump to an account provider or a section in Routes, Memory and Settings. Drag the divider to widen a memory record. On phones, **Back to list** returns to the selected memory record. Filter schedules by those that need attention or are disabled.
- **Ask.** A panel beside the overview for questions about your loops and memory, answered on a route you choose in its settings. A question that ends without an answer says why in a few words, such as "Program not found" or "Timed out", with the detail in its tooltip.
- **Live.** The page updates as things change, without reloading. When it stops getting updates, it says so and what to do; otherwise it shows nothing.
- **Light and dark**, with a sidebar on a desktop (icons only on a narrow window) and tabs along the bottom on a phone, where **More** holds Skills, Schedules, Settings and Ask. A table wider than its window scrolls inside its own box and fades at the edge that has more.

## Key details

- **Served by Looptender.** Studio is a Go package that the Looptender runtime serves from your own machine. There is nothing separate to install or keep running.
- **Your checks stay in charge.** Approving, refusing and resuming go through Looptender's API, which applies its person-only checks, including a presence check such as Touch ID where your machine has one. Studio cannot act on its own and an agent cannot approve through it.
- **Identifiers.** The Settings choice applies across this tab for the current Studio session. It can reveal paths in Schedules, route IDs and limit labels in Routes, handoff details in Approvals and file names in Away. Away can show question text only to a person who can start Away. When you can edit routes, Studio requests route and account IDs even with identifiers hidden. Local Studio already shows lane titles and hold notes. Showing identifiers alone never loads loop diagnostics. Remote Studio cannot request loop diagnostics. A recorded Looptender lane transcript can appear even with identifiers hidden.
- **Small on purpose.** Looptender renders the pages with hand-written CSS and JavaScript. No file browser or plugin system.

## Run it locally

You need Go 1.24 or newer.

```sh
git clone https://github.com/looptender/looptender-studio.git
cd looptender-studio
go run ./cmd/studio-dev -dev -churn 5s
```

Open the address it prints, `http://127.0.0.1:8787/s/dev/studio/`. It shows fictional loops and accounts from a built-in fixture, with usage moving every five seconds. With `-dev`, templates, CSS and JavaScript are read from the working tree, and the open page reloads itself when you save one. After a change to Go code, stop it and run the command again; the page reconnects and reloads on its own. The development server listens on your own machine only.

## License

Looptender Studio is source-available under the [Sustainable Use License, Version 1.0](LICENSE), the same as Looptender: free for personal use and for your company's own internal work. See [LICENSING.md](LICENSING.md) for what needs a commercial agreement, and [CONTRIBUTING.md](CONTRIBUTING.md) to contribute.
