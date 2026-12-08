# Technical decisions: Testing

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

### End-to-end tests *(Decided, M1-S5)*

- `frontend/e2e/` holds Playwright tests that run the real frontend with the **in-memory mock
  bindings** (`VITE_MOCK_BINDINGS=1`; no Go, no window). `task e2e` runs them. The mock backend
  (`src/mocks/`) ports the Go rules each screen needs, so a flow such as "create account, enter an
  expense, see the balance change" runs end to end; tests start from a seed
  (`openLedger(page, { accounts, tags, entries })`) unless creating the data is the subject.
- Browser: Playwright's **bundled Chromium** (`pnpm exec playwright install chromium` once). Never the
  installed Edge or Chrome (`channel: "msedge"`/`"chrome"`): on Windows each launch of a branded
  browser with a fresh profile counts as a failed logon, and a parallel run locks the account.
  `PW_CHANNEL` stays empty.
- The mocks are a second implementation of the rules: they are for UI flows only. The Go tests stay
  the authority; a smoke suite against a real `wails3 dev` build can be added later.
- **The mocks follow the Go contract by type.** `src/mocks/contract.ts` (type-only, never bundled)
  requires every service and function of the generated bindings to exist in the mocks, accept what
  the bindings accept and answer what they answer; `task check` generates the bindings first, so a
  Go DTO or signature change the mocks do not follow fails the type check. Two allowances: slices
  are compared without the `| null` of Go nil slices in parameters, and Go string enums by value.
  Behaviour (validation, amounts) is not compared.

## Testing

- `go test ./...` with table-driven tests; `go vet ./...` before committing.
- Ledger invariants covered by tests on every write path, plus the integrity check.
- Each importer tested against anonymized fixtures (real structure, fake data). No personal
  data committed. Real samples (OFX, CSV, XLSX, PDF) live only in the git-ignored
  `local/samples/`; `.gitignore` blocks `*.csv`, `*.xlsx` and `*.pdf`, with exceptions under
  `testdata/`.
- Sync tested with temp directories simulating two machines (normal send and receive, both
  changed, never-synced cases, half-synced or truncated file, wrong passphrase, schema newer than
  the app, another ledger's file, interrupted send, folder unreachable, refusal to send over a
  changed folder, clock skew); the harness is described in `backlog.md` (*M3 shared rules*).
- **Where a test belongs** *(Decided 12/11/2026, T12)*: pure logic (sentence building, routes, keys,
  colors, formatting, reducers) goes in **Vitest Node** (`*.test.ts` next to the module; if the logic sits
  inside a `.svelte` file, extract it to a `.ts` module first). **One design-system component** that needs a
  real browser (focus, the top layer, computed CSS or layout of that component) goes in **Vitest browser
  mode** (`*.browser.test.ts` next to the component), with a harness in `src/test/` when it needs a
  composition. Anything that involves **mock services, routing or several screens** goes in **E2E**
  (Playwright). Keep browser mode lean (about 10 to 15 tests): every browser test must fail when the
  behavior it guards is removed (break the component on purpose, see it fail, restore it), and it does not
  repeat what a Node test already checks. A regression that needs the real mouse sequence of the app
  (the menu "press inside" case that crashed WebView2) stays in E2E.
- **E2E tests with Playwright** *(Decided, from `financemin`)*: the Svelte frontend is built with
  the Wails bindings replaced by a **mocked bindings module** (in-memory fake of the services) into
  `frontend/.e2e-dist` and served by `vite preview` (about 28 requests per page instead of ~420 on the
  dev server); `E2E_DEV=1` runs the Vite dev server instead, for debugging, and `E2E_PORT` gives
  parallel runs their own port. It covers the main flows (account creation, entry forms, import
  review, batch edit, budgets). The Go side is covered by its own tests; a small
  smoke suite against a real `wails3 dev` build can be added later if needed. The run is capped at
  **4 parallel workers** (`workers` in `frontend/playwright.config.ts`, overridable with the
  `PW_WORKERS` environment variable) instead of Playwright's default of half the logical cores, to
  keep the machine usable while the suite runs. **Tracing is off by default** (`trace` in the
  config): recording a trace for every test writes thousands of small artifact files under
  `frontend/test-results/`, which made the run noticeably slower; `PW_TRACE=retain-on-failure`
  turns it back on when a failure needs debugging.
- **Native desktop surface** *(Decided 16/11/2026)*: native OS/Wails integrations (folder/file
  dialogs, window-close interception, single-instance, OS keyring, and real half-synced cloud
  files) are not automated and will not be pursued as an automation task; for now they are verified
  manually through regular navigation in the app.
- **A timed test fails only on an order of magnitude** *(Decided 08/12/2026)*: its limit is seconds,
  far above what the code takes, and it logs the measured time. It is there to catch a query per row
  or a missing index on a large fixture; a tight limit measures the machine (a shared Windows runner
  with coverage on took more than three times as long as a development machine).

### Consistency checks *(Decided 13/11/2026, T14)*

- `tools/docscheck` (Go, standard library only) holds deterministic rules for the docs and the
  workflow. `go test ./...` runs them on the repository (`TestRepository`, well under a second), so
  `task test` fails when the docs drift; each rule has table tests with a failing case.
- **Docs rules:** relative Markdown links resolve; `docs/`, `internal/`, `services/` and `frontend/`
  paths named in backticks in the living docs (`AGENTS.md`, `technical-decisions.md`,
  `docs/decisions/*.md` except the changelog, `backlog.md`) exist; the `internal/` map in `AGENTS.md`
  equals the directories under `internal/`; every file in `docs/backlog/` is linked from
  `backlog.md` and every file in `docs/decisions/` from `technical-decisions.md`; size budgets
  (`AGENTS.md` 14 KB, `technical-decisions.md` 25 KB, `backlog.md` 60 KB, each area file 40 KB;
  over budget means archive or split); changelog rows in date order and, from 14/11/2026, at most
  600 characters; *Open checks* holds only unchecked items. History files are exempt from the path
  rule. Reasoned exceptions live in `tools/docscheck/allowlist.txt`; an entry that matches nothing
  fails.
- **Code layout:** nothing under `internal/` or `services/` imports Wails (thin-layer principle); only
  `internal/db/write.go` calls `BeginTx` (`one-write-path`); a source file (tests and E2E aside) has at
  most 800 lines, and the few already above it are listed with their size and may only shrink
  (`file-size`); every `errs.New` code under `internal/` and `services/` has a text in
  `frontend/src/lib/errors.ts` (`error-codes`; only literal `errs.New("…")` calls are seen); code comments carry no story or task IDs (`M*-S*`, `UX*-S*`, `T*`, `story-id` rule). Migration hashes
  were left out on purpose (13/11/2026).
- **Go, SQL & frontend invariants in `tools/docscheck`** *(Decided 16/11/2026, T1)*: `gofmt` on every Go file
  (LF-normalized); `no-float-money` bans `float32`/`float64` in structs and signatures under `internal/` and
  `services/` (two non-monetary entries allowlisted); `no-ledger-mixing` bans package-level `*sql.DB`/`*sql.Tx`
  variables and `ledger_id` schema columns; `service-errors` bans `errors.New`/`fmt.Errorf` in exported
  `services/` methods; `sql-rows` requires every `Query`/`QueryContext` in `internal/db/` to close and check
  `Err()` (directly or via a verified scan helper); `complexity` caps cyclomatic complexity at 20 with a
  ratchet map for existing functions; `svelte-runes` bans legacy Svelte 3/4 syntax (`export let`, `$:`,
  `createEventDispatcher`, `svelte/store`); `i18n-unused` requires every key in
  `frontend/messages/pt-BR.json` to be referenced in `frontend/src/`; `playwright-channel` forbids hardcoded
  browser channels in `frontend/playwright.config.ts` and `frontend/vitest.config.ts`.
- **Pipeline, static analysis, security & coverage floor** *(Decided 16/11/2026, T1)*: `task lint` runs
  `go vet ./...`, `go mod tidy -diff`, `go mod verify`, `staticcheck@v0.8.2`
  (`./internal/... ./services/... ./tools/... .`),
  `task check`, ESLint and Prettier (`format:check`); `task audit` runs `govulncheck@v1.10.0 ./...` and
  `pnpm --dir frontend audit --prod`; `go run ./tools/docscheck coverage` enforces a per-package statement
  coverage floor on `internal/` (`tools/docscheck/coverage-baseline.json`, updated with `COVERAGE_WRITE=1`);
  `task verify` runs `lint`, `test`, `coverage`, `audit` and `e2e` in order, stopping at the first failure.
  `go test -race` was dropped (16/11/2026): production code has no goroutines in `internal/` or `services/`
  and uses pure-Go SQLite with `CGO_ENABLED=0`.
- **Git hooks** in `.githooks/` (LF through `.gitattributes`), enabled once per clone with
  `task hooks` (`core.hooksPath`): `commit-msg` refuses a message that is not one
  `type: description` line or carries an attribution line; `pre-commit` refuses a change to
  `technical-decisions.md` or `docs/decisions/*.md` without a changelog row, refuses staged privacy
  violations (`privacy-staged`: `*.db*`, `*.age`, `local/*`, statement extensions outside `testdata/`, and
  `PRIVATE KEY` headers), warns (does not refuse)
  when code changes with nothing under `docs/` (tests excluded), then runs the docs and code rules. Each hook
  is `go run ./tools/docscheck <hook>`, about a second with the build cache.
  `DOCSCHECK_SKIP_CHANGELOG=1` lets a typo-level decisions fix through without a row, only with the
  user's agreement; hooks are never skipped with `--no-verify`.

### Review before commit *(Decided 03/12/2026)*

The checks only refuse what was already written as a rule, and defects of reuse kept returning: an
empty state off center on one more screen, scoped styles left behind when markup moved to a child
component.

- **UI changes** go through the `ui-review` skill (`.claude/skills/ui-review/SKILL.md`): guard and
  type check, a reuse pass, an independent read-only reviewer that gets only a fixed brief and the
  diff, verification of each finding, a comparison with sibling screens in the mock build, and a test
  for whatever can become a rule.
- **Closing a story** takes a review of its whole diff on two separate axes, documented rules and
  acceptance criteria, so that passing one does not hide failing the other (the `code-review` skill of
  `mattpocock-skills` does this, where installed).
- It is an instruction, not an enforced gate: no hook proves a review ran. If the step is skipped in
  practice, a hook on `git commit` is the next measure.
- **Checks in the real window** follow the `window-check` skill (`.claude/skills/window-check/`): a
  throwaway profile made by `go run ./tools/seed -data <folder>` (invented data, `-data` required) and
  the app started with `LOCALAPPDATA` pointing at that folder, so the user's profiles are never opened.

### Branches and releases *(Decided 01/12/2026, M11-S1)*

- **`develop`** is where daily work and commits go. **`main`** only receives merges from `develop`
  through a pull request on GitHub, and every commit on it is releasable (the checks of M11-S3 pass).
- **Required checks:** the "Protect main" ruleset asks for `lint`, `test`, `e2e` and `windows`
  (the jobs of `ci.yml`, from GitHub Actions) to pass before the merge; renaming a job means updating
  the ruleset.
- **Merge method:** a merge commit, so the per-story commits (one per backlog story) stay visible.
  Squash and rebase merges are not used.
- **Release:** an annotated tag `vMAJOR.MINOR.PATCH` (SemVer, `0.x` until the user calls the app
  stable) on a commit of `main`, equal to the version file (M11-S2). A fix for a released version is a
  commit on `develop` merged into `main` again: no long-lived release branches.
- **Pushing is the user's decision** (Windows Hello prompt on each push): the agent pushes `develop`
  or a tag, merges or publishes a release only when the user asks for that step, and nothing in the
  pipeline pushes. The steps, in order, are the `release` skill (`.claude/skills/release/SKILL.md`).
- **Public repository** (decided 01/12/2026): before the visibility changes, the whole history was
  audited (see the M11-S1 story). Fixtures stay synthetic, and the pre-commit hook keeps refusing
  private keys and real statement files.

### Continuous integration *(Decided 02/12/2026, M11-S3)*

- `.github/workflows/ci.yml` runs on pull requests into `main` (each push to the PR branch), by hand and as a
  reusable workflow (`workflow_call`, for the release). Its jobs call the Taskfile tasks, never their
  own copy of the commands. Three run on Linux, so each failure shows by name, none hides the other
  stages and a short stage answers first: **lint** (`task lint`, then `task audit` even when the lint
  failed: it takes seconds, less than the preparation of a job of its own), **test** (`task test`)
  and **e2e** (`task common:generate:bindings`, then `task e2e`). What they share (Ubuntu's GTK 4 and WebKitGTK 6.0, Wails' default Linux stack, the
  tools and the frontend dependencies) is the local action `.github/actions/setup-linux`; test and
  e2e add Playwright's bundled Chromium `--with-deps`. The preparation is repeated in each job, a cost
  accepted for a public repository. **windows** runs `go vet`, the coverage floor, which runs the
  `internal/` tests, and the tests of the other packages, so none runs twice; `TMP` points at the
  workspace drive, the default temp disk being slow for the SQLite tests. The docs path rule ignores
  git-ignored generated outputs, which a clean checkout lacks.
- **The coverage floor is checked on Windows only**: `coverage-baseline.json` was measured there, and
  `_windows.go` and `_linux.go` files change the figures on another OS.
- Go is the latest stable release (`go-version: stable`), so `govulncheck` judges our code and not an
  unpatched standard library (`go.mod` stays the minimum); the other tool versions come from the repository: pnpm from `packageManager`, Node from
  `.node-version`, the Wails CLI from the `go.mod` version, Task and staticcheck/govulncheck from the
  Taskfile. `pnpm install` is `--frozen-lockfile`. The workflow has read-only permissions, no secrets,
  and every action pinned by commit hash; no checkout leaves the token in `.git/config`. In CI
  Playwright refuses `test.only`, so the required check cannot pass on a single test. E2E output is
  kept as an artifact only when a run fails.

### Versions and the build stamp *(Decided 02/12/2026, M11-S2)*

- **`VERSION`** (repository root, `MAJOR.MINOR.PATCH`, no pre-release suffix because Windows and macOS
  version resources cannot carry one) is the one source. `main.go` embeds it (`go:embed`), and
  `internal/buildinfo` joins it with the commit, commit time and dirty flag that Go stamps into a
  binary (`vcs.*` build settings); `AppService.Build()` exposes the version and the date, and Configurações
  shows them in its last card, "Sobre o FinancePlus" ("Versão 0.1.0 · 02/12/2026"); the commit goes
  to the log only. A build without a VCS stamp (`go run`, `wails3 dev`, a source archive) shows the
  version alone.
- **`task version:set -- X.Y.Z`** (`docscheck set-version`) writes `VERSION` and the copies the tools
  need: `build/config.yml`, `build/windows/info.json`, `build/linux/nfpm/nfpm.yaml`,
  `build/windows/nsis/wails_tools.nsh`, `build/windows/wails.exe.manifest`, `build/darwin/Info.plist` and the two MSIX manifests (four
  numbers, `.0` added). The rule
  `version-files` fails when a copy disagrees with `VERSION`.
- **No linker flags.** The stamp comes from Go itself, so the stock Taskfiles only lose
  `-buildvcs=false` in their production flags (dev flags keep it). `wails3 update build-assets` can
  bring it back; the rule `vcs-stamp` fails when it does.
- A build is a **dev build** (own single-instance id, so it runs next to an installed copy) unless it
  is made with `-tags production`, which the Taskfiles do (`devBuild` in `build_dev.go` and
  `build_production.go`). It used to be "version is `dev`", which was true of every build.

### Releases from a tag *(Decided 02/12/2026, M11-S4)*

- `.github/workflows/release.yml` runs on `v*.*.*` tags: **guard** (the tag is `v` + `VERSION` and its
  commit is on `main`), **checks** (`ci.yml` as a reusable workflow), **build** (Windows and Linux,
  `task release:artifacts`), **assemble** (the archives verified, `SHA256SUMS` and the notes) and
  **publish** (a **draft** release; the user publishes it). A manual run is the dry run: everything
  but publish, the notes rehearsed on a tag that stays in the runner.
- It also runs on pull requests into `main` that touch what the build depends on (workflows, `build/`,
  the Taskfile, module and package manifests, the entry point), without the checks `ci.yml` already
  runs, so the production build is not first tried by a release.
- The build restores no cache, and fails unless the binary is stamped `vcs.modified=false`: what the
  build generates is git-ignored, and `go.mod` and `go.sum` keep LF (`.gitattributes`), because the
  `go mod tidy` of every build rewrote a CRLF checkout.
- `task release:artifacts` is `task build` plus `tools/release package`; `task package` is not used
  (the installer script refuses to be built by it). On Windows it also builds the installer
  (*Desktop application*), which needs NSIS 3: the workflow installs a pinned version, the runner
  image has none. `verify` refuses a Windows archive without its installer and any other `.exe`;
  what the installer holds is only what its script names. On Linux it also builds the `.deb`, and
  `verify` refuses a `tar.gz` without it and any other package; its contents are only what
  `nfpm.yaml` names, and packaging fails when the binary needs a newer glibc than it declares. Each archive (`zip` on Windows, `tar.gz` on Linux) holds the binary, `LICENSE` and
  `THIRD_PARTY_NOTICES.txt` and nothing else, which `tools/release verify` enforces before anything is
  published. AppImage and the other stock packages are not built.
- The notices are generated while packaging, from what that build carries: the license files of the
  Go modules linked into it (nested ones included) and of the Go runtime, the frontend production
  packages (`pnpm licenses list`) plus Paraglide, and the Manrope font. A module without a license
  file, or a package without one that is not MIT with a declared author, fails the packaging. A new
  dependency still has its license judged by whoever adds it: nothing refuses a copyleft one.
- Notes list the `feat:` and `fix:` subjects since the previous tag (the first release lists none),
  after the unsigned-executable warning and the system requirements.
- Only the publish job has `contents: write`, with the automatic token, and it checks out and runs
  no code of the repository.
