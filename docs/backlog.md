# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M12 and UX1 to UX5 are archived in [`backlog/`](backlog/) (one file each); M13 is the
> current milestone.
> Last updated: 08/12/2026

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
- [M11: First release: branches, versions and a release pipeline](backlog/M11-first-release.md): stories M11-S1 to M11-S6. `v0.1.0` published on 03/12/2026.
- [M12: Installer and update path](backlog/M12-installer-update.md): stories M12-S1 to M12-S5 (S4 dropped). Published up to `v0.3.0` on 08/12/2026; the missing WebView2 case (S2), the migration criterion (S5) and the checks in *Open checks* are still open.

---

## Current milestone

**Published (08/12/2026):** [`v0.3.0`](https://github.com/Lukff/financeplus/releases/tag/v0.3.0),
tag on `ade70db`, carries M13 (S1 to S5), M14 (S1) and M15 (S1 to S3). Release notes written by
Claude and approved by the user. The published executables were not downloaded or tried, and the
Linux limits repeated in the notes were not checked again.

### M13: Profiles and the computer's settings

**Goal:** each ledger is presented as a person's **profile**, chosen on the start screen by its color
and icon, and what belongs to the computer (language, text size, update check) is set apart from what
belongs to the profile.

**Status:** detailed 07/12/2026 from the next wave of *Ideas*; S1 to S5 built.

**Decisions (07/12/2026, by the user):**
- The interface says **"perfil"** where it said "livro". Code, schema, files and these documents
  keep "ledger".
- A profile has a name, an accent **color** and an **icon**. They are stored in the ledger, so they
  travel with sync, and copied to the computer's registry (`ledgers.json`), which the start screen
  reads without the password. The color and the icon are therefore readable without it, like the name.
- **Text size** belongs to the computer: three steps, with a default a little larger than today's.
- **Configurações has two tabs**, "Este perfil" and "Este computador"; the second also opens from
  the start screen.
- **Language** (asked 04/12/2026) belongs to the computer and is chosen on the start screen; a
  profile may override it, off by default, and the override never applies on the start screen.

**Suggested order:** S1 to S5; S2 and S3 fill the tab S1 creates.

#### M13-S1: "Este perfil" and "Este computador"

**As** a person using FinancePlus, **I want** to see which settings are of this computer and which
are of my profile, **so that** I know what a change affects.

**Acceptance criteria**
- [x] Configurações has the two tabs; every setting that exists today is in exactly one: the theme,
      width, shortcuts and the other ledger preferences in "Este perfil"; the update check and "Sobre
      o FinancePlus" in "Este computador".
- [x] The start screen opens "Este computador" with no profile open.
- [x] The tabs follow the Pomar (a component if one is missing) and fit 960 x 600.
- [x] Links and commands that led to a setting open the right tab.

**As built (07/12/2026):** `PageTabs` in `Settings.svelte` (`?aba=computador`); language, sync,
shortcuts, rates and backups stay in "Este perfil" (language moves in S2). The start screen has a
button under the list that shows the same computer settings with a way back. Seen on the mock build
at 960 x 600; not tried in the real window.

**Dependencies:** none.

#### M13-S2: Language of the computer

**Acceptance criteria**
- [x] The language is chosen in "Este computador" and from the start screen, and saved in the
      computer's `settings.json`.
- [x] "Este perfil" has an option, off by default, to use another language in that profile; it
      applies only while the profile is open.
- [x] Existing ledgers (decided 07/12/2026): a computer with no choice yet starts with the language
      last applied on it; a ledger whose saved language differs from the computer's keeps it, with
      the override on; one with the same language follows the computer.
- [x] Tests for the resolution (computer, override, start screen); *Technical decisions* updated.

**As built (07/12/2026):** `ComputerService` and `settings.json` hold the computer's language; the
ledger preference `locale_override` holds the profile's. A ledger with an older saved language gets
the override written on its first opening, so it then shows changes to send. Seen on the mock build;
not tried in the real window.

**Dependencies:** S1.

#### M13-S3: Text size

**Acceptance criteria**
- [x] "Este computador" offers three sizes; the choice applies at once, also on the start screen.
- [x] The values of the steps and the new default are agreed with the user from screenshots, then
      become type tokens of the Pomar.
- [x] Whether spacing and controls grow with the text is decided in the same round.
- [x] Every screen and dialog is checked at the largest step in 960 x 600 (dialogs also at
      1024 x 500, only the body scrolling).

**As built (07/12/2026):** decided by the user from screenshots: 100, 110 (default) and 120%,
text only. Font sizes and line heights are in rem and `ComputerService` keeps the choice. The
sidebar and a column of the import review were adjusted. The user reviewed the largest
size in the real window with a synthetic ledger and found it right (07/12/2026).

**Dependencies:** S1. Goes with the open decision on UX1-S10 (*Open checks*).

#### M13-S4: "Livro" becomes "perfil"

**Acceptance criteria**
- [x] No message in either language calls it a livro or a ledger (the English word is "profile");
      the installer and uninstaller texts and the README included.
- [x] The vocabulary of the Pomar and of `AGENTS.md` says "perfil".

**Dependencies:** none.

#### M13-S5: Choose a profile by its color and icon

**Acceptance criteria**
- [x] The start screen shows the profiles as cards with name, icon and color, usable by keyboard.
- [x] Color and icon are picked when creating a profile and changed in "Este perfil"; existing
      ledgers get a default.
- [x] The colors are a short fixed set that keeps contrast in both themes; set, icons (Lucide) and
      where the accent shows inside the app are agreed from screenshots before the Pomar changes.
- [x] Both travel with sync; receiving a file or adding a profile from a sync folder updates the
      registry copy.
- [x] A ledger with a password shows its color and icon without it.
- [x] Tests: validation, the registry copy and its update on sync.

**Dependencies:** S4.

**Out of scope:** pictures as avatars; more than one profile open; the other items of *Ideas*.

---

## Next milestone

### M14: Shared spending in the bars

**Goal:** the user sees how much of one spending bar is also in another, instead of reading them as
separate spending.

**Status:** detailed 07/12/2026 from the next wave of *Ideas*; S1 built on 08/12/2026.

**Decision (07/12/2026, by the user):** keep the ranked list and highlight, in the other bars, the
part shared with one chosen bar (chosen from three mockups over positioned bars and one strip per
tree).

#### M14-S1: Highlight what a bar shares with the others

**Acceptance criteria**
- [x] In "Relatórios › Gastos", choosing a bar paints, in every other bar, the part that is the same
      spending, and says the amount ("R$ X de R$ Y"); the rest of each bar is dimmed.
- [x] Applies where the overlap notice shows today (two or more trees); inside one tree the bars never
      share.
- [x] A bar is chosen by hover and by keyboard focus, so the click keeps opening the tag.
- [x] The amounts come from the core, with the report's filters, and a split counts once in each.
- [x] Limits on the rows stay readable while a bar is highlighted.
- [x] Tests: Go for the shared amounts (refunds, forecasts, hidden trees), the component state, E2E.

**Out of scope:** the Início card, the monthly columns and more than two tags at once (that stays in
"Comparar").

### M15: Review an import in groups

**Goal:** a long statement is reviewed with fewer decisions, taking the lines of one payee together.

**Status:** detailed 08/12/2026 from the next wave of *Ideas*, after a throwaway prototype (not in
the repository); S1 built on 08/12/2026.

**Decisions (08/12/2026, by the user):**
- Groups, chosen over one card per line and over a queue driven by a command field.
- The groups are a second view of the **import review**, beside the table, which stays. *A revisar*
  does not change.
- A line goes to the first that fits: already imported; possible duplicate; card payment already
  recorded; transfer (one group per other account); its payee, or its cleaned bank description without one.
- Payees with a single line share a last group, "Avulsos", decided one card at a time.
- Already imported lines ask nothing: a closed notice that can be opened.
- Tags are searched and created in the group, with the app's tag picker.

**Suggested order:** S1 to S3.

#### M15-S1: Accept a group of lines as proposed

**As** a person importing a statement, **I want** to take the lines of one payee together, **so
that** I do not confirm the same suggestion line by line.

**Acceptance criteria**
- [x] The review step switches between "Tabela" and "Grupos" without losing any decision; both views
      import the same result.
- [x] The groups follow the order above; a group that mixes payees shows each line's own.
- [x] Each line shows what it will become; Enter accepts every checked line as proposed and moves to
      the next group with lines to decide.
- [x] Lines that differ from the group's majority, or have no suggestion, are highlighted.
- [x] A line can be left out of the group and stays to decide.
- [x] Undo brings back the last group decision at once; progress shows lines decided and left.
- [x] Everything works by mouse and by keyboard; at 960 x 600 the actions and the tags are visible
      without scrolling the page.
- [x] The view is its own components (in the catalog and the Pomar); `ImportFlow.svelte` does not
      grow.
- [x] Tests for the grouping rules and E2E for accepting a group, leaving a line out and undo.

**As built (08/12/2026):** `ImportGroups.svelte` over `lib/importGroups.ts`, shown by
`ReviewGroups`. Accepting marks the lines reviewed and adds the offered (low) tag suggestion; it
does not change what the final button imports otherwise. A line changed afterwards asks to be reviewed again. What was reviewed is forgotten with the
plan. In the groups the summary card is hidden, except the missing amounts warning. Transfer,
forecast and installment offers are still decided in the table.

#### M15-S2: Choose for the whole group

**Acceptance criteria**
- [x] A tag, payee, other account or "não importar" chosen in the group applies to the checked lines,
      and the confirm button says it is the user's choice, not the proposals.
- [x] A chosen tag replaces only the line's tag of the same tree; tags of other trees stay.
- [x] A key opens the tag search, where an existing tag is chosen or a new one created; number keys
      pick the group's most likely tags.
- [x] Dropping the choice returns to the proposals.
- [x] Tests for how a choice combines with each line, and E2E.

**As built (08/12/2026):** `ReviewChoices` above the group's rows; the rows show the result before
it is applied. Keys: G tags, F payee, T other account, X "não importar", 1 to 5 the likely tags,
Esc drops the choice. A line made a transfer takes no tags. Changing group drops a choice that was
not applied.

**Dependencies:** S1.

#### M15-S3: Lines on their own

**Acceptance criteria**
- [x] "Avulsos" shows one line at a time, with every decision the table offers for it, and advances
      after each.

**As built (08/12/2026):** the group shows the line's own table row, so it offers the same decisions;
"Aceitar e ver a próxima" (Enter) goes on, ↑ ↓ look at another. The groups do not rearrange while
"Avulsos" is open, so a line changed there stays until accepted or left.

**Dependencies:** S2.

**Out of scope:** *A revisar*; swipe or drag gestures; grouping by anything other than the rules above.

---

## Open checks

Built but not verified yet, one line each. Tick and remove a line once it is checked; a story keeps its
own unchecked boxes too.

- [ ] **M15 (S1 to S3):** the groups view with a screen reader, and with a real statement (whether the
  groups it forms are useful). S1 to S3 seen in the real window with a synthetic file on 08/12/2026,
  down to the minimum size.
- [ ] **M14-S1:** the highlight heard with a screen reader (seen in the real window, dark theme and rows with a limit, on 08/12/2026).
- [ ] **M13-S5:** color and icon in the real window, and carried to a second computer through a sync folder.
- [ ] **M12-S2:** a missing WebView2 runtime handled by the installer (left untested by the user's
  choice, 04/12/2026).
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

The priorities recorded on 30/11/2026 became M11 and M12. **Next wave** (set by the user on
07/12/2026): its first part is M13; then overlapping spending bars (M14) and another layout for
reviewing imports (M15).

The ideas below are unordered.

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
