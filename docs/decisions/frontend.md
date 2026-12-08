# Technical decisions: Frontend

> Part of [`technical-decisions.md`](../technical-decisions.md) (index, stack and core data model).
> Changes get a row in [`changelog.md`](changelog.md).

## Frontend stack

- **Charts: LayerChart (on top of D3)** *(Decided)*. Svelte-native, highly customizable.
  Pinned to **`layerchart` 2.8.1** (exact), verified with Svelte 5 and Vite 8 in M5-S1; shared
  components live in `frontend/src/lib/charts/` (see the 28/10/2026 row of the [changelog](changelog.md)).
- **i18n: PT-BR (default) and English, all strings externalized** *(Updated 27/11/2026)*.
  Library: **Paraglide JS 2** *(Decided, M1-S1)*: compile-time, typed message functions,
  tree-shaken, works with Svelte 5 + Vite. Messages in `frontend/messages/pt-BR.json` and
  `frontend/messages/en.json` (snake_case keys; `i18n.test.ts` enforces matching keys and
  placeholders), compiled into `frontend/src/lib/paraglide/` (generated, git-ignored;
  `task check` and the Vite plugin regenerate it). The inlang message-format plugin is a
  pnpm dev dependency loaded from `node_modules`, so builds need no network. Strategy is
  `["globalVariable", "baseLocale"]` (no URL or cookie), with `overwriteGetLocale(() => locale.current)`
  in `lib/locale.svelte.ts` so switching languages in Settings or the Command Bar updates the UI
  reactively without reloading; `<html lang>` mirrors `locale.current`. Where the language is
  stored: *Language*, below.
  - The Go core never returns user-facing text: it returns **error codes + parameters**, and
    the frontend translates them.
  - Dates and amounts formatted with the browser `Intl` API for the active locale (`pt-BR` or
    `en`, `BRL`), through the helpers in `frontend/src/lib/format.ts` (amounts take integer
    centavos; minus is U+2212). `DateInput` and `search.ts` follow the active locale (`DD/MM/YYYY`
    and `1.234,56` in `pt-BR`; `MM/DD/YYYY` and `1,234.56` in `en`).
- **Design system: "FinancePlus Pomar"** *(Decided, 21/10/2026)*, created in Claude Design
  from `docs/design-brief.md` (https://claude.ai/artifact/VXSBayBiSHiHnGgRX6gCfJ). It is the **source of truth** for tokens, components and
  content rules (amounts, statuses, density, data viz). Summary:
  - Friendly and soft outside, dense inside; violet accent; light and dark themes with equal
    weight, selected by `data-theme` on `<html>` following the OS.
  - Font **Manrope** (OFL, variable 200 to 800), self-hosted, tabular figures (`tnum`, `lnum`)
    everywhere; system mono only for raw statement text and rules.
  - Icons **Lucide** (ISC), 2px stroke, `currentColor`. Use the Svelte 5 package
    (`@lucide/svelte`, confirmed at M1-S1; import single icons from `@lucide/svelte/icons/*`).
  - 8 categorical **tag color slots** (`tag-1` to `tag-8`, order validated for color blindness,
    never reordered) + `tag-none`; sequential (violet) and diverging (blue/orange) scales for
    charts, consumed by LayerChart.
  - UI vocabulary: "perfil" / "profile" (what code, schema and docs call a ledger), "O que eu tenho / O que eu devo" / "What I have / What I owe"
    (assets/liabilities), "Gastei / Recebi / Transferi / Comprei no cartão" / "Expense / Income / Transfer /
    Card purchase", "Saiu de / Foi para" / "From / To", "Favorecido" / "Payee". No accounting terms outside
    the advanced splits section.
- **No third-party component library** *(Decided)*. Components are our own Svelte 5 components
  built on the design system's semantic markup and `fp-*` classes (`components/bundle.css`),
  with props as described in each component README. Component READMEs describe "events"; in
  Svelte 5 these become **callback props** (`onsave`, `onsaveandnew`), never
  `createEventDispatcher`.
- **Consuming the design system** *(Decided, M1-S1)*: a snapshot is vendored in
  `frontend/src/lib/design/` (`tokens.json`, generated `tokens.css`, `bundle.css`, Manrope
  `woff2` + `OFL.txt`). `tokens.css` is generated from `tokens.json` by a small script
  (`task design:tokens`), so the JSON stays the single input. Updates come from the Design
  System artifact (or `/design-sync` in Claude Code) and are applied as a deliberate change,
  recorded in the [changelog](changelog.md). Besides CSS variables, the generator emits the `text-*` type
  classes from `tokens.json`. Our own additions (sidebar rail, dialog positioning, toast host)
  live in each component's scoped `<style>`, never in `bundle.css`.
- **Design system source in the repo** *(Decided 14/11/2026)*: the Pomar's files (`README.md`, the
  component READMEs and previews, the content rules, `bundle.css`, `tokens.json`, fonts,
  `design-system.json`) live in `docs/design-system/`, the source every agent reads and edits, not only
  Claude Code. The artifact is a published view: it is updated from that folder (each file published at
  `project/<path>`) once a change is approved, never edited on its own. `frontend/src/lib/design/` keeps the
  copy the app imports; `src/lib/pomar-copy.test.ts` fails if its `bundle.css` or `tokens.json` differs
  from `docs/design-system/`. It is written in English, like the rest of the repository; interface wording,
  screen names and example labels are quoted in PT-BR as the app shows them.
- **Frontend tooling** *(Decided, M1-S1)*: Vite with a hash router (a desktop webview has no
  server to resolve paths); shared state in rune-based classes in `*.svelte.ts` modules;
  **Vitest** for pure-TS unit tests (formatters, key matching), with its own
  `vitest.config.ts` because the Wails Vite plugin needs generated bindings; `@types/node`
  for the Vite config and generated Paraglide code. `@wailsio/runtime` is pinned to an exact
  version, not `latest`. `frontend/bindings/` is generated and git-ignored.
- **Window size** *(Decided 13/11/2026, UX4)*: the window floor is 960 × 600 px (`MinWidth`/`MinHeight` in
  `main.go`), so no screen is designed or tested below 960 px wide; the narrowest real case is 960 px with the
  sidebar open. Media queries below 960 px never fire in the app and are not used; a component that must adapt
  to a narrow area reacts to its own space (`@container`). Narrower windows (half of a small laptop screen)
  are out of scope until decided otherwise.
- **Screens compose, components style** *(Decided 12/11/2026, UX2-S5; extended 13/11/2026, UX4-S1)*: a screen
  builds no Pomar element by hand and owns as little CSS as possible; the styling lives in `lib/components`.
  `frontend/src/lib/design-guard.test.ts` enforces it: no hand-built `fp-amount`, `fp-badge`, `fp-acc`,
  `fp-scrim` or `fp-dialog` in screens (short allowlist); per file, the `<style>` lines of a screen, the
  re-declarations of the shared
  layout names (`.screen`, `.list`, `.center`, `.head`, `.actions`, `.form`) and the declarations of color,
  background, font size and weight, radius, gap, padding and margin that are not a token, 0 or a keyword may
  only go down from `design-guard.baseline.json` (a new file gets 30 style lines and none of the others;
  typography comes from the `text-*` classes); every `fp-*` class in markup is defined in a stylesheet
  *(03/12/2026)*; and every component is shown in `DevComponents`
  (`#/dev/componentes`), except a short list that only shrinks. The baseline is rewritten with
  `GUARD_WRITE=1` only after lowering it on purpose.
- **Fields, dates, switches and filters** *(Decided 13/11/2026, UX4-S4)*: a field is label, one control and a
  hint or error (`Field`), every control one `size-control` high with `radius-md`. Dates use `DateInput`
  (dd/mm/aaaa, short forms, arrow keys, calendar), never the browser's date input; a typed date is not clamped
  to `min`/`max`, so a screen can report a reversed range. An option that applies at once is a `Switch`; a
  checkbox selects items or sits in a form with Salvar. Only `Select` writes a `<select>` *(03/12/2026)*: closed,
  it takes the app's look and a chevron on every system, and the open list stays the system's (the Pomar's
  searchable combobox is not built); a hand-built `<details>` panel is a `Popover` (both held by the design
  guard). Filters above a list use `FilterBar`: the frequent ones
  in the row, the rest in a "Filtros" panel whose active filters show as pills with ×, and "Limpar filtros".
  A few short options are a `Segment` as wide as its buttons; many options that each need a word, an
  `OptionGrid`.
- **Page head** *(Decided 13/11/2026, UX4-S5)*: every screen starts with `PageHead`: the title at the left on
  one line, a back link above it on inner screens ("← Contas"), and at the right the secondary actions and the
  primary action, wrapping right aligned. A
  page or tab explanation is a `HelpTip` next to the title, never an intro paragraph. On an empty screen the
  primary action is only in the EmptyState. View options sit in an "Exibir" popover. A tab of a tabbed screen
  hands its primary action and help to the screen's head through `usePageSlot`.
- **Rows and tables** *(Decided 13/11/2026, UX4-S6)*: a row shows one action plus "⋯" (`RowActions`, with
  `reveal` inside an `fp-tr` table row or a card row that holds it directly, as in the ledger picker), on hover and focus. A work screen keeps its list in one card, groups
  as headings inside it. Tables use the Pomar column widths and one line per row; a row adapts to its own
  width with a container query, dropping the least needed column. Every table header is an edge-to-edge band
  in `line`, one control high (`fp-table-card`, `fp-htable` in the Pomar bundle), with no lines under it or
  between rows; a table that scrolls inside its card keeps the header out of the scroll area and uses a thin
  inset scrollbar (`fp-table-head`, `fp-table-scroll`) (decided 14/11/2026). A table that does not scroll puts
  its head row straight in the table, without `fp-table-head` (which reserves the scrollbar gutter).
  A column never sits empty waiting for hover: a forecast row shows its state column at rest (the dashed clock,
  which realizes it, where a posted row has its reconcile circle) and "Definir valor" as a link in the amount
  cell; the pencil and "⋯" (`ForecastActions compact`) show on hover like any other row. No primary button
  inside a row. The register's forecasts are a collapsible "Previstos" group of its table (a compact `Segment` in its header picks, only while the group is open,
  Próximo mês, 3 meses, 6 meses or Tudo, counted from today, overdue always shown, kept for the session only;
  T4, 14/11/2026) above a "Lançamentos" group; Planejar's three tabs (Contas fixas, Orçamento, Sugestões)
  use the same table card, with the tab's action in the page head. Orçamento only sets limits: tracking is in
  Relatórios › Gastos, reached from each row ("Ver gastos") and the month bar (decided 14/11/2026, UX4-S10).
- **Cards, sections and screen layout** *(Decided 14/11/2026, UX4-S8)*: a card has one of two paddings
  (`wide` 20 px, `work` 12 px) or none (a table card), never its own; a titled block is a `Section`. A screen
  is an `fp-screen` column with one gap; stacks, action rows and plain lists use `fp-stack`, `fp-actions` and
  `fp-plain` from the Pomar bundle instead of local CSS. "Nothing here" inside a section is a compact
  EmptyState. The block EmptyState centers itself horizontally in whatever holds it, so no screen wraps it or
  adds CSS for that; a card holding only one uses `Card center` *(03/12/2026)*.
- **Card grid** *(Decided 28/11/2026; replaces the one fixed 420 px height of the Início cards)*: cards laid
  side by side go in `CardGrid` (`.fp-cardgrid` in the Pomar bundle), which owns their width and height; a card
  sets neither. Two columns from 656 px of room, else one; an unpaired last card takes the whole row. A row is
  as tall as its tallest content, up to 420 px, with the scroll in `.fp-card-body` and the link in
  `.fp-card-foot`; a `LineChart` with `fill` grows into the room left. `CardGrid.browser.test.ts` guards the
  rule and `e2e/home-dashboard.spec.ts` that the Início cards follow it.
- **Buttons and links** *(Decided 14/11/2026, UX4-S7)*: buttons are `md` except inside a card head, a row, a
  filter bar or a popover (`sm`) and the main action of a creation dialog (`lg`). A link inside text is a
  `TextLink` (`action` or `name`), never the browser's default link; going back is a `BackLink`. Rare actions of
  a page head go to a "⋯" menu after the primary action.
- **Dialogs** *(Decided 14/11/2026, UX4-S9)*: every dismissible dialog has `×` (`aria-label="Fechar"`, `Esc`) in
  the head and `Cancelar` (`quiet`) to the left of the right-aligned action in `.fp-dialog-actions`; `Esc`, `×` and
  `Cancelar` run the same `beforeCancel` path (and `oncancel`). A dialog that only shows something has no footer
  (`×` and `Esc` close it); one that offers other actions but has nothing pending closes with `Fechar`, never
  `Cancelar`. Creation dialogs may add a note at the left of the footer
  (`margin-right: auto`). Transaction details use "Saiu de / Foi para" in view mode (splits and totals) and show
  "Débito / Crédito" only while editing splits. *(27/11/2026)* `Dialog` renders its scrim at the end of
  `<body>` (`$lib/portal`), with the `fp` base class, wherever it is declared: a dialog opened from a table row
  (row actions, forecast actions) otherwise inherited the cell's `white-space: nowrap`, the forecast color and
  a dimmed opacity, and long titles scrolled sideways. `.fp-dialog` also sets its own color, alignment and
  wrapping in the Pomar. `Dialog.browser.test.ts` opens one from a forecast row and fails if any of it leaks.
- **Command bar** *(Decided 14/11/2026, UX5-S1)*: one `CommandPalette` for commands and search, hosted by
  `screens/CommandBarHost.svelte` and driven by `lib/commandBar.svelte.ts`. Ctrl+K opens it empty
  (command mode, the default); "/" opens it with `/` typed (search mode); typing or deleting the `/` switches
  mode. Its
  commands are every registered shortcut (`Shortcut.id`; `bar: false` leaves out the keys that open the bar)
  plus `commandBar.register` entries without a key; a shortcut with `checked` is a toggled setting and lists
  under Configurações with Ligado/Desligado, a choice with `current` shows "Atual". Matching and order live
  in `lib/commands.ts` (every typed word starts a word of the label or keywords, accent-insensitive; groups
  Ações, Telas, Configurações). Each mode's last eight picks are the livro preference `command_bar.recent`.
  Ctrl+K does nothing while another modal dialog is open. A shortcut may carry `when` (Ctrl+F, focus the
  text filter, exists only while a register or Todos os lançamentos shows an `input[data-filter-text]`):
  while it is false the shortcut does not run and the command is not in the bar. The webview's own find
  bar never opens: WebView2 runs with browser accelerator keys off (Wails sets
  `AreBrowserAcceleratorKeysEnabled` to false), and `App.svelte` also cancels Ctrl+F on every screen.
- **Screens reload after any write** *(Decided 14/11/2026)*: every committed write runs `db.Write`,
  whose hook (`db.OnWrite`, set by the shell) emits `financeplus:ledger-changed`; `lib/ledgerActivity.svelte.ts`
  counts them in `ledgerActivity.changes` (events within 75 ms of each other become one change, at most 500 ms late) and
  screens and badges read it in the effect that loads them. No code that writes announces it (the old
  `quickEntry.saved` is gone). Preferences and the ledger's name write with
  `db.WriteQuietly` and announce nothing. A reload after a write keeps the rows on screen until the
  fresh ones arrive (the register swaps its pages in). The mocks dispatch `mock:ledger-changed` after
  each call that writes to the open ledger (by function name, `src/mocks/services.ts`; a write that
  changes nothing calls `unchanged()` and announces nothing, like Go). Go emits around the commit,
  before or racing the call's answer; the mocks announce after it, so E2E cannot catch that race. Ledger-wide figures in
  `App.svelte` use `keepFresh` (screen change, write, window focus). Background calls whose failure the
  screen does not show end in `.catch(logFailure)`, never an empty catch.
- **Shortcut keys are the user's** *(Decided 14/11/2026, UX5-S3)*: `Shortcut.keys` is the default; the
  registry (`shortcuts.list`) applies the livro preference `shortcuts` (`lib/shortcutKeys.ts`) and every
  place that shows a key reads the one in force (`shortcuts.hint(id)` for button hints, the shortcuts
  dialog, the command bar). `fixed` keeps **?** unchangeable. Configurações records a key with
  `ShortcutEditor` (`specFromEvent`: Shift kept for letters and named keys, modifiers alone, Esc, Tab,
  Enter, Space and Backspace refused) and pauses the shortcuts meanwhile (`shortcuts.paused`). A key in use
  asks before "Trocar" leaves the other shortcut without a key. Shift+letter runs a `shift+` shortcut
  before a bare one. Screens that own a creation dialog pick up a
  request from `createRequest` (Nova conta, Nova tag); the sync screen picks up `syncStatus.requested`
  (send or receive), which replaced the ledger menu's `sendRequested`. Search mode (UX5-S2) matches
  accounts, tags (by path) and payees in the frontend (`lib/search.ts`, five per group plus "Ver todos") and
  entries in Go (`RegisterService.All` with `text`, now also over the payee name, and `amount`, the amount
  moved; text or amount keeps a row), loaded by `lib/barSearch.svelte.ts`. Search ids carry their kind
  (`account:3`, `tag:5`, `payee:2`); entries are not kept as recents. An entry opens
  `#/contas/<id>?de=D&ate=D&lancamento=<tx>`, which selects and focuses that row; `#/lancamentos?texto=`
  starts the list with a text filter.
- **Component tests: Vitest browser mode** *(Decided 12/11/2026, T10; narrow scope)*: two new
  devDependencies, both pinned to the exact version of `vitest` (`5.0.5`, so the three always move
  together): **`@vitest/browser-playwright`** (the provider that runs the tests in Playwright's
  bundled Chromium, headless, no `channel`; it reuses the Chromium that `@playwright/test` already
  installs, so no new browser download) and **`vitest-browser-svelte`** (mounts a Svelte 5 component
  with runes in the page; `render`, `page` locators and retrying `expect.element`). Justification: a
  design-system component that depends on focus, the top layer or computed CSS (menu, dialog, row
  actions, money field) cannot be checked in Node, and an E2E test for it pays the page load and ledger
  setup of the whole app. One `frontend/vitest.config.ts` holds two projects: `unit` (Node,
  `src/**/*.test.ts`) and `components` (browser, `src/**/*.browser.test.ts`, with the Svelte and
  Paraglide plugins and the design CSS loaded by `src/test/browser-setup.ts`). A composition that needs
  Svelte snippets lives in `src/test/*.svelte` as a harness. `pnpm test` / `task test` run both.
- **Go data layer** *(Decided, M1-S2)*: `pressly/goose/v3` and `modernc.org/sqlite`. Migrations
  go forward only (`Down` is a no-op: a ledger holds real data). `db.Open` refuses a file
  whose schema is newer than the app (`schema_too_new`) or from a development build
  (`pre_release_ledger`) before touching it; `db.Create` makes
  a new file with a UUID `ledger_id` and name; `db.Inspect` reads identity read-only.
  `bookkeeping.PostTransaction` is the single write path for transactions;
  `bookkeeping.CheckIntegrity` returns the issues found. The schema is described in
  [`technical-decisions.md`](../technical-decisions.md) (core data model).
- **Mock bindings for browser runs** *(M1-S3)*: the frontend imports the Wails services through the
  `$bindings` alias. `VITE_MOCK_BINDINGS=1` points it at `frontend/src/mocks/services.ts`
  (in-memory, same `{code, params}` errors), so the UI runs in a plain browser. M1-S5 builds the
  Playwright harness on top of it.
- **Linting and formatting** *(Decided 16/11/2026, T1)*: `frontend/eslint.config.js` (ESLint 10,
  `@eslint/js`, `typescript-eslint`, `eslint-plugin-svelte`, `globals`) and `frontend/.prettierrc` (Prettier 3
  with `prettier-plugin-svelte`, `printWidth: 120`, `endOfLine: "auto"`) are devDependencies in
  `frontend/package.json` (`pnpm --dir frontend run lint` and `format:check`, part of `task lint`).
- **Go module name** is `financeplus` (private for now; rename if the repository is published).
- **Settings by owner** *(Decided 07/12/2026, M13-S1)*: Configurações has the tabs "Este perfil"
  (what is stored in the ledger, its sync and backups) and "Este computador" (`?aba=computador`; what
  belongs to the machine and "Sobre"). A new setting goes in the tab of where it is stored. The start
  screen shows the computer's tab alone.
- **Language** *(Decided 07/12/2026, M13-S2)*: the computer's, in `settings.json`
  (`ComputerService`), copied to webview storage for the first paint. A profile may override it
  (ledger preference `locale_override`: `off` or a language), never on the start screen. The old
  `locale` preference is only read, once, to set the override when it differs from the computer's.
- **Text size** *(Decided 07/12/2026, M13-S3)*: per computer, 100, 110 (default) or 120% on the root
  font size. Only text scales: font sizes and line heights are written in rem (px / 16), spacing,
  radii and control sizes stay in px. A new font size is never written in px.
- **Profile color and icon** *(Decided 07/12/2026, M13-S5)*: one of 6 colors and 12 Lucide icons,
  stored in the ledger (`look.color`, `look.icon`; "" is the default) and copied to `ledgers.json`
  on create, open, add from a sync folder, receive and restore. They show only on `ProfileAvatar`.

## Window and title bar

- **Files dragged onto the window** *(Fixed 04/12/2026; Linux 07/12/2026)*: who receives the file
  depends on the system.
  - **Windows and macOS:** the app reads it in the page, so `EnableFileDrop` stays off; with it off
    the Wails runtime, listening on `<html>`, marks every file drag as not droppable. A place that
    takes a file accepts it with `acceptFiles` (`lib/fileDrag.ts`) from a window listener, or stops
    the `dragover` before `<html>`; elsewhere the blocked cursor stays.
  - **Linux:** WebKitGTK reports a file drag as `text/uri-list` without the file or its path, and
    opens the file in place of the app if the page leaves the drop alone. `EnableFileDrop` is on:
    the shell reads the file (`services.ReadDropped`, same size limit as the picker, deliberately not
    a bound method) and sends it as `financeplus:file-dropped` (`lib/nativeDrop.ts`). The page still
    sees the drag pass, for the hints, but no `drop`, and its `dragleave` has no `relatedTarget`: a
    hint closes only when no `dragover` follows (`leaveWatch`). `<body data-file-drop-target>` is what makes
    the runtime report the drop.
  - Dispatched `drop` events do not show any of this: `e2e/import-drag.spec.ts` drags through the
    browser, and on Linux the real check is a drag from the file manager.
- **Resizing beside a scrollbar** *(Fixed 04/12/2026)*: the runtime resizes from mouse events at the
  window edges and moves its zone inward only for a scrollbar of the document; the app's page scrolls
  in `<main>`, whose scrollbar took the press. `TitleBar` renders `.fp-window-edge`, a 5px strip over
  the right edge below the bar, 15 × 15px at the bottom-right corner, while the window is not maximized, and passes the wheel on to `<main>`; it starts no text selection, since
  the runtime lets the press through to the page. `e2e/window-resize.spec.ts` runs
  the runtime's own resize code with the scrollbar drawn.
- **Frameless window with the app's own title bar (Windows)** *(Spike 27/11/2026, M8-S1; adopted in
  M8-S3)*. Checked on Wails `v3.0.0-alpha2.117` with a throwaway bar in the real window. Options:
  `Frameless: true`, `Windows.NonClientRegionSupport: true` and `Windows.WebView2CompositionHosting:
  true`; `DisableFramelessWindowDecorations` stays false (shadow and rounded corners kept).
  - **Regions** come from CSS: `--wails-non-client-region: caption` on the drag area and `minimize`,
    `maximize`, `close` on the three buttons. Windows then hit-tests them natively: drag, double-click
    to maximize and restore, the Alt+Space system menu, Win+arrow snapping, the Windows 11 Snap
    Layouts flyout over the maximize button and the system tooltips ("Minimizar"…) all work. Dragging
    still works while a modal dialog covers the bar, as with the native frame.
  - **Button clicks are the app's job:** Wails forwards a click on a button region to the page, so
    each button needs an `onclick` calling `Window.Minimise()`, `Window.ToggleMaximise()` or
    `Window.Close()` from `@wailsio/runtime`. Without composition hosting the button regions do
    nothing natively (no Snap Layouts); the caption still drags.
  - **Close** through the bar's button goes through the same `WindowClosing` hook as the native one
    (the frontend is asked first, `closeRetryWindow`).
  - Maximized, the bar is not clipped at the top; dialogs and popovers in the top layer cover it;
    single instance still brings the window back from minimized.
  - **Not checked by the spike:** resizing by the edges and corners (the automation could not grab the
    invisible border), the unsent-changes prompt on close (the test ledger had nothing to send), and
    Linux (no binary built). Linux and macOS are decided in M8-S4.
- **`TitleBar` component** *(Decided 27/11/2026, M8-S2)*: three grid columns (mark, command centered in
  the window, controls) so the command never depends on the sidebar width; the drag area is split into
  `.fp-titlebar-brand` and `.fp-titlebar-drag` around the command because Windows reads the regions as
  rectangles (a browser test checks the caption never overlaps the command). Window glyphs are inline
  SVG, not Segoe Fluent Icons, so they render on every OS. The component has no Wails import: the shell
  passes the window actions as callbacks. Look and rules in the Pomar (`components/TitleBar`).
- **The bar in the app** *(Decided 27/11/2026, M8-S3)*: `main.go` makes the window frameless only on
  Windows (`runtime.GOOS`), with `NonClientRegionSupport` and `WebView2CompositionHosting`; macOS and
  Linux keep their frame until M8-S4. `lib/appWindow.svelte.ts` holds the window side: whether the bar
  is drawn (`custom`, from the WebView2 user agent, because the runtime's `System.IsWindows()` reads an
  environment that arrives after the first render), the maximized state (from the window's
  maximise/unmaximise/restore events), the three actions and the window title ("FinancePlus · <ledger>",
  "FinancePlus" on the picker). `App.svelte` puts `TitleBar` above everything, picker included, and sets
  `--titlebar-height` so a screen sized to the window (the register) subtracts it. The mock build always
  draws the bar (minimize and close do nothing, maximize flips the state), so E2E covers it.
- **Per platform** *(Decided 27/11/2026, M8-S4)*: Windows and Linux are frameless with the app's bar;
  macOS keeps its native title bar (no Mac to test on), so `appWindow.custom` is false there. Linux has
  no native caption regions: `.fp-titlebar-brand` and `.fp-titlebar-drag` also carry
  `--wails-draggable: drag` (the runtime starts the drag and resizes frameless windows from the
  edges), and `appWindow` maximizes on a double-click there; Windows does both natively, so the
  double-click handler is not installed on Windows (it would toggle twice). Linux emits no maximise
  events, so `appWindow` also re-reads the maximized state on every `resize`.
  On GNOME 50 / Wayland (03/12/2026): the window manager snaps the frameless window to a side only
  when half the screen holds the 960 px minimum; its window menu opens with Alt+Space, not with a
  right click on the bar; and a second launch does not raise or unminimize the window (Wayland keeps
  focus where it is), GNOME only notifies.
- **No composition hosting** *(Changed 28/11/2026)*: with `Windows.WebView2CompositionHosting` on, the
  window drew nothing at all on the laptop's own display (it had worked on an external monitor), so it is
  off and only `NonClientRegionSupport` stays. The drag areas also carry the standard `app-region: drag`,
  which WebView2 then treats as the caption: drag, double-click to maximize and restore, Win+arrow
  snapping and the Alt+Space menu work; the three buttons work through their `onclick`. What is lost is
  the Snap Layouts flyout when hovering the bar's maximize button (Win+Z still opens it).
