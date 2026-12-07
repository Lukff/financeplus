# M12: Installer and update path

> Milestone archived from [`backlog.md`](../backlog.md). Published as `v0.2.0` (04/12/2026) and `v0.2.1` (07/12/2026). S4 was dropped; the missing WebView2 case of S2 and the migration criterion of S5 stay unverified (see *Open checks* in `backlog.md`).
> Story IDs (for example `M12-S1`) stay valid.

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
