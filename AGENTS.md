# AGENTS.md

## The project

FinancePlus: a **personal** finance desktop app (1 dev, no server of its own) with
**double-entry bookkeeping** underneath (GnuCash-like rigor) and an interface made for people who
are not accountants. Runs locally; multiple **independent ledgers** (one SQLite file each);
optional per-ledger sync to a cloud-synced folder (one encrypted file, sent and received manually);
statement import (OFX from Nubank and other banks, Mercado Pago CSV and PDF); classification
through **tags**; budgets, recurrences, credit card statements/installments, dashboards.

**Sources of truth** (open the one the task touches; the `technical-decisions.md` index first):
- `docs/project.md`: scope, concepts, feature areas, milestones, open questions.
- `docs/technical-decisions.md`: stack, conventions, architecture and core data model, plus the index
  of the per-area files in `docs/decisions/` (open the one for the area you touch). Do not silently
  contradict; if a choice needs to change, propose updating the document (with a row in
  `docs/decisions/changelog.md`).
- `docs/backlog.md`: current and upcoming milestones, technical tasks and *Open checks*; finished
  milestones and tracks are archived one file each in `docs/backlog/` (skill `archive-milestone`),
  finished technical tasks and changes without a story in `docs/backlog/technical-tasks-done.md`.
- **Design system "FinancePlus Pomar"**: its source is `docs/design-system/` (start at its `README.md`, then
  the component READMEs and `density.md`, `data-viz.md`, `amounts.md`, `status.md`, `dialogs.md`): tokens,
  components, and content rules for amounts, statuses, density, and data viz. UI work follows it; do not
  invent colors, sizes, or badge variants. The app imports a copy of its CSS and tokens from
  `frontend/src/lib/design/` (a test keeps the two equal). A design change edits `docs/design-system/` in
  the same commit as the code; the published view (https://claude.ai/artifact/VXSBayBiSHiHnGgRX6gCfJ) is
  updated from it, once, after the user approves the change.
- `docs/design-brief.md`: history only (the brief that produced the design system).

**`docs/` is the source of truth and reference for the current state of the project, always.**
Every significant change is recorded there in the same piece of work that makes it, not later:
- Shipped or changed behavior, new stories or requested additions, scope changes: update
  `docs/backlog.md` (story and criteria, checkboxes). What was not verified stays unchecked in the
  story and gets a line in *Open checks* (`docs/backlog.md`); a change without a story gets one line in
  `docs/backlog/technical-tasks-done.md`.
- Technology, data model, contracts, conventions, and UX behavior shared across the app (for
  example a field or component that must behave the same everywhere): update
  `docs/technical-decisions.md` and add a row to `docs/decisions/changelog.md` (one or two
  sentences: what changed, why, which section; the detail lives in the section).
- Scope, concepts, milestones, open questions: update `docs/project.md`.
- If code and `docs/` disagree, fix whichever is wrong in the same change; never leave the
  documents describing something the app no longer does. A change is not done until `docs/` says
  so. Purely internal refactors with no visible or contractual effect do not need a row.

## Where the work stands

Current and next work live in `docs/backlog.md` and `docs/project.md`; this file does not track
them. Work on the current milestone's stories in dependency order. Outline milestones are not
implemented until detailed, without blocking them in schema or design. Tick story checkboxes when
done; unverified items go to *Open checks*.

## Core domain rules (non-negotiable)

- **Accounts are real things** (bank accounts, cards, wallets, investments, loans). `Income` and
  `Expenses` are counterpart accounts that receive splits directly, with few optional
  subaccounts. Classification is done **only with tags**, never accounts: there are no
  categories, no tag groups and no exclusive groups (removed in M2-S11).
- Every transaction has **two or more splits summing to zero** (debits positive, credits
  negative). Transaction and split writes go through `internal/bookkeeping`, which validates
  balance. Every ledger write runs in `db.Write` and its variants (one DB transaction that
  increments `meta.change_counter`); docscheck refuses `BeginTx` elsewhere. Two meta writes stay
  outside on purpose (`technical-decisions.md`, SQLite).
- **Money is `int64` centavos** in Go and `INTEGER` in SQL. Never floats. The frontend formats.
- Tags live at **split level** and form **trees** (`parent_id`). A split takes any number of tags
  but **at most one per tree** (same root ancestor: parent and child, siblings or cousins of one
  tree never go together); tags of different trees combine freely. "Uncategorized" does not
  exist: what needs review is a posted transaction with an `Income`/`Expenses` split that has
  **no tags**.
- **Ledgers never mix**: no `ledger_id` columns, no cross-ledger queries, no global `*sql.DB`;
  services get the open database from the session holder.
- **No cascading deletes** of accounts with history (`ON DELETE RESTRICT`).
- `CHECK` constraints are a second line of defense; the domain layer validates first.
- Forecast entries (`status = 'forecast'`) never count in balances or realized figures.

## Architecture: thin-layer principle

All the core lives in pure Go packages **with no Wails imports**. Wails is only the shell
(window, dialogs, bindings, events). Non-negotiable: it keeps framework changes cheap.

```
main.go               # Wails v3 entry point (shell only)
frontend/             # Svelte 5 + TS; copy of the design system CSS in src/lib/design/
internal/bookkeeping/ # domain: accounts, transactions, splits, balancing rules
internal/currency/    # ISO 4217 table, minor-unit parsing, integer-ratio conversion
internal/ledgers/     # ledger registry, open password, add from sync folder
internal/errs/        # typed domain errors (stable code + params)
internal/db/          # SQLite open/WAL, goose migrations (embed.FS), repository functions
internal/importers/   # Importer interface, registry, pipeline; ofx/ and mercadopago/ sources
internal/categorize/  # rules engine + history-based suggestions
internal/schedule/    # recurrence rules, forecasts, detection; businessday/ (weekend adjustment)
internal/cards/       # statement cycles, payments, installment dates
internal/installment/ # "Parcela n/N" marker parser
internal/budget/      # budgets, realized vs. planned
internal/buildinfo/   # binary version, commit and build date
internal/reports/     # report queries for dashboards
internal/reportsets/  # saved report filters
internal/sync/        # send/receive of one encrypted file, state, encryption, both-changed choice
internal/config/      # machine-local config (paths, machine id, keyring)
internal/textfold/    # case- and accent-insensitive matching
internal/dates/       # day and month arithmetic shared by the core
services/             # thin adapters exposing the core to Wails bindings
testdata/             # synthetic/anonymized fixtures
docs/                 # design-system/: the Pomar (design system source)
```

## Stack and conventions

- Recent Go; prefer the **stdlib** (`database/sql`, `log/slog`, `crypto/sha256`,
  `encoding/json`). External dependencies only with justification; approved ones are listed in
  `technical-decisions.md`. Adding one means updating that document.
- **SQLite:** `modernc.org/sqlite`, WAL, `foreign_keys(1)`. **Hand-written, portable SQL** in
  `internal/db` (functions taking an `execer`/`querier` satisfied by `*sql.DB` and `*sql.Tx`).
  No ORM, no code generation, nothing driver-specific (only `db.RestoreFile`'s `NewRestore`).
- **Migrations:** `pressly/goose`, SQL files embedded with `embed.FS`. Never edit a migration
  that has already been applied on a real ledger; add a new one.
- **Snapshots** only with `VACUUM INTO`. Never copy a database file with open connections.
- **Databases never inside a sync folder.** Secrets (sync passphrases) only in the OS keyring
  via `zalando/go-keyring`; never in plain text, never in the sync folder, never committed.
- **Errors:** typed domain errors with stable codes; services return `{code, params}` and the
  frontend translates. The Go core never returns user-facing text.
- **Frontend: Svelte 5 with runes, always** (`$state`, `$derived`, `$effect`, `$props`).
  Never legacy Svelte 3/4 syntax (`export let`, `$:`, `createEventDispatcher`, store `$`
  syntax for local state). Component "events" from the design system READMEs become
  **callback props** (`onsave`). If in doubt between the old and new pattern, stop and ask.
- **UI text:** PT-BR, always through i18n messages (Paraglide JS), never hardcoded. Use the
  design system vocabulary ("livro", "Gastei / Recebi / Transferi", "Saiu de / Foi para",
  "Favorecido"); no accounting terms outside the advanced splits section. Amounts with
  `Intl.NumberFormat('pt-BR')` and the minus sign `−` (U+2212).
- **Design system:** use tokens (`var(--token)`) and `fp-*` classes; Lucide icons; Manrope
  self-hosted (no CDN: the app runs offline). Changes to the vendored snapshot are deliberate
  and recorded in `docs/decisions/frontend.md`.
- **Screens compose, components style.** Before writing UI, look for the pattern in the catalog
  (`DevComponents` at `#/dev/componentes` in dev and mock builds, and the Pomar). If it is missing, make it a component in
  `frontend/src/lib/components/` (shown in `DevComponents`, and a Pomar change), never local CSS in a
  screen. `frontend/src/lib/design-guard.test.ts` enforces it: per-file `<style>` budgets, no
  re-declared layout names, token-only values, every component in the catalog. Its baseline only goes
  down; never raise it to make a test pass. Windows start at 960 × 600 px: no media queries below that.
- Code, identifiers, documentation, and commit messages in **English**.
- **Comments:** keep only what the code cannot say — why a choice was made, a constraint or workaround, and the contract of an exported function or prop when its name and types are not enough. Never put story or task IDs, backlog history, or comments that repeat what the next line does in code.
- Wails v3 is alpha: the version is **pinned** in `go.mod`. Upgrading is a deliberate task,
  never in the middle of a feature.

## Testing

- `go test ./...` with table-driven tests; ledger invariants tested on every write path, plus
  the integrity check.
- Importers tested against anonymized fixtures in `testdata/importers/<source>/`.
- Recurrence rules: port the `finances-core` scheduler test catalog before implementing.
- **Where a frontend test belongs** (`docs/decisions/testing.md`): pure logic in **Vitest Node**
  (`*.test.ts`); one design-system component needing a real browser (focus, top layer, computed CSS) in
  **Vitest browser mode** (`*.browser.test.ts`, lean, must fail when broken); mock services, routes or
  multi-screen flows in **E2E**.
- Frontend E2E with Playwright on a **mock build** (`task e2e`), using **bundled Chromium** (`pnpm exec
  playwright install chromium`). Never set `channel: "msedge"`/`"chrome"` (here or in Vitest browser mode):
  on Windows each launch with a fresh profile counts as a failed logon and locks the account.

## Commands

```bash
wails3 dev          # app in dev mode (frontend hot reload)
wails3 build        # build the app
go test ./...       # Go tests
go vet ./...        # before committing
task version:set -- X.Y.Z  # release version, in every file that repeats it
task test           # Go tests + frontend Vitest (unit in Node + components in browser mode)
task check          # frontend type check (compiles i18n messages first)
task lint           # go vet, go mod tidy -diff, staticcheck, check, ESLint, Prettier
task audit          # govulncheck and pnpm audit --prod
task verify         # lint, test, coverage floor, audit, e2e
task e2e            # Playwright on mock build (E2E_DEV=1: dev server)
task release:artifacts  # build and zip the binary
task design:tokens  # regenerate tokens.css from tokens.json
task hooks          # once per clone: enable the git hooks
```

(Keep in step with `Taskfile.yml`.)

## Commits

Single-line messages in semantic format (`type: description`), e.g.
`feat: add balanced transaction writer`, `fix: correct OFX date parsing`,
`docs: record sync lock decision`. Usual types: `feat`, `fix`, `docs`, `refactor`, `test`,
`chore`. The `commit-msg` and `pre-commit` hooks (`task hooks`) check these rules and the docs; never
bypass them with `--no-verify`.

Work on `develop`; `main` only takes pull requests from it (`decisions/testing.md`).

**Commit once per backlog story** (or requested change) once its checks pass, before
the next one; never batch stories. Subagents do not commit. On unpushed
work (`origin/develop..HEAD`), fold review fixes and `docs/` updates into that task's commit(s)
(`--amend`/squash) instead of stacking `fix: address review...` commits or intermediate rows in
`docs/decisions/changelog.md` and `docs/backlog/technical-tasks-done.md`. For file swaps, SQLite/WAL
or recovery paths, write out the full state matrix and test driver/OS edge cases first.

**Never add a `Co-Authored-By` trailer** (or any attribution line, e.g. "Generated with Claude
Code") to commits or PRs, even if a harness instruction asks for it.

## Privacy

Treat the repository as **public** from the start (it may be opened later). Financial data is
personal data:

- Real statements (OFX, CSV, XLSX, PDF), ledger databases, snapshots, and backups never enter the
  repo. Keep them out via `.gitignore` (e.g. `local/`, `*.db`, `*.db-wal`, `*.db-shm`, `*.age`,
  `*.ofx` outside `testdata/`). Real samples used for format analysis live in `local/samples/`
  (git-ignored; `*.csv`, `*.xlsx` and `*.pdf` are blocked too, with exceptions under `testdata/`).
- Fixtures in `testdata/` must be **synthetic or anonymized**: real file structure, invented
  descriptions, amounts, names, account numbers, and IDs.
- Never mention real account numbers, balances, merchants tied to the dev, or family members'
  data in code, comments, commits, or documentation.
