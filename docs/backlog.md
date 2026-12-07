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
The installer and the update path (items 2 and 3) follow it as M12: they need a first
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
- [x] The release workflow (S4) refuses a tag that differs from `VERSION`.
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
- [x] A workflow runs on pull requests into `main` (not on every push, to spare the runners) and manually: lint, Go and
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
green run does not prove the two E2E races are gone for good. The manual run passed on `main` on 03/12/2026 (commit
`1a43247`, the four jobs).

**Out of scope:** a matrix of Go or Node versions; running the validation for forks.

**Dependencies:** S1 (branch names). The workflow can be written before S1 and tested by the first
push.

#### M11-S4: Build and publish a release from a tag

**As** the developer, **I want** pushing `v0.2.0` to produce the executables, **so that** I never
build a release on my own machine.

**Acceptance criteria**
- [x] A workflow runs on tags `v*.*.*`: it refuses a tag that is not on `main` (full checkout and
      `git merge-base --is-ancestor`) or that differs from the version file (S2), and it runs the
      checks of S3 as a reusable workflow (`workflow_call`) instead of looking at an earlier run.
- [x] A new task (for example `task release:artifacts`) builds the artifacts; `task package` is
      **not** used: on Windows it makes the NSIS installer (out of scope) and on Linux it runs
      AppImage, deb, rpm and AUR together, so one failure breaks all. Windows: `task build` and a
      zip of the `.exe`. Linux: the binary and, if the stock AppImage or `.deb` prove to work, those
      (the stock `.desktop` category `Development;` is wrong and is fixed first). The version,
      commit and date are embedded.
- [x] It creates a **draft** GitHub release with the artifacts, a `SHA256SUMS` file and notes taken
      from `git log` since the previous tag (semantic commit types make it readable); the notes name
      the unsigned-executable warning.
- [x] A dry run (manual trigger, no tag) builds the same artifacts without creating a release, so
      the workflow is testable before the first real tag.
- [x] A release artifact is started once on a Windows machine and a Linux one: it opens,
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
both builds (clean stamp) and assemble passed, the first Linux production build among them. The dry
run passed on `main` on 03/12/2026 (commit `1a43247`): guard, the CI jobs, both builds and assemble,
with publishing skipped and no release created. The tag `v0.1.0` (`1a43247`) passed the same day:
the tag check, the CI jobs, both builds, assemble and publish, leaving a draft release with the
Windows zip, the Linux tar.gz and `SHA256SUMS`; with no earlier tag the notes say "First release."
after the unsigned warning and the requirements. The draft's Windows zip was downloaded and started
on 03/12/2026 with `LOCALAPPDATA` and `APPDATA` pointed at an empty temporary folder: `SHA256SUMS`
matched, the archive holds the three files, first run, a ledger without password, the synthetic
`nubank-account.ofx` imported (22 entries), home, spending report, version, close and reopen with the
data there, no process left after closing and nothing written beside the executable. The same day
the known Linux limits (second launch, side snapping, window menu, no D-Bus) were added to the draft
notes, and the draft's Linux archive passed the same steps, plus maximize, restore and a second
launch leaving one process, on Ubuntu 26.04.1 (GNOME Shell 50.1, GTK 4.22.4, WebKitGTK 2.52.6) in a
headless GNOME Shell with temporary `HOME` and XDG folders, at 1920 × 1080 and 2458 × 1382. What it
found is under *Linux findings* (the snapping line of the notes was corrected after it); minimize, edge resize, double-click, a ledger with password, sync
and CSV or PDF import were not tried there.
On 03/12/2026 the Windows archive of that pull request run was started on the developer's machine with
the app's data moved away: first run, a ledger without password, the
synthetic `nubank-account.ofx` imported (22 entries), home, spending report and version shown, closed
and reopened with the data there. In the places compared (Downloads, the extracted folder and both
AppData roots) only the data folder and the WebView2 folder appeared.
The Linux archive of the pull request run for `b03fa96` (stamped with the merge commit `47f7c95`) was
run the same day in WSLg (Ubuntu 26.04.1, GTK 4.14.5, WebKitGTK 2.52.6) with `HOME` and the XDG
folders pointed at an empty temporary folder, so not in a desktop session: the
archive holds the three files, first run, a ledger without password, the synthetic
`nubank-account.ofx` chosen in the native file dialog and imported into an account created during the
import (22 entries), spending report, version, maximize and restore, a second start leaving one
process, close and reopen with the data there. The app wrote its data folder, its WebKit data and
cache folders and the graphics caches; nothing beside the executable. Without a D-Bus session bus it
exits with status 1 and writes no message. The checksum was not compared.
Later on 03/12/2026 the Linux archive of the pull request run for `8521d26` (stamped with the merge
commit `e26d871`) was run on an Ubuntu 26.04.1 machine (GNOME Shell 50.1, GTK 4.22.4, WebKitGTK
2.52.6) with `HOME` and the XDG folders in a temporary folder: `SHA256SUMS`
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
- [x] The *Open checks* about Linux (single instance, M6-S5, M8-S4) are run on the Linux artifact of
      S4 where they can be, and the ones that cannot are stated in the release notes as known
      limits.
- [x] Each archive carries the app's `LICENSE` and the notices the licenses of what the binary
      includes ask for (added 02/12/2026, from the README review).
- [x] The first version is `0.1.0` (decided 03/12/2026: the placeholder stays as the real number),
      the release notes are read by the user, and the draft is published by the user.

**Published (03/12/2026):** [`v0.1.0`](https://github.com/Lukff/financeplus/releases/tag/v0.1.0)
(`1a43247`) is the latest release, with the Windows zip, the Linux tar.gz and `SHA256SUMS`. The
publish command was run in a Claude session at the user's request.

**As built (02/12/2026), license notices:** `tools/release package` generates
`THIRD_PARTY_NOTICES.txt` and archives it with `LICENSE` (*Testing*, Releases from a tag). Checked on
Windows: the zip holds the three files, with 104 third-party components. On that day no GPL, LGPL,
AGPL or MPL code was linked into the app. The Linux archive was built on the pull request and passed
the same three-file verification; its notices were not read.

**Linux checks (03/12/2026):** single instance and M6-S5 were run (the password flows of M6-S5 on a
local build of `8521d26`, the rest on the CI archive), and M8-S4 in a headless GNOME Shell; what is
left of M8-S4 is in *Open checks*. The limits found are under *Linux findings*; the `0.1.0` release
notes state the second launch, side snapping, window menu and no D-Bus ones, and not that M8-S4 was
never checked by hand. It was, on 04/12/2026, with the `0.2.0` `.deb` in a physical session; the
failures found then are under *Linux findings* and in no release notes.

**As built (02/12/2026), migrations:** `internal/db/migrations/00100_baseline.sql` replaces the 27
earlier files; its schema and seed rows were compared with those of a ledger built by them and
match. A ledger, backup or folder file of a development build is refused with `pre_release_ledger`
and left unchanged (*Technical decisions*, Migrations). The tests of the old data rewrites went with
the migrations; a synthetic ledger with rows in every table
(`internal/db/testdata/baseline_data.sql`) is opened through the shipped migrations and a simulated
later one (`internal/db/dbtest`). The message was seen in the real Windows window on 04/12/2026
(release `0.2.0`, a test ledger with its version history rewritten): in Portuguese, without
technical text, the file unchanged and another ledger still opening.

**Out of scope:** the installer and the update path.

**Dependencies:** S4 and S5.

**Definition of done:** a tag on `main` produces a draft release with Windows and Linux builds that
the user ran on Windows and Linux, after CI went green on the same commit, and the README describes
how to get and run it.

---

## Next milestone

### M12: Installer and update path

**Goal:** someone who has FinancePlus installs it without unpacking an archive, learns that a newer
version exists, and moves to it without putting a ledger at risk.

**Status:** detailed 03/12/2026 from items 2 and 3 of the priorities of 30/11/2026; the decisions
below were confirmed by the user on 04/12/2026, with the check also running when the app opens.
`0.1.0` does not wait for S1 (decided 03/12/2026), so copies of it cannot check for a newer version
from inside the app.

**What already exists:** `build/` holds Wails' stock NSIS, MSIX, nfpm and AppImage files, never run
(the NSIS script has a per-user scope; the stock `.desktop` category is wrong). A newer app writes a
`before-migration` backup before migrating an older ledger, and an older one refuses a newer ledger
(`schema_too_new`). The pinned Wails ships `pkg/updater` with a GitHub provider that can check a
download against `SHA256SUMS`; it was tried in S4 and not adopted.

**Decisions (04/12/2026):**
- **No paid code signing:** the SmartScreen warning stays and the release notes keep saying so.
- **Per-user install on Windows** (no administrator prompt). Uninstalling keeps ledgers, backups
  and settings, unless the person asks for them to be removed (added 04/12/2026).
- **The check runs when the app opens and on demand:** a newer version found on opening shows a
  small notification inside the app. The request sends nothing about the user or the ledgers, and
  the app never downloads or installs by itself.
- **Notify first, replace later:** S1 tells and opens the release page; replacing the program from
  inside the app (S4) is only built if the Wails updater proves reliable. It did not: S4 was
  dropped.

**Suggested order:** S1, S2, S3, S5; S4 last.

**Published (04/12/2026):** [`v0.2.0`](https://github.com/Lukff/financeplus/releases/tag/v0.2.0)
(`7b07680`) is the latest release, with the Windows installer and zip, the Linux `.deb` and tar.gz
and `SHA256SUMS`. Its notes were written by hand over the generated ones. The publish command was run
in a Claude session at the user's request. `0.2.0` is the first version that tells about a newer
release.

**Published (07/12/2026):** [`v0.2.1`](https://github.com/Lukff/financeplus/releases/tag/v0.2.1)
(`ef4f1d0`) is the latest release, with the same five files: the fixes for dropping a statement on the
window and for resizing beside a scrollbar. Hand-written notes, published in a Claude session at the
user's request. Its executables were not downloaded or tried; the fixes were checked in local builds.

#### M12-S1: Check for a newer version

**As** a person using FinancePlus, **I want** to be told when there is a newer version, and to be
able to ask, **so that** I do not have to remember to look.

**Acceptance criteria**
- [x] "Sobre o FinancePlus" (Configurações) has an action that compares the app's version with the
      latest published release; drafts and prereleases do not count.
- [x] It says one of: up to date, a newer version (with its number and a way to open the release
      page), or that it could not check (offline, GitHub unavailable), with no raw error.
- [x] The same check runs when the app opens, without delaying it. A newer version shows a small
      notification inside the app with its number and the way to the release page; up to date and
      "could not check" show nothing.
- [x] The check on opening can be turned off in Configurações; it is on by default, and the choice
      belongs to the computer, not to a ledger.
- [x] No other request happens; the request carries no personal or ledger data.
- [x] Version comparison and the reading of the answer are pure Go with tests; no test reaches the
      network.
- [x] *Technical decisions* records that the app now makes this one network request.

**As built (04/12/2026):** `internal/updates`, `config.LoadSettings`, `UpdateService`, a button,
result line and switch in "Sobre o FinancePlus", and a toast with "Ver versão" on opening (*Technical
decisions*, Desktop application). Go tests run against a local server and E2E on the mock build. The
real GitHub answer was checked once with a temporary test (running `0.0.9` it names `0.1.0`, running
`0.1.0` it is up to date). `task verify` passed (889 frontend tests, 396 E2E). Tried in the real
window on Windows the same day with a local build stamped `0.0.9` and temporary data folders: the
notice for `0.1.0` on opening, "Ver versão" opening the release page in Chrome, the button in
Configurações, and no notice on reopening after turning the switch off. Later the same day the
network was really switched off: on Windows the button explained the failure; on Linux (Ubuntu
26.04.1, physical session) nothing showed on opening and the button gave the same explanation, and
"Ver versão", from a build of tag `v0.2.0` numbered `0.1.9`, opened the release page in the
browser. The user
approved on 04/12/2026 that the notice stays until dismissed; the Toast rules of the Pomar say so
(the published view was not updated).

#### M12-S2: A Windows installer

**As** a Windows user, **I want** to install the app, **so that** it has a shortcut and an entry to
remove it.

**Acceptance criteria**
- [x] NSIS (the stock script) and MSIX are compared and one is chosen, with the reason written down;
      unsigned MSIX is expected to be ruled out.
- [x] The release carries the installer beside the zip, listed in `SHA256SUMS`, with the license
      and the notices.
- [x] Installing over an older version keeps ledgers, backups, settings and passwords; uninstalling
      keeps them too unless the option below is marked. Both are tried on a real Windows.
- [x] The uninstaller offers to also remove the local data, unmarked by default (asked by the user
      on 04/12/2026). Marked, it removes everything the app keeps on the computer, the passwords it
      saved in the Windows Credential Manager included (confirmed the same day). A silent uninstall
      and an upgrade never remove it. Marking it asks for a second confirmation that says what is
      lost and that it cannot be undone; what goes is the data folder (`%LOCALAPPDATA%\FinancePlus`:
      ledgers, backups, settings, logs), the WebView2 data and those passwords; a sync folder is
      never touched.
- [ ] A missing WebView2 runtime is handled by the installer. Built (the installer carries
      Microsoft's bootstrapper, which downloads the runtime) and left untested by the user's choice
      (04/12/2026): a computer without it is rare.

**As built (04/12/2026):** NSIS (`technical-decisions.md`, *Desktop
application*); `build/windows/nsis/project.nsi` installs per user in English or Brazilian
Portuguese; the marked option runs `financeplus.exe --remove-local-data` (`internal/config`, tested
in Go); `task release:artifacts` builds the installer on Windows and `tools/release` refuses a
release without it. `task release:artifacts` built it on Windows with NSIS 3.13, without warnings.
A dry run of the release workflow on `develop` (04/12/2026) passed with the pinned NSIS 3.11: it
built the installer on `windows-2025` and listed it in `SHA256SUMS`. That installer was not run.

Tried on a real Windows 11 in Portuguese (04/12/2026): the install in the default folder with no
administrator prompt, shortcuts and the uninstall entry, the app opened from the Start menu with the
ledgers already on the computer; installing over the same version (with the app open, NSIS reports
that it cannot write the program and "Repetir" finishes once the app is closed); uninstalling with
the app open stops with the message and removes nothing; uninstalling removes the program,
shortcuts and entry and leaves a file it did not install; silent install over and silent uninstall.
The ledger, `ledgers.json`, the WebView2 data and the saved passwords stayed. The data option's name
was cut off in the list, so it was shortened and given a description.

The data removal was tried the same day, on test ledgers only: the confirmation opens with "Não"
selected and returns to the options; with a ledger open the removal is refused and deletes nothing;
with the app closed it removed the program, the data folder, the WebView2 data and both saved
passwords (a ledger's and a sync's). No ledger there had a sync folder: leaving it alone is covered
by the Go test only.

A second round the same day started from the `v0.1.0` binary, packaged with the current script, and
updated it with a build numbered `0.1.1` (same schema: no migration ran). The ledger with its
password, an account and its balance, the chosen theme and the synced state survived an update
through the installer's pages; a silent reinstall of the old one and update over it left the
ledger, `ledgers.json`, an automatic backup and the saved password identical. A silent uninstall
kept a placeholder file in `backups`. A variant of the script forced to English showed the install
pages, the uninstall options and the data option's description, the confirmation, the refusal with
the app open (nothing removed) and the completed removal, with no text cut off; the "Sim" and "Não"
buttons are Windows' own. That removal, on a ledger with a sync folder, took the program, the data
folder, the WebView2 data and the saved password, and left the encrypted file in the folder
unchanged.

The installer the release workflow built for the `v0.2.0` draft (NSIS 3.11) was run on the same
Windows on 04/12/2026, after its checksum matched `SHA256SUMS`: a silent install, a ledger created,
the synthetic `nubank-account.ofx` imported (22 entries), version `0.2.0` shown, the check answering
that it is the latest, the data there after closing and reopening, the file dialog's button in
Portuguese, and an uninstall with the data option marked that left no program, data folder, WebView2
data, uninstall entry or process. Its install pages were seen in a second run later that day
(*Windows findings*).

#### M12-S3: A Linux package

**As** a Linux user, **I want** a package for my system, **so that** the app shows in the menu with
its icon.

**Acceptance criteria**
- [x] `.deb` and AppImage are tried and what ships is decided; the `tar.gz` stays.
- [x] The menu entry has the right name, category and icon, and the package states its GTK 4 and
      WebKitGTK 6.0 dependencies.
- [x] Install, upgrade and removal are tried on a real Linux and keep the user's data.

**As built (04/12/2026):** Linux ships the `tar.gz` and a `.deb`; no AppImage (decided by the user
the same day, after it was tried), and Wails' stock packaging tasks and AppImage files are gone.
`build/linux/nfpm/nfpm.yaml` and a committed `.desktop` file describe the package
(`technical-decisions.md`, *Desktop application*); on Linux `task release:artifacts` also builds it
and `tools/release` refuses a release without it.

Tried on an Ubuntu 26.04.1 machine (GNOME Shell 50.1, Wayland) with the package built from
`2a53ac7`: `tar.gz` and `.deb` built and verified, `desktop-file-validate` clean, installed with
both dependencies, the menu entry confirmed by the user in their session (the category read from the
file), one dock icon. In a virtual GNOME session with its own home and keyring: a ledger with
password, an account and the synthetic OFX imported (22 entries), undone and imported again; an
update to `0.1.1` kept the ledger, a backup, `ledgers.json`, `settings.json`, the theme and the
password; removal took the program, entry, icon and documents and left the data identical. The
AppImage built and opened there, but weighed 130 MB against 8.8 MB, still needed the system's
WebKitGTK, carried files needing glibc 2.43, forced X11 with a stock `.desktop` file and downloaded
unpinned tools to build.

That run found two defects, fixed afterwards (the published package is tried below): the package did not declare
the glibc it needs (now `libc6 (>= 2.38)`, and the release refuses a binary needing a newer one;
the check read a real Linux program on Windows), and the native dialogs' button said "Open" in
Portuguese (its text now comes from the interface). A dry run of the release workflow on `2754435`
(04/12/2026) then built the `.deb` on `ubuntu-24.04`, which passed the glibc check, and listed it in
`SHA256SUMS`; that package was not installed.

The published `0.2.0` `.deb` was installed on a physical Ubuntu 26.04.1 session on 04/12/2026
(checksum matched, nothing missing in `ldd`, the binary equal to the `tar.gz` one, name and icon in
the menu). It updated a `0.1.0` `tar.gz` run: the ledger with its password, 22 entries, balance and
theme stayed, the data tables identical and the integrity checks clean. The dialog button read
"Abrir" and "Escolher pasta" in Portuguese, "Open" and "Choose folder" in English. `apt remove`
took the package and left the data and the saved password identical. Ubuntu 24.04 and Debian 13
were not tried (no container tool on that machine).

#### M12-S4: Update from inside the app (dropped)

**As** a person using FinancePlus, **I want** the app to fetch and apply the new version, **so that**
updating is one action.

**Acceptance criteria**
- [ ] A spike tries `pkg/updater` with a real release on Windows and Linux, installed and unpacked,
      and ends in a decision to build or to drop this story. Decided: drop. The installed app was
      not tried, by the user's choice.
- [ ] If built: the download is checked against `SHA256SUMS` before anything is replaced, a failure
      leaves the running version intact, and unsaved or unsent work is handled before restarting.
- [ ] If built: the state matrix of the file swap is written and tested first (`AGENTS.md`,
      *Commits*).

**Dropped (04/12/2026)** by the user after the spike: updating stays by hand, from the release page
the notice opens. The two "if built" criteria do not apply.

**Spike (04/12/2026):** `pkg/updater` of the pinned Wails was driven by a
throwaway program on Windows and on Linux (WSL): against the published `0.1.0` release, and against a
fake GitHub on `localhost` with archives made to match the published names and layout. No installed
app was used (`0.1.0` publishes neither installer nor `.deb`).
- It cannot apply what is published: from the real release it picked the right archive, downloaded it
  and checked it against `SHA256SUMS` on both systems, then refused it, because the `.zip` and
  `.tar.gz` hold three files and it requires one. Nothing was left in the temporary folder. With the
  executable alone in a local archive, it swapped and relaunched on both systems.
- Its default choice of asset took the installer on Windows and the `.deb` on Linux, put it in the
  executable's place, failed to start it and restored the old one.
- A wrong digest is refused, but an archive missing from `SHA256SUMS`, or a release without that
  file, is installed unverified.
- In a folder it cannot write (as under `/usr/bin`, so any `.deb` install), the app has already
  quit when the swap fails and nothing reopens it.
- A new file that does not start is rolled back; from reading the code, one that starts and then
  crashes is not.
- On Windows every update leaves a `financeplus.exe.old.<number>` beside the program until the next
  one. From reading the code and the installer script, on an installed copy that file would also keep
  the folder after uninstalling, and Windows would go on showing the old version.
- Using it would also mean calling its helper first thing in `main`, before the data folder is
  touched, and making sure the app quits within 30 seconds, the closing question included, or the
  swap is given up.

#### M12-S5: Moving a ledger across versions

**As** a person with data in `0.1.0`, **I want** the next version to open it safely, **so that**
updating never costs me the ledger.

**Acceptance criteria**
- [x] A synthetic ledger created by `0.1.0` is kept as a fixture and opened by every later build in
      a test, with the integrity check.
- [ ] The first release with a new migration is tried on a copy of that ledger: the
      `before-migration` backup is written and restores.
- [x] A synced folder file used by two computers on different versions is explained on both, with
      neither file damaged.
- [x] The README says how to update and how to go back.

**As built (04/12/2026):** the fixture is `internal/db/dbtest/testdata/ledger-0.1.0.sql`, a text dump
of a synthetic ledger written by the code of tag `v0.1.0` with a row in every table; the tests open
it with this build and with one more migration, and exercise the `before-migration` backup and the
way back on it (the second criterion stays open until a release really adds a migration). Between
versions, the newer computer migrates an older folder file on a copy; the older one refuses a newer
file on receive, on "use the folder's version" and now also on "Manter a minha", which would have
replaced it (`0.1.0` still does, keeping a backup). The two versions were simulated in tests; no two
different releases with different formats exist yet.

**Out of scope:** paid signing, macOS, silent or automatic updates, app stores.

**Open questions**
- Where releases are announced beyond the releases page, if anywhere.

---

## Open checks

Built but not verified yet, one line each. Tick and remove a line once it is checked; a story keeps its
own unchecked boxes too.

- [ ] **M12-S5:** the way back in the README, followed by hand, and the refusal of "Manter a minha"
  seen in the real window; both need a release with a new migration.
- [ ] **M12-S3:** the `.deb` of a release installed on Ubuntu 24.04 or Debian 13.
- [ ] **M12-S2:** on a Windows in English, the language picked by itself and the message of an
  unmarked uninstall with the app open.
- [ ] **Single instance** on macOS (checked on Windows, and on Linux in WSLg and GNOME).
- [ ] **UX1-S5:** the row actions and `fp-menu` heard with a screen reader. Their names were read through
  Windows UI Automation on 04/12/2026 (account register): every action and menu item names its entry;
  the two "Abrir calendário" buttons do not say which date, and entries with the same description
  get the same names.
- [ ] **UX1-S10:** not met on Windows (04/12/2026): in a 1280 × 800 window the schedule dialog with
  "Mais opções" open already scrolls (only its body; header and buttons stay), while the criterion
  says only below 700 px. To decide: change the dialog or the criterion.
- [ ] **M8-S4:** failed in parts, by hand in a physical Linux session (04/12/2026): the top-right
  corner does not resize and side snapping misplaces the window in some setups (*Linux findings*).
- [ ] **M9:** E2E for importing a statement in another currency (S7), forecasts in such an account and
  reports; the mock import and reports do not convert yet.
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

- **Windows findings (04/12/2026,** release `0.2.0` installed on Windows 11, synthetic data; open):
  - While a page scrolls, pressing the right edge or the bottom-right corner reaches the scrollbar
    instead of resizing. Likely cause: the Wails runtime moves its resize zone inward only for a
    scrollbar of the document, and the app's page scrolls in an inner element. Without a scrollbar
    every edge and corner resizes, down to 960 × 600. Fixed the same day; passed on Linux too on 07/12/2026.
  - A file dragged onto the window showed "Solte para importar" with the blocked cursor and could not
    be dropped (tried by the user). Fixed the same day; the user dropped the file in both places in a
    local build.
  - In a 960 px wide window the title of Contas is cut to "C…" by the header buttons.
  - Passed the same day: the pages of the installer built by the release workflow (welcome, folder
    and finish in Portuguese, no administrator prompt; downloaded with `gh`, so SmartScreen was
    not exercised) and its uninstall removing the data, which left nothing behind; the send prompt
    on closing with unsent changes; the Início card grid at
    960 × 600, 1280 × 800 and maximized on a 2560 × 1080 screen (nothing cut or overflowing, no
    empty column); the single dot of the collapsed sidebar (UX1-S15).
- **Linux findings (03/12/2026 and 04/12/2026,** from the checks on GNOME 50 / Wayland; still open):
  - A second launch exits and leaves one process, but does not raise or unminimize the window: GNOME
    only notifies that "financeplus" is ready, under the id `org.wails.financeplus`.
  - Side snapping needs half of the free desktop width to hold the 960 px minimum window. On a
    1920 px screen with Ubuntu's side dock 1853 px are free: with the tiling assistant, Super+Left
    leaves the window 960 wide without moving it to the side, and dragging to the left edge puts part
    of it under the dock, hiding the app menu; without the assistant it does not snap. With the
    assistant and no dock, and on a 2458 px screen with both, it snaps. By hand on 04/12/2026 (`0.2.0`,
    1920 × 1080, dock at the bottom): at 125% with the assistant, Super+Left and Right go to the side a
    little wider than half and dragging left does too, but dragging right starts the window in the
    middle and cuts about a third of the screen off it; at 125% without the assistant neither keys nor
    dragging snap sideways; at 100% without it both give an exact half. Switching the assistant back
    on with the app open (100%) left half-sized windows in the middle and cut ones, until the app was
    restarted.
  - The top-right corner, by the close button, does not resize the window (04/12/2026, 125%); the
    four edges and the other corners do, down to 960 × 600. Still so on 07/12/2026 (no resize
    cursor there). Cause not looked into.
  - The window menu opens with Alt+Space, not with a right click on the app's bar.
  - The title of the native file and folder dialogs is cut off in both languages ("Escolher ext...",
    "Choose the s..."). The confirm button, "Open" in English on 03/12/2026, follows the app's
    language since `0.2.0`.
  - `free(): corrupted unsorted chunks` printed once, apparently as the first instance was closed,
    after creating a ledger, importing through the native dialog, window operations and a second
    launch. Exit code and backtrace were not captured; no process was left and the database passed
    `integrity_check`. Five full repetitions (two under gdb) did not show it, nor six runs with the
    error output captured on 04/12/2026; cause unknown.
  - The log gets a warning "Window #1 not found" on every close (seven of seven, `0.1.0` to `0.2.0`).
  - Without the `task` command, `wails3 task version:set -- X.Y.Z` loses the version; `go run
    ./tools/docscheck set-version X.Y.Z` works.
  - Without a D-Bus session bus the terminal shows nothing, but `financeplus.log` records a fatal
    error.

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

The priorities recorded on 30/11/2026 became M11 and M12; what follows is unordered, except what is
marked as a priority.

- **Priority: ledgers presented as profiles** (prioritized by the user on 04/12/2026; the open
  question of 12/11/2026 in `project.md` about a friendlier word than "livro"): think of calling
  them profiles and presenting them as such on the start screen, for example like choosing a profile
  in a streaming app, with customizations of each profile such as an accent color. To decide when
  detailing: the word (and the Pomar vocabulary with it), what else a profile can customize (picture
  or icon, name), which accent colors keep the contrast in both themes, where the customization is
  stored (it has to show before the ledger opens, also for one with a password) and whether it
  travels with sync. Goes with the ideas on the language per computer and on separating computer and
  ledger settings.
- **Overlapping spending bars** (asked by the user on 04/12/2026, to study later): find a way to
  overlay the bars of a spending chart that hold the same transactions, so the shared amount is seen
  as shared and not as separate spending. To study: which charts it applies to, how bars that share
  only part of their amount are drawn, and more than two sharing the same one.
- **Another layout for reviewing imports** (asked by the user on 04/12/2026, to try out): review the
  lines as cards, one decision at a time, in the spirit of the game Reigns or of Slack's card layout
  for catching up on conversations. It is a starting point, and something different may be tried. To
  study: which review it replaces or sits beside (the import review, *A revisar*), what each gesture
  or key decides (payee, tags, other account, skip), how to go back, and how a long statement stays
  quick; a throwaway prototype before any story.
- **Font size setting** (asked by the user on 04/12/2026): let the user choose the size of the text,
  and consider a somewhat larger default, since today's feels small to them. To decide when
  detailing: the steps offered and the new default, whether the choice belongs to the computer (it
  depends on the screen) or to the ledger, whether spacing and controls grow with the text, and that
  the screens still fit the 960 × 600 minimum window at the largest step. A Pomar change (type
  tokens).
- **Computer settings apart from ledger settings** (asked by the user on 04/12/2026): Configurações
  mixes both and the user finds it confusing; think of a way to separate them visually. Today the
  check for a newer version belongs to the computer, theme, width, language and shortcuts to the
  ledger, and "Sobre o FinancePlus" is about the app. To decide when detailing: sections, tabs or two
  screens, and whether the computer's settings are also reachable from the ledger picker. Goes with
  the ideas on the language per computer and the font size.
- **Language chosen per computer** (asked by the user on 04/12/2026, for a coming update): the choice
  belongs to the computer and is offered on the start screen (the ledger picker). A ledger may have
  its own choice, optional and off by default; when on, it overrides the computer's inside that
  ledger, never on the start screen. Today the language is a preference of each ledger, and the
  picker shows the one last applied on the machine. To decide when detailing: what happens to the
  language already saved in existing ledgers.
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
