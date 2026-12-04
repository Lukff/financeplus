# FinancePlus

[![CI](https://github.com/Lukff/financeplus/actions/workflows/ci.yml/badge.svg?event=pull_request)](https://github.com/Lukff/financeplus/actions/workflows/ci.yml)

A personal finance desktop app with double-entry bookkeeping underneath and an interface made for
people who are not accountants. It runs locally, has no server, and keeps each set of books
("ledger") in its own SQLite file on your machine.

![Home screen](docs/images/home.png)

![Spending report](docs/images/reports.png)

*Screenshots show invented data.*

## Languages

The interface is available in **Brazilian Portuguese** (the default) and **English**. Switch in
Settings or in the command bar (`Ctrl K`); dates and numbers follow the chosen language. A ledger
keeps its books in Brazilian reais or US dollars, and can hold accounts in the other currency.

## What it does

- **Ledgers:** several independent ones, each with an optional password. The password locks opening
  the ledger on this machine and encrypts its sync file; the local database and backups are not
  encrypted.
- **Entries:** "spent / received / transferred" for daily use, balanced splits underneath, and
  classification by tags organized in trees.
- **Accounts:** bank accounts, wallets, credit cards, investments and loans.
- **Import:** OFX statements, Mercado Pago account CSV and card invoice PDF, and any other CSV
  through a column mapping; deduplication, rules and suggestions that learn from your history.
- **Cards and planning:** statements and installments, recurring and one-off forecasts, monthly
  limits by tag.
- **Reports:** spending, tag comparison, net worth and cash flow.
- **Sync and backups:** each ledger can be sent to and received from a cloud-synced folder as one
  file, encrypted with the ledger password (a ledger without a password is sent unencrypted only if
  you choose that explicitly). Backups are made before anything replaces your data.

Open banking, mobile apps and automatic background sync are not part of it. The full scope is in
[`docs/project.md`](docs/project.md).

## Download

Builds are published on the [releases page](https://github.com/Lukff/financeplus/releases); take
the latest release. Its notes list the known limits.

- **Requirements:** Windows 10 or 11 (tried on 11 only) with the WebView2 runtime, or Linux x86-64 with GTK 4 and
  WebKitGTK 6.0 (Ubuntu 24.04, Debian 13 or later). macOS is not built.
- **The executables are not code-signed.** Windows SmartScreen warns before running them ("More
  info", then "Run anyway"). Compare the download with the release's `SHA256SUMS` first
  (`Get-FileHash <file>` on Windows, `sha256sum -c SHA256SUMS --ignore-missing` on Linux).
- Each archive holds the executable, the app's license and `THIRD_PARTY_NOTICES.txt`, with the
  licenses of what the executable includes.
- From the version after `0.1.0`, Windows also has an installer (`…-installer.exe`): it installs for
  your user only, with a Start menu entry. Uninstalling keeps your ledgers unless you mark the
  option to remove them.
- From the same version, Debian and Ubuntu also have a package (`…-linux-amd64.deb`), installed with
  `sudo apt install ./<file>`; removing it keeps your ledgers (tried on Ubuntu 26.04).
- Development builds made before the first release used another database format: their ledgers
  cannot be opened.

## Updating and going back

Your ledgers are kept apart from the program (see *Privacy and data*), so replacing the program
leaves them where they are.

- **Update:** close the app, then run the new release's installer, install its `.deb`, or replace
  the executable with the one in its archive. When a new version changes the ledger format, it first
  keeps a copy of each ledger it opens, named `…-before-migration.db`, among that ledger's backups.
- **Two computers on one synced folder:** update both. A computer on the older version refuses a
  folder file saved in a newer format, says so and changes nothing. Version `0.1.0` still lets
  "Manter a minha" ("Keep mine") replace such a file (the file replaced stays in that computer's
  backups): update before using it.
- **Go back:** close the app and install the older release the same way (for the `.deb`,
  `sudo apt install --allow-downgrades ./<file>`). If the ledger format did not change, that is all.
  If the older version says a ledger was created by a newer one, open the app's data folder, find
  the ledger's id in `ledgers.json`, move `ledgers/<id>.db` and its `-wal` and `-shm` files (if
  any) somewhere safe, and copy the wanted `backups/<id>/…-before-migration.db` to
  `ledgers/<id>.db`. What you entered after the update is not in that copy.
- **After going back, with sync:** the folder may still hold the newer version's file. Sending from
  the older version replaces it with the restored ledger; update the other computer, or leave sync
  alone, if you still need what is in it.

## Build from source

You need:

- [Go](https://go.dev/dl/) (the latest stable release; `go.mod` states the minimum). On Linux take
  it from that page: with Ubuntu 26.04's own Go 1.26 package the build rewrites the committed icon
  files and `task release:artifacts` fails;
- [Node.js](https://nodejs.org) at the version in [`.node-version`](.node-version), and
  [pnpm](https://pnpm.io) at the version in `frontend/package.json`;
- [Task](https://taskfile.dev);
- on Windows, [NSIS](https://nsis.sourceforge.io) 3, only to package a release;
- the Wails v3 CLI, at the version pinned in `go.mod`:

  ```bash
  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0-alpha2.117
  ```

- on Linux, a C toolchain, `pkg-config` and the GTK 4 and WebKitGTK 6.0 development packages
  (`libgtk-4-dev` and `libwebkitgtk-6.0-dev` on Debian and Ubuntu).

Then:

```bash
wails3 doctor                    # lists what is missing on this machine
pnpm --dir frontend install      # frontend dependencies
task dev                         # the app in dev mode, with frontend hot reload
task build                       # production build into bin/
```

## Development

```bash
pnpm --dir frontend exec playwright install chromium   # once, for the browser tests
task hooks          # once per clone: commit message and docs checks
task test           # Go tests and frontend tests (unit and component)
task e2e            # end-to-end tests on a mock build (no Go, no window)
task lint           # vet, staticcheck, type check, ESLint, Prettier
task verify         # lint, tests, coverage floor, vulnerability audit and e2e (Windows)
task design:tokens  # regenerates the design tokens CSS
```

The coverage floor was measured on Windows and only holds there: on Linux run `task lint`,
`task test`, `task audit` and `task e2e` instead of `task verify`. Browser tests use Playwright's
bundled Chromium; do not point them at an installed Edge or Chrome.
In dev mode, `#/dev/componentes` shows the component catalog.

Releases:

```bash
task version:set -- 0.1.0   # writes the version into every file that repeats it
task release:artifacts      # builds this OS's binary and archives it into dist/
```

Work happens on `develop`; `main` only takes pull requests from it, and a version tag on `main`
produces a draft release.

## Where things are

| Path | Content |
|---|---|
| `main.go`, `services/` | Wails shell and the thin adapters it binds |
| `internal/` | the core in plain Go: bookkeeping, database, importers, schedules, budgets, reports, sync |
| `frontend/` | Svelte 5 and TypeScript interface; messages in `frontend/messages/` |
| `testdata/` | synthetic fixtures |
| `build/` | Wails configuration and the per-OS build tasks |
| `tools/`, `.githooks/`, `.github/` | docs checks, release helpers, git hooks and CI |
| `docs/` | the source of truth |

Start with [`AGENTS.md`](AGENTS.md) (rules and architecture), then
[`docs/project.md`](docs/project.md), [`docs/technical-decisions.md`](docs/technical-decisions.md),
[`docs/backlog.md`](docs/backlog.md) and the
[design system](docs/design-system/README.md).

## Privacy and data

The app keeps ledgers, backups and logs in the local application data folder
(`%LOCALAPPDATA%\FinancePlus` on Windows, `~/.local/share/FinancePlus` on Linux), never inside a
sync folder, and none of those files is encrypted. The ledger password is kept only in the operating
system keyring; where there is none, it is typed each time.

There is no telemetry. From the version after `0.1.0`, the app asks GitHub for the latest release
when it opens (Settings turns that off) and when you ask; nothing about you or your ledgers is sent,
and nothing is downloaded or installed.

Real statements, ledger databases and backups never go into this repository. Samples used to study
a format stay in `local/`, which git ignores; fixtures in `testdata/` are synthetic.

## License

[MIT](LICENSE). The bundled Manrope font has its own license
([SIL Open Font License](docs/design-system/fonts/OFL.txt)).
