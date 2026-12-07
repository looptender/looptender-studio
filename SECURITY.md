# Security

## Reporting a vulnerability

Use GitHub private vulnerability reporting on this repository. Do not open a public issue for a security problem. Include the version, the setup with secrets removed, and steps to reproduce.

## What this interface touches

Looptender Studio is a page served by the local Looptender runtime. It reads the runtime's API and shows it. It holds no credentials of its own, reads no transcripts, and never edits, commits to or merges a repository.

Every change a person makes through it, such as approving a request or resuming a loop, is sent to the runtime's API, which applies its own person-only checks (including a presence check where the machine has one). Studio has no way around those checks: it serves no endpoint that changes anything itself.
