# Looptender Studio

**One calm screen for all your agent work.**

[Looptender](https://github.com/looptender/looptender) keeps coding agents working across the harnesses, accounts and models you already use. Looptender Studio is its own interface: the place you open to see what is running, what it is costing your subscriptions, and what is waiting for you.

It is not another coding harness or chat app. Conversations stay in the tools where they live; Studio shows the work around them and lets you answer what needs a person.

> **Alpha.** Looptender Studio is alpha software until version 1.0, like Looptender itself. Its screens and the API it reads can change between releases. Report bugs on the [issue tracker](https://github.com/looptender/looptender-studio/issues) and security problems as described in [SECURITY.md](SECURITY.md).

## The goal

Open one page, on your desk or on your phone, and know at a glance whether everything is fine. If it is, there is nothing to read. If something needs you, it is at the top, with the one action it needs.

## What it shows

- **Overview.** Loops, their lanes and your accounts, each with its state and usage: how much of each window is used, when it resets, and how fast each account and lane is burning through it. Numbers and short labels; the fine print is in tooltips.
- **Needs you.** Questions, holds and approvals from every loop in one list, each with its action: approve, refuse or resume.
- **Live.** The page updates as things change, without reloading.
- **Light and dark**, and laid out for phone width as well as a desktop.

## Key details

- **Served by Looptender.** Studio is a Go package that the Looptender runtime serves from your own machine. There is nothing separate to install or keep running.
- **Your checks stay in charge.** Approving, refusing and resuming go through Looptender's API, which applies its person-only checks, including a presence check such as Touch ID where your machine has one. Studio cannot act on its own and an agent cannot approve through it.
- **Reads, does not watch.** Studio shows what Looptender records: states, counts, usage and requests. It never reads conversation text.
- **Small on purpose.** Server-rendered pages, hand-written CSS and a few lines of script. No chat view, history browser or plugin system.

## License

Looptender Studio is source-available under the [Sustainable Use License, Version 1.0](LICENSE), the same as Looptender: free for personal use and for your company's own internal work. See [LICENSING.md](LICENSING.md) for what needs a commercial agreement, and [CONTRIBUTING.md](CONTRIBUTING.md) to contribute.
