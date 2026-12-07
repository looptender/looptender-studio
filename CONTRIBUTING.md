# Contributing to Looptender Studio

Thanks for helping. This guide is short on purpose.

## Build and test

```sh
go build ./...
go test ./...
gofmt -l .
go vet ./...
go run ./tools/commentcheck .
```

Go 1.24 or newer. The Go module has no third-party dependencies; keep it that way unless a pull request explains why one earns its place. Browser tests and the development server are described in [docs/development.md](docs/development.md).

Code has no comments, including doc comments, file headers and TODOs, in any language. Explain in `docs/` or the pull request instead. Go directives (`//go:embed`, `//go:build`, `//go:generate`) and a shebang are the only exceptions; `tools/commentcheck` enforces this.

## Workflow

Open a branch and a pull request against `main`. Keep each PR to one outcome. Explain the problem, the resulting behavior, and how you verified it. A local pass is not a claim about CI; cite CI with the specific run, jobs and commit. List checks you did not run.

## Commit and PR titles

Use [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/):

```text
type(optional-scope): describe the result
```

Types: `feat`, `fix`, `docs`, `refactor`, `test`, `chore`, plus `build`, `ci`, `perf`, `style`, `revert` when more precise. Lowercase, plain language, no `WIP` or `fix stuff`.

## Sign off your commits

Every commit needs a `Signed-off-by:` line matching its author:

```sh
git commit -s -m "fix(overview): show a dash when an account has no reading"
```

By signing off, you confirm that you created the contribution or have the right and any necessary employer authorization to submit it under the applicable contribution terms. Use your real name and an address you control. A GitHub `noreply` address is fine; use the same identity for author and sign-off. A sign-off records contribution origin; it is not a cryptographic signature and does not by itself accept the contributor agreement.

## Contributor agreement

Read the short [Contributor License Agreement](CONTRIBUTOR_LICENSE_AGREEMENT.md). You retain copyright and give Connor Burgess permission to license your contribution under other terms, including commercial terms. It is not a copyright assignment.

For each PR, every contributor other than the project steward must personally post the following statement in their own PR description or comment, linking the agreement revision they read:

> I have read and agree to the Looptender Studio Contributor License Agreement at [link to the agreement revision] for my contributions in this pull request.

Use a GitHub permalink to the agreement at a specific commit, and confirm you have any necessary employer authorization. Do not accept for another contributor. The maintainer verifies acceptance from every contributor before merging. Preserve third-party notices and disclose imported material and its license in the PR.

## Public data

- Use fictional loops, lanes, accounts, thread IDs, hostnames and `example.com` addresses in fixtures, tests, screenshots and docs.
- Never include real transcripts, prompts from private projects, webhook URLs, credentials or personal paths in issues, PRs, fixtures or docs.
- Add tests for behavior and failure cases. Avoid tests that restate the code.
- Do not commit built binaries or files larger than 1 MB.

## Authorship

The human contributor is responsible for their change. Do not add AI co-author trailers, credits, generated-with footers or session links anywhere.

## Security

See [SECURITY.md](SECURITY.md).
