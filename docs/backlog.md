# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M7 and UX1 to UX5 are archived in [`backlog/`](backlog/) (one file each).
> Last updated: 27/11/2026

---

## Completed milestones and tracks

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. The Linux build was checked by the user on 14/11/2026.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.
- [M3: Sync](backlog/M3-sync.md): stories M3-S1 to M3-S8. Checked by the user on Windows and Linux; the detailed vault checks and a half-synced file from a real cloud folder were dropped by the user on 14/11/2026.
- [M4: Cards + recurrences](backlog/M4-cards-recurrences.md): stories M4-S1 to M4-S8. Built and walked through by the user on a test livro; validated by the user on 12/11/2026.
- [M5: Budgets + dashboards](backlog/M5-budgets-dashboards.md): stories M5-S1 to M5-S10. Validated by the user on 12/11/2026.
- [M6: One password per ledger](backlog/M6-one-password.md): stories M6-S1 to M6-S5. Approved by the user on 27/11/2026; the manual Linux check without a keyring is in *Open checks*.
- [M7: One-off forecasts](backlog/M7-one-off-forecasts.md): stories M7-S1 to M7-S5. Approved by the user and checked in the real window on 27/11/2026.
- [UX1: Interface consistency and simplification](backlog/UX1-interface-consistency.md): stories UX1-S1 to UX1-S18. Validated by the user on 13/11/2026; three small checks in *Open checks*.
- [UX2: Atomic components](backlog/UX2-atomic-components.md): stories UX2-S1 to UX2-S5. Validated by the user on 13/11/2026.
- [UX3: Spending and budgets together](backlog/UX3-spending-budgets.md): stories UX3-S1 to UX3-S5. Checked by the user in the real window on 13/11/2026.
- [UX4: Layout consistency review](backlog/UX4-layout-consistency.md): stories UX4-S1 to UX4-S10. Approved by the user in the real window on 14/11/2026.
- [UX5: Command bar](backlog/UX5-command-bar.md): stories UX5-S1 to UX5-S3. Verified by the user on 26/11/2026.

## Open checks

Built but not verified yet, one line each. Tick and remove a line once it is checked; a story keeps its
own unchecked boxes too.

- [ ] **Single instance** on macOS and Linux (checked on Windows only).
- [ ] **UX1-S15 door 4:** drop a file onto the real window; the rail mode shows only a dot.
- [ ] **UX1-S5:** a screen reader label pass of the row actions and `fp-menu`.
- [ ] **UX1-S10:** the expanded "Mais opções" dialog scrolls inside only when the window is shorter than 700 px.
- [ ] **M8-S1:** resize the frameless window by every edge and corner, and close it with unsent changes (the send prompt shows).
- [ ] **M8-S4:** on a real Linux desktop (GNOME or KDE), the window manager's snapping and window menu with the frameless window. Everything else was checked in WSLg on 27/11/2026.
- [ ] **M6-S5:** a ledger with a password on Linux without a Secret Service: add from folder, send and receive ask for the password each time; protecting a ledger is not offered.

---

## M8: The app's own title bar

**Goal:** replace the native Windows title bar with one drawn by the app, in the Pomar look and
following the theme, without losing anything the native bar gives (drag, double-click to maximize,
Windows 11 Snap Layouts, resize edges, the system menu, a screen reader name for each control).

**Status:** drafted 27/11/2026 from the Ideas list (priority 1 set by the user on 26/11/2026);
S1 to S4 done 27/11/2026; the Linux window and two Windows window checks are in Open checks.

**What the pinned Wails (`v3.0.0-alpha2.117`) gives, checked in its source on 27/11/2026:**
- `Frameless: true` keeps the Windows shadow and rounded corners
  (`Windows.DisableFramelessWindowDecorations` stays false) and the resize edges.
- The runtime's CSS property `--wails-non-client-region: caption | minimize | maximize | close`
  marks drag and button areas. With `Windows.NonClientRegionSupport` and
  `Windows.WebView2CompositionHosting`, WebView2 answers them as real `HTCAPTION` / `HTMAXBUTTON`
  areas, so the Snap Layouts flyout opens over the custom maximize button.
- macOS: `Mac.TitleBar` (`MacTitleBarHidden*`) hides the title bar and keeps the traffic lights.
- Linux: frameless GTK windows lose the window manager's decorations; resize and drag rely on the
  runtime. Not checked yet.

**Decided with the user (27/11/2026):**
1. **What the bar holds:** the app mark ("FinancePlus" with its square mark) on the left; in the
   center of the window a discreet command box that opens the command bar (UX5), like VS Code's
   Command Center (thin `line` outline, no fill, centered icon and text, the shortcut in effect);
   window controls on the right. The ledger name stays in the sidebar and in the window title
   ("FinancePlus · <ledger>"). No command without an open ledger.
2. **Look:** 36 px, same `bg` as the page, no divider; thin SVG window glyphs (not a system font,
   so Linux draws them too), close in `negative` on hover. Studied with screenshots (variants with a
   left-aligned command, a floating pill and a Slack-like filled box were turned down).

3. **macOS** (decided 27/11/2026): keeps the native title bar; no Mac to test on.
4. **Linux** (decided 27/11/2026): our bar too, frameless; the Wails runtime drags
   (`--wails-draggable`) and resizes from the edges, the app handles the double-click. Checked by
   the user on a real Linux machine (Open checks).

**Stories:**

- [x] **M8-S1: Frameless window spike (Windows).** *Done 27/11/2026: works; results in
  `docs/decisions/frontend.md` (Window and title bar). Edge resize, the close prompt with unsent
  changes and Linux are in Open checks / S4.* Turn on `Frameless`, `NonClientRegionSupport`
  and `WebView2CompositionHosting` behind the current UI with a throwaway 36 px bar, and check in
  the real window: drag; double-click maximizes and restores; Snap Layouts over maximize; Win+arrow
  snapping; resize on all edges and corners; Alt+Space system menu; shadow and rounded corners;
  maximized window not clipped at the top; min size 960 × 600 kept; the close request still goes
  through the frontend (unsent changes prompt, `closeRetryWindow`); single instance still focuses
  the window; dialogs and the top layer (`fp-menu`, popovers) are not covered by the bar. Records
  in `docs/decisions/` what works, what does not and the options chosen. Builds a Linux binary and
  notes what frameless does there (feeds decision 4).
  *Done when:* the check list is filled in the decisions file; no product code kept if the spike
  fails (the milestone is then re-planned with the user).

- [x] **M8-S2: `TitleBar` component in the Pomar.** *Done 27/11/2026: approved by the user; the
  published Pomar view is updated once, at the end of M8.* The visual study for decisions 1 and 2
  (screenshots in both themes), then the component in `frontend/src/lib/components/` with the
  design system README, tokens only, shown in `DevComponents`, a Vitest browser test (control
  labels, maximize/restore label swap, focus order). Window actions come in as callback props; the
  component has no Wails import.
  *Done when:* approved by the user; `design-guard` passes without raising its baseline.

- [x] **M8-S3: The bar in the app (Windows).** *Done 27/11/2026: checked in the real window (drag,
  maximize/restore from the button and by double-click, Snap Layouts, the command, close); edge resize
  and the close prompt with unsent changes stay in Open checks.* The window goes frameless with the S1 options; the
  shell mounts `TitleBar` on every screen, including the ledger picker, the lock screen and the
  first run; the ledger name follows the open ledger; maximize/restore follows window events;
  i18n messages in PT-BR and English; the mock build draws the bar so E2E covers it (controls
  present and named). Docs: `technical-decisions.md` (window section) and changelog row.
  *Done when:* the S1 check list passes again in the real window, in both themes, and `task verify`
  is green.

- [x] **M8-S4: macOS and Linux per decisions 3 and 4.** *Done 27/11/2026: Linux frameless with our
  bar, macOS native. Checked in WSLg (Ubuntu 26.04, GTK4 + WebKitGTK 6.0): drag, double-click,
  minimize, maximize/restore with the icon swap, close, resize by edge and corner. WSLg needs software
  rendering (`WEBKIT_DISABLE_DMABUF_RENDERER=1 LIBGL_ALWAYS_SOFTWARE=1`) or the window never shows,
  and cannot bring back a minimized window on a second launch (Wayland), with or without our bar.
  Snapping on a real desktop is in Open checks.* Applies the chosen behavior per platform
  (build-time or runtime switch in `main.go`, the bar hiding its own controls where the OS draws
  them). Linux checked by the user on a real machine; macOS goes to *Open checks* if no machine is
  available.

**Out of scope:** a menu bar (File, Edit…), tabs in the title bar, a custom app icon (separate
idea), the dark theme pass.

---

## Technical tasks (not tied to a milestone)

Finished tasks are archived in [`backlog/technical-tasks-done.md`](backlog/technical-tasks-done.md).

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
  2. **Migration coverage (M; on hold).** 3 of 21 migrations have a data test (00010, 00019, schema v2);
     those are the only data rewrites today. Action: one table-driven test that builds a
     populated ledger at each old version (`MigrateUpTo`), opens it and runs `CheckIntegrity`.
     On hold (14/11/2026): the migrations will be squashed once the app reaches its first version
     for real use; the test is written against the squashed set.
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

- **T8: Update the README (requested 28/10/2026; to be detailed before it starts).** `README.md`
  (25 lines) still describes the project as it was at M1-S1: it only lists dev, build, test, vet
  and check, says "the first build generates the bindings", and points to the dev page
  `#/dev/componentes`. It says nothing about what the app does today (multiple ledgers, import,
  tags, sync, cards and recurrences), the e2e task, the privacy rules or the layout of the repo.
  Wanted: a README that a person opening the repository for the first time can use to understand
  and run the project. Scope for whoever picks it up:
  - **What it is:** a short description and the current feature list, taken from `docs/project.md`
    and the milestones actually done (M1 to M4 built; M5 outline), not from plans.
  - **Run it:** requirements and versions (Go, Node, Task, Wails v3 CLI, Playwright's bundled
    Chromium with `pnpm exec playwright install chromium`), and the commands of `AGENTS.md` and the
    `Taskfile.yml` as they are today (`task e2e`, `task design:tokens`, `wails3 build`), checked by
    running them, not copied.
  - **Where things are:** a short map of the repo (`internal/`, `services/`, `frontend/`, `docs/`,
    `testdata/`) and links to `AGENTS.md`, `docs/project.md`, `docs/technical-decisions.md`,
    `docs/backlog.md` and the design system.
  - **Privacy and data:** that real statements and ledger databases never go in the repo, where
    local samples live (`local/`), and that the app keeps its data outside any sync folder.
  - **Language:** English, like the rest of the documentation; the app itself is PT-BR.
  - **To decide when detailing:** whether to add screenshots (they must use synthetic data only),
    a license line (the repository may open later, see Ideas), and a status badge section once T1
    brings a CI.
  - **Keep it current:** the README is not a source of truth; it points to `docs/`. It only needs
    a change when the commands or requirements change.
  - **Out of scope:** application behavior, rewriting `docs/`, a contribution guide.

---

## Ideas (not committed)

Priority set by the user on 26/11/2026 (the rest stays unordered; one password per ledger became M6,
one-off forecast entries became M7, English UI translation shipped on 27/11/2026, and the app's
own title bar became M8): 1. other currencies, starting with USD.

- A second wave of component tests (follow-up of T12, archived): `BudgetProgress` states and the month
  control move to Vitest browser mode if they become components that take plain props.
- Envelope / zero-based budgets with rollover.
- Investments with securities, quantities and prices.
- Opening the source (license choice, contribution guide for importers).
- A rule or alias action that proposes the other account for recurring transfers between the
  user's own accounts in the import review (follow-up of M2-S10).
- Adjust the opening balance from the import review's balance warning: when the statement balance
  and the account balance differ, offer to set the opening balance so they match (follow-up of
  M2-S14; the dialog and `AccountService.SetOpeningBalance` already exist).
- Evaluate a warning when the user records a transfer (and possibly any entry) dated before the
  opening balance of one of the accounts involved: today nothing is said, and the entry counts only
  from its own date, so it can look inconsistent next to the account's balance. To decide: whether
  it is a blocking error or a dismissible warning, which flows it covers (quick entry, edit, import
  review, batch edit), and whether it offers to move the opening balance earlier (follow-up of
  M2-S14).
- Create accounts without leaving the import: from the target-account picker before the review
  (when no account of the right kind exists, or none fits) and from the own-account transfer picker
  on a review line (M2-S10). To decide: reuse the guided account-creation dialog with the kind
  preselected from the file (bank or card) and, if the source gives one, the external account
  identifier remembered for the new account; where the new account lands in the tree; and how the
  review keeps its state while the dialog is open (follow-up of M2-S4 and M2-S10).

- A custom app icon: design FinancePlus's own icon (taskbar, window, installer, shortcut) in place of
  the default Wails one, in the Pomar identity, with the sizes each platform needs.
- A dark theme pass over every screen (left out of the UX4 census, see `docs/ux4-findings.md`): capture each
  screen in the dark theme and turn what breaks a Pomar rule into stories.
- Study GnuCash's statement import (asked by the user on 13/11/2026): which formats it reads (OFX/QFX,
  QIF, CSV with column mapping, MT940/MT942, aqbanking sources), how it matches imported lines to
  existing transactions and accounts (Bayesian matching, duplicate detection), and list the features
  worth bringing here for wider compatibility, as candidate stories for the importers.
- Other currencies, starting with USD (asked by the user on 13/11/2026). Today money is BRL only. To
  decide: currency per account or per ledger, how transfers between currencies are recorded
  (exchange rate, the double-entry trading-account pattern), how reports and net worth convert, and
  formatting (`Intl.NumberFormat` with the currency).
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
