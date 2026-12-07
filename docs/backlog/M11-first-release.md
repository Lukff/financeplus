# M11: First release: branches, versions and a release pipeline

> Milestone archived from [`backlog.md`](../backlog.md). Published as `v0.1.0` on 03/12/2026.
> Story IDs (for example `M11-S1`) stay valid.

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
