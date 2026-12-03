# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M10 and UX1 to UX5 are archived in [`backlog/`](backlog/) (one file each); M11 is the
> current milestone.
> Last updated: 01/12/2026

---

## Completed milestones and tracks

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. The Linux build was checked by the user on 14/11/2026.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.
- [M3: Sync](backlog/M3-sync.md): stories M3-S1 to M3-S8. Checked by the user on Windows and Linux; the detailed vault checks and a half-synced file from a real cloud folder were dropped by the user on 14/11/2026.
- [M4: Cards + recurrences](backlog/M4-cards-recurrences.md): stories M4-S1 to M4-S8. Built and walked through by the user on a test livro; validated by the user on 12/11/2026.
- [M5: Budgets + dashboards](backlog/M5-budgets-dashboards.md): stories M5-S1 to M5-S10. Validated by the user on 12/11/2026.
- [M6: One password per ledger](backlog/M6-one-password.md): stories M6-S1 to M6-S5. Approved by the user on 27/11/2026; the manual Linux check without a keyring was run on 03/12/2026.
- [M7: One-off forecasts](backlog/M7-one-off-forecasts.md): stories M7-S1 to M7-S5. Approved by the user and checked in the real window on 27/11/2026.
- [M8: The app's own title bar](backlog/M8-title-bar.md): stories M8-S1 to M8-S4. Built and checked on 27/11/2026 (Windows window, Linux in WSLg); three window checks in *Open checks*.
- [M9: Other currencies (USD first)](backlog/M9-other-currencies.md): stories M9-S1 to M9-S7. Checked in the real window (Windows; Linux in WSLg) and approved by the user on 28/11/2026; the missing E2E coverage is in *Open checks*.
- [UX1: Interface consistency and simplification](backlog/UX1-interface-consistency.md): stories UX1-S1 to UX1-S18. Validated by the user on 13/11/2026; three small checks in *Open checks*.
- [UX2: Atomic components](backlog/UX2-atomic-components.md): stories UX2-S1 to UX2-S5. Validated by the user on 13/11/2026.
- [UX3: Spending and budgets together](backlog/UX3-spending-budgets.md): stories UX3-S1 to UX3-S5. Checked by the user in the real window on 13/11/2026.
- [UX4: Layout consistency review](backlog/UX4-layout-consistency.md): stories UX4-S1 to UX4-S10. Approved by the user in the real window on 14/11/2026.
- [UX5: Command bar](backlog/UX5-command-bar.md): stories UX5-S1 to UX5-S3. Verified by the user on 26/11/2026.
- [M10: Statement import: transfers and more formats](backlog/M10-statement-import.md): stories M10-S1 to M10-S5. S1 to S4 built and checked in the real window with synthetic files (01/12/2026); S5 (more OFX files) is on hold until a real sample exists, and the real-bank checks are in *Open checks*.

---

## Current milestone

### M11: First release: branches, versions and a release pipeline

**Goal:** a version tag on `main` builds the app on a clean machine and publishes the executables as
a GitHub release, after the same checks the developer runs locally, so the app can be handed to
someone else (or reinstalled on another machine) without building it by hand.

**Status:** detailed 01/12/2026 from the priorities recorded on 30/11/2026 (item 1 of *Ideas*).
The installer and the update path (items 2 and 3) stay in *Ideas* and follow M11: they need a first
release to build on. A review by Opus on 01/12/2026 adjusted S1 to S4.

**Suggested order:** S1, then the migrations question of S6 (it decides what the S4 smoke test
creates), then **S3 before S2** (a clean checkout exposes what is missing: generated `bindings`,
i18n messages, `frontend/dist`), then S4, S5 and the rest of S6.

**Where the project is today:** one branch (`main`) and no CI: `task verify` runs only on the
developer's machine (`tools/docscheck` already says its rules "run there later"). `build/` holds
Wails' stock packaging files (NSIS, AppImage, nfpm, macOS) that have never been run or checked. The
version `0.1.0` is written by hand in `build/config.yml` and `build/windows/info.json`, and the app
does not show it. `frontend/bindings/` is generated and git-ignored, so a clean checkout has to
generate it before building. The remote is GitHub (`Lukff/financeplus`), **private today**: the "merge
requests" of the idea are **pull requests**.

**Decisions (proposals to confirm per story):**
- Day-to-day work goes to `develop`; `main` only receives merges from `develop` through a pull
  request and every commit on it is releasable. A release is an annotated tag `vMAJOR.MINOR.PATCH`
  on `main` (SemVer, `0.x` until the user calls it stable).
- GitHub Actions on free runners: Windows (native build) and Linux (Ubuntu with the WebKitGTK
  packages). **macOS is left out**: nothing has been checked there yet (*Open checks*) and a build
  nobody can verify is worse than none; it comes back as its own story when a Mac is at hand.
- The pipeline calls the same Taskfile tasks as the developer (`task verify`, `task build`,
  `task package`), never its own copy of the commands.
- **Pushing stays the user's act.** Every push to GitHub opens a Windows Hello prompt, so the
  pipeline is built and tested by the user pushing a branch or a tag on purpose; nothing in M11
  automates a push, and the account's credentials and keys stay as they are.
- Releases are created as **drafts**; the user publishes them by hand. No code signing in M11
  (decided with the installer, see *Ideas*): Windows SmartScreen will warn, and the release notes
  say so.
- **The repository becomes public** (decided by the user, 01/12/2026), after the history audit of
  S1: a private repository's releases can only be downloaded by collaborators, branch protection
  needs a paid plan and Actions minutes are capped. The user flips the visibility;
  nothing here does it. The workflows hold no secrets beyond the automatic `GITHUB_TOKEN`, and
  artifacts contain no ledger, sample or `local/` file.

#### M11-S1: Work on `develop`, release from `main`

**As** the developer, **I want** day-to-day work apart from the releasable branch, **so that**
`main` is always something I can tag.

**Acceptance criteria**
- [x] `develop` exists on the remote and is the branch daily work and commits go to (the user pushes
      it; see the decision on pushing).
- [x] `AGENTS.md`, the hooks and the docs say where work goes: the unpushed-work rule
      (`origin/main..HEAD`) becomes `origin/develop..HEAD`, and "merge into `main`" is one pull
      request from `develop`.
- [x] The merge rules are written in `docs/decisions/testing.md` or a new section of
      `technical-decisions.md` (with a row in `decisions/changelog.md`): merge method (a merge commit
      keeps the per-story commits), when to tag, and that a fix for a released version is a commit on
      `develop` merged again (no long-lived release branches).
- [x] **Before the repository goes public:** an audit of the whole history (not only the tip) for
      real statements, ledger files, account numbers, names, keys and tokens (a secret scanner such
      as gitleaks plus a search of the paths ever committed under `local/`, `*.db`, `*.ofx`, `*.csv`,
      `*.pdf`). Anything found is handled first (rewriting history is the user's call, since it
      changes every hash); the result is written in the story. Only then does the user make the
      repository public.
- [x] Once public: branch protection on `main` is set up (ruleset "Protect main", 02/12/2026: pull
      request required with merge commits only, no force push, no deletion, no bypass). Still to do:
      require the checks of S3 once they exist, and confirm the Actions and release permissions in the
      repository settings.

**As built (01/12/2026):** `develop` was pushed on 02/12/2026 and the repository is public. The rules are in `docs/decisions/testing.md`, *Branches and releases*; the hooks never named
`main`. **History audit** (403 commits, one author): no secret patterns (cloud and GitHub tokens,
private key headers, passwords); no database, `local/` or `.env` path ever committed; the only
statement-like files are the synthetic ones in `testdata/importers/` (invented merchants such as
"EXEMPLO", placeholder CNPJs and account ids); no real CPF or e-mail in any added line. The
pattern search over `git log -p` was confirmed by gitleaks (`gitleaks git --redact -v`, 403 commits,
about 9 MB): no leaks found, 01/12/2026. **Noted for the user:** every commit
carries the author e-mail from the git config, which becomes public with the history.

**Out of scope:** changing the commit rules (one commit per story, semantic messages, no
co-author lines, hooks); the commit-time window.

**Dependencies:** none.

#### M11-S2: One version, shown in the app

**As** the user, **I want** the app to know and show which version it is, **so that** a bug report
or an update check can name it.

**Acceptance criteria**
- [x] One file (`VERSION`) is the source of the version; `build/config.yml`, `build/windows/info.json`,
      the nfpm, Info.plist and MSIX files and the Go binary all take it from there (`task
      version:set -- X.Y.Z` writes them all).
- [x] The binary carries the version, the commit and the build date; the core stays free of Wails
      imports and the services only expose the values. Instead of linker flags (fixed inside Wails'
      stock Taskfiles, which `wails3 update build-assets` can overwrite) the version is embedded from
      `VERSION` and the commit and time are Go's own VCS stamp, so the production flags only lose
      `-buildvcs=false`; a docscheck rule fails if it comes back. Recorded in `docs/decisions/testing.md`.
- [x] The app shows the version and its date in one place, through i18n, in the Pomar look: built as
      a last card "Sobre o FinancePlus" in Configurações, with no commit or dirty flag (the user asked
      for the version and the date only); approved by the user on 02/12/2026.
- [x] A docscheck rule fails when the version files disagree.
- [ ] The release workflow (S4) refuses a tag that differs from `VERSION`.
- [x] Tests: version parsing, the stamp, the mismatch rule, `set-version` on a copy of the files, the
      service, and an E2E of the card (the mock build shows a fixed value).

**As built (02/12/2026):** `internal/buildinfo`, `AppService.Build()` (replaces `Version()`, which no
screen used), `build_dev.go` and `build_production.go`. The old "dev build" test was `version ==
"dev"`, true of every build since nothing set it; it is now the missing `production` tag. A real
`task build` produced a `.exe` stamped with the commit and `vcs.modified=true` for the dirty tree.
Writing it also found that the docscheck read the PT-BR messages file as pt-br.json while it is
`pt-BR.json`: fine on Windows, a failure on Linux (CI), fixed.

**Out of scope:** checking for a newer version (the update milestone).

**Dependencies:** none; S4 uses it.

#### M11-S3: Checks on every push and pull request

**As** the developer, **I want** the full validation to run on a clean machine, **so that** a pull
request into `main` proves what "works on my machine" only suggests.

**Acceptance criteria**
- [ ] A workflow runs on pull requests into `main` (not on every push, to spare the runners) and manually: lint, Go and
      frontend tests, the coverage floor, the security audit and the E2E, by calling `task lint`,
      `task test`, `go run ./tools/docscheck coverage`, `task audit` and `task e2e` (or `task verify`
      as one job, if the time allows).
- [x] It runs on Linux; whether a Windows job is worth its time is decided when building it, since
      the app is developed on Windows (line endings, paths, the keyring and WebView2 are the
      differences that matter).
- [x] The job installs the pinned tool versions (latest stable Go, `go.mod` staying the minimum, pnpm from `packageManager`, Node
      from a new `.node-version` file, since nothing pins it today, Task, the Wails CLI at the
      version of `go.mod`, Playwright's **bundled** Chromium with `install --with-deps chromium`
      on Linux (E2E and Vitest browser mode), never `channel: "chrome"`), generates
      `frontend/bindings/` and the i18n messages, and caches modules and the pnpm store.
- [x] `pnpm install` runs with `--frozen-lockfile`; `task lint` runs before any build, because
      `build:native` runs `go mod tidy`, and its `go mod tidy -diff` catches the drift first.
- [x] The coverage floor (`tools/docscheck/coverage-baseline.json`) was measured on Windows, and
      `_windows.go` and `_linux.go` files change the figures on Linux: it is checked on Windows only
      (`docs/decisions/testing.md`, *Continuous integration*).
- [x] It runs without secrets, with read-only `GITHUB_TOKEN` permissions and actions pinned by
      commit hash; the staticcheck and govulncheck versions stay the ones in the Taskfile.
- [x] Test reports and E2E traces are uploaded as artifacts only when a run fails.
- [x] Whatever fails on the first clean run (a path, a missing generated file, a flaky E2E, the
      `reports.spec.ts` keyboard test noted in T2) is fixed in the repository or recorded in *Open
      checks*, never skipped in the workflow.

**As built (02/12/2026):** `.github/workflows/ci.yml` (jobs `lint`, `test`, `e2e` and
`windows`; the first three were one `linux` job until the same day), the shared
`.github/actions/setup-linux` and `.node-version`. First fully green run on GitHub: pull request 1,
commit `fcecd27`, about 5 minutes, with the Go and pnpm caches restored. The four jobs are required
checks of the "Protect main" ruleset. The runs before it failed on, and the repository fixed: docs
paths absent from a clean checkout and coverage floors (Go 1.27.4 measures lower), backups of the same
millisecond overwriting each other (an app bug), two E2E specs that raced the page, and a
`govulncheck` too old for Go 1.27; fixing the second E2E also showed the installment plan dialog
flashing the plan opened before. The `reports.spec.ts` keyboard test noted in T2 did not fail. One
green run does not prove the two E2E races are gone for good. The manual run needs the workflow on
`main` (*Open checks*).

**Out of scope:** a matrix of Go or Node versions; running the validation for forks.

**Dependencies:** S1 (branch names). The workflow can be written before S1 and tested by the first
push.

#### M11-S4: Build and publish a release from a tag

**As** the developer, **I want** pushing `v0.2.0` to produce the executables, **so that** I never
build a release on my own machine.

**Acceptance criteria**
- [ ] A workflow runs on tags `v*.*.*`: it refuses a tag that is not on `main` (full checkout and
      `git merge-base --is-ancestor`) or that differs from the version file (S2), and it runs the
      checks of S3 as a reusable workflow (`workflow_call`) instead of looking at an earlier run.
- [ ] A new task (for example `task release:artifacts`) builds the artifacts; `task package` is
      **not** used: on Windows it makes the NSIS installer (out of scope) and on Linux it runs
      AppImage, deb, rpm and AUR together, so one failure breaks all. Windows: `task build` and a
      zip of the `.exe`. Linux: the binary and, if the stock AppImage or `.deb` prove to work, those
      (the stock `.desktop` category `Development;` is wrong and is fixed first). The version,
      commit and date are embedded.
- [ ] It creates a **draft** GitHub release with the artifacts, a `SHA256SUMS` file and notes taken
      from `git log` since the previous tag (semantic commit types make it readable); the notes name
      the unsigned-executable warning.
- [ ] A dry run (manual trigger, no tag) builds the same artifacts without creating a release, so
      the workflow is testable before the first real tag.
- [ ] A release artifact is started once on a clean Windows machine and a Linux one: it opens,
      creates a ledger, imports a synthetic OFX and closes, leaving no file beside the user's data
      folder (checked by the user; the result goes in the story and the failures in *Open checks*).
- [x] No artifact contains a ledger, a sample or `local/`; a test or a workflow step lists the files
      of the package and fails on any path outside an allowed list.

**As built (02/12/2026; the archives gained the license files the same day, S6):**
`.github/workflows/release.yml`, `task release:artifacts` and
`tools/release` (tag check, packaging, verification, checksums, notes) with tests. Only the binary is
packaged: AppImage and `.deb` are not shipped (nothing here could prove them), so the stock
`.desktop` file is left for the installer work. Checked locally on Windows: the task builds the zip
with only the `.exe`, `SHA256SUMS` is written, a wrong tag is refused, and actionlint passes. Writing
it found that `ci.yml` installed the GTK 3 packages while Wails builds with GTK 4 and WebKitGTK 6.0
by default (the stack checked in WSLg for M8); fixed.
After a review of the pipeline (02/12/2026): the production build also runs on pull requests that
touch it, the release files are made on every run, the build restores no cache and requires a clean
VCS stamp, and CI refuses `test.only`. A fresh CRLF clone built on Windows with a clean stamp (it did
not before the `go.mod` line-ending rule); actionlint passes. On the pull request, the same day, guard,
both builds (clean stamp) and assemble passed, the first Linux production build among them; the manual
run and a tag have not happened (*Open checks*).
On 03/12/2026 the Windows archive of that pull request run was started on the developer's machine with
the app's data moved away (not a clean Windows machine): first run, a ledger without password, the
synthetic `nubank-account.ofx` imported (22 entries), home, spending report and version shown, closed
and reopened with the data there. In the places compared (Downloads, the extracted folder and both
AppData roots) only the data folder and the WebView2 folder appeared.
The Linux archive of the pull request run for `b03fa96` (stamped with the merge commit `47f7c95`) was
run the same day in WSLg (Ubuntu 26.04.1, GTK 4.14.5, WebKitGTK 2.52.6) with `HOME` and the XDG
folders pointed at an empty temporary folder, so not on a clean machine or a desktop session: the
archive holds the three files, first run, a ledger without password, the synthetic
`nubank-account.ofx` chosen in the native file dialog and imported into an account created during the
import (22 entries), spending report, version, maximize and restore, a second start leaving one
process, close and reopen with the data there. The app wrote its data folder, its WebKit data and
cache folders and the graphics caches; nothing beside the executable. Without a D-Bus session bus it
exits with status 1 and writes no message. The checksum was not compared.
Later on 03/12/2026 the Linux archive of the pull request run for `8521d26` (stamped with the merge
commit `e26d871`) was run on an Ubuntu 26.04.1 machine (GNOME Shell 50.1, GTK 4.22.4, WebKitGTK
2.52.6), not a clean one, with `HOME` and the XDG folders in a temporary folder: `SHA256SUMS`
matched, the archive holds the three files, and in the physical session the window opened maximized,
restored, maximized and minimized, and a second start left one process. The rest ran in a headless
GNOME Shell of the same machine, with its own D-Bus session, no Secret Service and virtual keyboard
and pointer: first run, a ledger without password, the synthetic `nubank-account.ofx` imported
through the native dialog (22 entries), home, spending report, version, close, reopen, and nothing
written beside the executable.

**Out of scope:** an installer, signing, macOS, update checks, publishing the release (the user does
it from the draft).

**Dependencies:** S2 and S3.

#### M11-S5: A README for the first release

**As** a person opening the repository, **I want** to understand and run the project, **so that**
the release page and the repository front page say the same true thing.

**Acceptance criteria**
- [x] The scope of *T8* (`backlog/technical-tasks-done.md`) is done as written (what it is, how to run
      and build with the real commands, a repository map, privacy), plus a "Downloads" paragraph
      pointing to the releases page, what the unsigned warning means and the Windows and Linux
      requirements.
- [x] Every Windows command in it was run on the day; the commands added by M11
      (`task release:artifacts`, the version task) are included.
- [x] The Linux checksum command and packages are tried on Linux.
- [x] Decided 02/12/2026: two screenshots of the app in English with invented data
      (`docs/images/`), the supported languages stated, the MIT license (`LICENSE`) and the CI badge.

**As built (02/12/2026):** `README.md` rewritten and `LICENSE` added. Run on Windows that day:
`wails3 doctor`, the pinned `go install` of the Wails CLI, `pnpm --dir frontend install`, the Playwright browser
install, `task dev` (the app process started and the dev server answered), `task build`, `task
verify` (lint, tests, coverage floor, audit, e2e), `task hooks`, `task design:tokens`, `task
version:set`, `task release:artifacts` and the Windows checksum command. The Linux checksum command
and packages were not run on Linux that day. `task package` is left out: it makes the stock
installers, which M11 does not ship.
On Linux (03/12/2026, Ubuntu 26.04.1): `sha256sum -c SHA256SUMS --ignore-missing` passed on the
release files, `wails3 doctor` found nothing missing with the two development packages, and `task
release:artifacts` (through `wails3 task`, from a fresh clone) built a clean-stamped archive with Go
1.27.4. With Ubuntu's Go 1.26.8 package it failed (no license file in `GOROOT`) and the build
rewrote the two committed icon files; the README says so. Ubuntu 24.04 and Debian 13 were not tried.

**Out of scope:** a contribution guide; rewriting `docs/`.

**Dependencies:** S2 and S4 for the commands and downloads; this story closes T8.

#### M11-S6: Before the first tag

**As** the developer, **I want** the loose ends that a first release would freeze solved first,
**so that** later versions do not carry them.

**Acceptance criteria**
- [x] **Migrations:** decided and done, or postponed with the reason written down. The idea (T2,
      risk 2) is to squash the migrations into one baseline before the first version for real use,
      with the data test written against it. This breaks ledgers created by the current development
      build; **decided 02/12/2026: the user's own ledgers may be recreated**, so no converter is
      written and the baseline replaces the migrations outright.
- [ ] The *Open checks* about Linux (single instance, M6-S5, M8-S4) are run on the Linux artifact of
      S4 where they can be, and the ones that cannot are stated in the release notes as known
      limits.
- [x] Each archive carries the app's `LICENSE` and the notices the licenses of what the binary
      includes ask for (added 02/12/2026, from the README review).
- [ ] The first version is `0.1.0` (decided 03/12/2026: the placeholder stays as the real number),
      the release notes are read by the user, and the draft is published by the user.

**As built (02/12/2026), license notices:** `tools/release package` generates
`THIRD_PARTY_NOTICES.txt` and archives it with `LICENSE` (*Testing*, Releases from a tag). Checked on
Windows: the zip holds the three files, with 104 third-party components. On that day no GPL, LGPL,
AGPL or MPL code was linked into the app. The Linux archive was built on the pull request and passed
the same three-file verification; its notices were not read.

**Linux checks (03/12/2026):** single instance and M6-S5 were run (the password flows of M6-S5 on a
local build of `8521d26`, the rest on the CI archive), and M8-S4 in a headless GNOME Shell; what is
left of M8-S4 is in *Open checks*. The limits found are under *Linux findings*; the release notes do
not state them yet.

**As built (02/12/2026), migrations:** `internal/db/migrations/00100_baseline.sql` replaces the 27
earlier files; its schema and seed rows were compared with those of a ledger built by them and
match. A ledger, backup or folder file of a development build is refused with `pre_release_ledger`
and left unchanged (*Technical decisions*, Migrations). The tests of the old data rewrites went with
the migrations; a synthetic ledger with rows in every table
(`internal/db/testdata/baseline_data.sql`) is opened through the shipped migrations and a simulated
later one (`internal/db/dbtest`). The message was not seen in the real window (*Open checks*).

**Out of scope:** the installer and the update path.

**Dependencies:** S4 and S5.

**Definition of done:** a tag on `main` produces a draft release with Windows and Linux builds that
the user ran on clean machines, after CI went green on the same commit, and the README describes
how to get and run it.

---

## Open checks

Built but not verified yet, one line each. Tick and remove a line once it is checked; a story keeps its
own unchecked boxes too.

- [ ] **M11-S3:** the manual run (`workflow_dispatch`) of `ci.yml`, possible once the file is on `main`.
- [ ] **M11-S6:** the message for a ledger of a development build (`pre_release_ledger`), opened in the
  real window.
- [ ] **M11-S4:** a manual dry run of `release.yml`, once the file is on `main`.
- [ ] **M11-S4:** a real tag: both builds, the draft release with `SHA256SUMS` and notes, and the
  artifacts started on clean Windows and Linux machines.
- [ ] **Single instance** on macOS (checked on Windows, and on Linux in WSLg and GNOME).
- [ ] **UX1-S15 door 4:** drop a file onto the real window; the rail mode shows only a dot.
- [ ] **UX1-S5:** a screen reader label pass of the row actions and `fp-menu`.
- [ ] **UX1-S10:** the expanded "Mais opções" dialog scrolls inside only when the window is shorter than 700 px.
- [ ] **M8-S1:** on Windows, resize the frameless window by every edge and corner, and close it with unsent changes (the send prompt shows); both passed on Linux on 03/12/2026.
- [ ] **M8-S4:** by hand in a physical Linux session (Ubuntu's tiling assistant included), snapping and
  the window menu with the frameless window. On 03/12/2026 a headless GNOME Shell 50.1 passed:
  Super+arrows and dragging to the side edges (2560 px wide screen), dragging to the top,
  double-click, resize by every edge and corner down to 960 × 600, and the menu on Alt+Space.
- [ ] **M9:** E2E for importing a statement in another currency (S7), forecasts in such an account and
  reports; the mock import and reports do not convert yet.
- [ ] **Início card grid:** the new layout in the real window (checked in the mock build only).
- [ ] **M10-S1:** TED wording in the cleaning table, with synthetic fixtures, once a real statement
  line with a TED sent or received is available (none in the local OFX and CSV samples).
- [ ] **M10-S1:** the transfer sides of the import review with files of two real banks. Checked in the
  real window (Windows) on 29/11/2026 with synthetic files only.
- [ ] **M10-S2:** E2E for a rule filling a line whose other account is in another currency (the
  mock import does not convert, see *M9*; the prefilled amount is covered by a unit test).
- [ ] **M10-S5:** on hold (see [`backlog/M10-statement-import.md`](backlog/M10-statement-import.md)): the story waits for a real OFX with `NAME` and `MEMO`, or with several statements, and none of its criteria is built.
- [ ] **M10-S4:** the mapping step and a saved profile with a real bank CSV other than the two Nubank
  layouts, and a Windows-1252 file from a real bank. Checked in the real window (Windows) on
  01/12/2026 with synthetic files only (mapping controls, inversion, error naming the line, profile
  save/suggest/rename/delete, review, commit and undo, at 960 and 1280 px, dialogs at 1024 × 500).

---

## Technical tasks (not tied to a milestone)

Finished tasks are archived in [`backlog/technical-tasks-done.md`](backlog/technical-tasks-done.md).

- **Linux findings (03/12/2026,** from the checks on GNOME 50 / Wayland; none fixed yet):
  - A second launch exits and leaves one process, but does not raise or unminimize the window: GNOME
    only notifies that "financeplus" is ready, under the id `org.wails.financeplus`.
  - Side snapping needs a screen at least 1920 logical pixels wide, since half of a narrower one is
    below the 960 px minimum window.
  - The window menu opens with Alt+Space, not with a right click on the app's bar.
  - The native file and folder dialogs label the confirm button "Open" in English.
  - Without a keyring, the first send of a ledger without password says the chosen password "becomes
    the ledger password on this computer", but the ledger keeps opening without one there.

- **T2: Code quality debt (reviews of 26/10 and 14/11/2026; consolidated 14/11/2026).** The hard
  rules of `AGENTS.md` hold: no Wails imports in the core, int64 money, no ledger mixing, runes
  only, no hardcoded UI text, synthetic `testdata/`. What follows is the debt found by the two
  reviews, checked against the code on 14/11/2026. Each item is picked up as its own task or story
  (detailed with acceptance criteria first); none changes product scope. Lint, CI and complexity
  limits belong to T1.

  **Judgement to keep:** trust the Go tests (`CheckIntegrity` after writes, the two-machine sync
  harness) more than Playwright as proof that the product is correct. E2E runs on a mock build
  served by `vite preview`: green means UI plus the TypeScript mocks, not UI plus SQLite, goose
  and age.

  **Real risks (highest leverage first):**
  1. **Mock ↔ Go behaviour drift (L).** `frontend/src/mocks/` is 29 files and about 7.6k lines,
     plus mock-only ports of Go logic (`lib/businessday.ts`, `detect.ts`). Their types now follow
     the bindings (`src/mocks/contract.ts`, checked by `task check`), but nothing compares
     behaviour. To decide: a few smoke tests on the real services (import, post, sync) or accepting
     the drift explicitly.
  2. **Migration coverage:** done in M11-S6: the migrations were squashed into one baseline, and a
     populated baseline ledger is the data test every later migration runs against.
  3. **Large screens (M each).** The docscheck rule `file-size` keeps every source file under 800
     lines and the ones above it from growing: `ImportFlow.svelte` (1,405), `Register.svelte` (1,230,
     8 dialogs), `bookkeeping/installments.go` (1,019) and two mock files. `Register.svelte` shares
     selection, virtual paging and dialog state, and its table grid styles live in the screen, so
     splitting it needs a table component first; `ImportFlow` splits by step. One story each.

  **Nits left (small):**
  - Ledger rename commits the DB before saving the registry; a locked ledger is migrated before
    its password is checked. Both change behaviour on failure paths; decide before changing.
  - E2E `reports.spec.ts` "everything works from the keyboard" fails about 1 run in 10 under
    `--repeat-each=20` (the accounts popover is still open after Escape); seen on 14/11/2026 with
    and without the ledger-changed announcements, so it predates them.

  **Observations, no action planned:** `internal/db` is tested mostly through callers; card code
  spans `cards`, `bookkeeping`, `db` and `installment`; service adapters for backups, budgets and
  reports have no tests of their own (the core beneath is tested); services use
  `context.Background()` throughout.

---

## Ideas (not committed)

Upcoming priorities recorded on 30/11/2026: item 1 became M11 (01/12/2026); the other two follow it
(the rest below stays unordered):

1. **Evaluate an installer:** assess packaging the app with an installer. Wails' stock NSIS, MSIX,
   AppImage and nfpm files already sit in `build/` unchecked; M11 only builds plain executables. To
   decide there: code signing (SmartScreen), per-user or per-machine install, where the data lives
   on uninstall.
2. **Application update path:** prepare the path for updating the app to new versions (whether
   distributed as an executable or via an installer): how the app learns a newer release exists (a
   manual "check" against the GitHub release, never silent), how the file is replaced, and how a
   ledger from an older version is migrated (backup first).

- A second wave of component tests (follow-up of T12, archived): `BudgetProgress` states and the month
  control move to Vitest browser mode if they become components that take plain props.
- Envelope / zero-based budgets with rollover.
- Investments with securities, quantities and prices.
- A contribution guide for importers (the source is public, under the MIT license).
- Adjust the opening balance from the import review's balance warning: when the statement balance
  and the account balance differ, offer to set the opening balance so they match (follow-up of
  M2-S14; the dialog and `AccountService.SetOpeningBalance` already exist).
- Evaluate a warning when the user records a transfer (and possibly any entry) dated before the
  opening balance of one of the accounts involved: today nothing is said, and the entry counts only
  from its own date, so it can look inconsistent next to the account's balance. To decide: whether
  it is a blocking error or a dismissible warning, which flows it covers (quick entry, edit, import
  review, batch edit), and whether it offers to move the opening balance earlier (follow-up of
  M2-S14).
- Create accounts without leaving the import also when other accounts exist: from the target-account
  picker (none of the listed ones fits) and from the own-account transfer picker on a review line
  (M2-S10). With no account to pick at all, the account step already opens the new account dialog in
  place. To decide: where the action sits in each picker and how the review keeps its state while the
  dialog is open (follow-up of M2-S4 and M2-S10).

- A custom app icon: design FinancePlus's own icon (taskbar, window, installer, shortcut) in place of
  the provisional one (the Pomar mark, in use since 03/12/2026), in the Pomar identity, with the sizes
  each platform needs, macOS included.
- A dark theme pass over every screen (left out of the UX4 census, see `docs/ux4-findings.md`): capture each
  screen in the dark theme and turn what breaks a Pomar rule into stories.
- AI features, off by default (drafted and set aside on 26/11/2026): an assistant that answers
  questions about the open ledger in plain Portuguese, and later an agent that suggests tags for the
  lines the current suggester leaves empty or low. Settled so far: the user enables it per ledger and
  picks the provider and model (remote API with their own key, local endpoint optional), keys in the
  OS keyring; Go computes every figure and the model only picks tools and writes the answer; writes
  are only proposals saved after the user confirms; both are measured on a synthetic evaluation set
  (accuracy and cost per question; tagging compared against `internal/categorize`). To decide before
  detailing: what ledger data may leave the machine, prompt injection through imported descriptions,
  the exception to "the core returns no user-facing text", the entry point (panel or command bar),
  and whether actions become a milestone of their own.
