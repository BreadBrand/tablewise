# Remove code comments; keep decisions in the specs

Status: draft, awaiting review
Date: 2026-10-02

## Problem

The codebase carries about 550 comment blocks: roughly 240 in Go source, 120 in Go tests, 110 in TypeScript source, 50 in TypeScript tests, 40 in CSS, plus a few in SQL migrations, `index.html` and one shell script. About 260 of them run three or more lines, and most of those record why something is the way it is: the 30 second cache window, best-effort secondary fetches, the grocery regenerate rules, accepted unit spellings.

The project's position is that comments are a bad practice. Code should explain itself through names and structure, and decisions and their reasons belong in the specs, where they can be read, searched and kept consistent in one place instead of drifting next to the code they describe.

## Goal

After this work, no tracked source file contains a comment except tool directives, and every decision that used to live in a comment is recorded in the specs. Behavior is unchanged.

## Decisions

1. **Decisions live in the existing specs plus one new log.** Contract and data rules go into `docs/api-contract.md` and `docs/db-schema.md`. Everything else (UI behavior, caching, loading, live sync, UX choices) goes into a new `docs/decisions.md`, grouped by area, each entry a short decision plus its reason.
2. **Tool directives stay.** They configure tooling and are not documentation: `eslint-disable-next-line`, `@ts-expect-error`, triple-slash references, and any build tag or `go:` directive. Free text attached to a directive (for example the reason after `@ts-expect-error --`) is removed; the reason moves to the decisions log if it is a real decision.
3. **No new comments, including TODOs.** Follow-ups go in `docs/backlog.md`. This rule is already in the global `CLAUDE.md`.
4. **Markdown documents are prose, not comments**, and are out of scope. Tool-generated asset metadata (for example the Inkscape header inside the SVG files) is left alone; see Open questions.

## Scope

Tracked files with comments, by language:

| Language | Comment forms | Notes |
|---|---|---|
| Go | `//` lines and trailing `//` | about 1,100 lines including tests; no build tags or `go:` directives found |
| TypeScript, TSX | `//`, `/* */` | about 510 lines including tests; 2 `eslint-disable-next-line`, 1 `@ts-expect-error`, 1 triple-slash reference in `vite.config.ts` are kept |
| CSS | `/* */` | 33 blocks across 29 files |
| SQL | `--` | 28 lines in the migrations |
| HTML | `<!-- -->` | `index.html` |
| Shell | `#` | `scripts/gen-sqls-config.sh` only; shebang kept. `docker-compose.yml` has no comments |

## Triage

Every comment is sorted into exactly one of three outcomes:

- **Restates the code** (the comment says what the next line plainly does): delete.
- **Explains something confusing**: change the code so it no longer needs explaining, by renaming or extracting a small function. Only what the comment was explaining; no unrelated refactoring.
- **Records a decision or a reason**: write the decision into the specs, then delete the comment. Comments that already point at `docs/bugs.md` or the API contract only need the pointer's content to exist in those documents.

Test comments follow the same rules. A comment that only describes what a test checks becomes a better test name. A comment that records why a behavior is required becomes a decision entry.

Duplicate rationale (the same decision explained in several places) becomes one entry.

## Decisions log format

`docs/decisions.md` is grouped by area (auth and accounts, recipes, planner, grocery list, live sync, ingredient identity, UI and loading). Each entry is:

- a one-line statement of the decision,
- the reason, in one to three sentences,
- the feature it applies to, named in feature terms, not file and line numbers (the code changes under it).

Entries that belong to an existing spec (an API field, an error code, a table constraint) go in that spec instead and are not repeated in the log.

## Order of work

Docs come first so nothing is lost. Each step is its own pull request.

1. **Specs.** Triage every comment. Write the decisions into `docs/api-contract.md`, `docs/db-schema.md` and `docs/decisions.md`. Nothing is deleted yet.
2. **Go.** Rename or extract where triage called for it (separate commits), then strip comments mechanically (separate commit).
3. **TypeScript and TSX**, same two-phase shape.
4. **CSS, SQL, HTML, shell.**
5. **Enforcement** (optional, see below).

Stripping touches nearly every file, so it must not overlap other work. At the time of writing there are no open pull requests and no remote branch ahead of `main`.

## Tooling

Comments are removed with real parsers, never regular expressions, because comment markers appear inside strings (`http://`, SQL string literals, dollar-quoted bodies).

- Go: the standard `go/parser` and `go/printer` with comments dropped, preserving directive comments.
- TypeScript and TSX: the TypeScript compiler API, removing comment ranges that are not on the directive allowlist.
- CSS: a CSS-aware tokenizer that respects strings and `url()`.
- SQL: a tokenizer that respects quoted strings and dollar-quoting.
- HTML and shell: small purpose-built scripts, covering one file each.

After stripping, runs of blank lines left behind are collapsed.

Mechanical strip commits are kept separate from rename and extraction commits and are added to `.git-blame-ignore-revs`, so `git blame` skips them.

## Verification

For every mechanical strip commit, a verifier parses the file before and after and asserts the non-comment token stream is identical. That proves the commit changed comments only. Rename and extraction commits are verified by the normal checks.

Normal checks per pull request:

- Go: `go build ./...`, `go vet ./...` and the tests with a real Postgres. Tests run one package at a time (`-p 1`) and read the repo-root `.env`.
- Frontend: `vitest run`, `tsc -b`, `oxlint` (the existing warning count must not grow) and `vite build`.
- Migrations: confirm that editing applied migration files is safe. golang-migrate tracks versions, not file contents, but this is verified against the migration tooling in use before any SQL file is touched.

## Enforcement

A small check, run in CI, fails when a tracked source file contains a comment that is not on the directive allowlist. It reuses the same parsers as the stripping tools. This is optional and decided at step 5, after the cleanup shows how noisy a rule would be.

## Out of scope

- Rewriting or reorganizing the markdown documents beyond adding the captured decisions.
- Refactoring beyond what a specific comment was explaining.
- Changing behavior of any kind.

## Risks

- **Lost context.** A reason that is not captured before deletion is gone. Mitigation: specs are written and reviewed first, and the strip commits are separate and reversible.
- **Merge conflicts.** Mitigation: do the work while nothing else is in flight, and keep each language in one pull request.
- **Over-eager deletion of directives.** Mitigation: the allowlist, and the token-stream verifier fails any commit that touches non-comment code.

## Open questions

1. Leave the Inkscape metadata comment inside the two SVG files? Default: yes, since these are exported assets and not hand-written code.
2. Add the enforcement check in this effort, or defer it? Default: decide after step 4.

## Success criteria

- Zero comments in tracked Go, TypeScript, TSX, CSS, SQL, HTML and shell files other than allowlisted directives.
- Every decision from the removed comments is findable in `docs/api-contract.md`, `docs/db-schema.md` or `docs/decisions.md`.
- All checks green, with the lint warning count unchanged.
- No behavior change.
