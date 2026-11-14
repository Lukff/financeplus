# Backlog

> Stories grouped by milestone (see `docs/project.md` for scope and `docs/technical-decisions.md`
> for technology choices; do not silently contradict them).
> Stories are **small vertical slices**: each one delivers something usable end to end
> (schema + core + UI), sized for 1 to 3 work sessions.
> M1 to M5, UX1 and UX2 are archived in [`backlog/`](backlog/) (one file each).
> UX3 (spending and budgets together, 12/11/2026): 5 stories, one spending row with or without a limit.
> UX4 (layout consistency review, 13/11/2026): freeze the layout debt in a test guard, measure it, one
> pattern per element family, then migrate family by family.
> Last updated: 13/11/2026

---

## Completed milestones and tracks

Archived with their stories, acceptance criteria and notes in `docs/backlog/`:

- [M1: Ledger core](backlog/M1-ledger-core.md): stories M1-S1 to M1-S15. Only the Linux build check of M1-S1 is open.
- [M2: Import + categorization](backlog/M2-import-categorization.md): stories M2-S1 to M2-S14. Verified by the user on 23/10/2026.
- [M3: Sync](backlog/M3-sync.md): stories M3-S1 to M3-S8. Checked by the user on Windows and Linux; the detailed vault checks and a half-synced file from a real cloud folder are still open.
- [M4: Cards + recurrences](backlog/M4-cards-recurrences.md): stories M4-S1 to M4-S8. Built and walked through by the user on a test livro; validated by the user on 12/11/2026.
- [M5: Budgets + dashboards](backlog/M5-budgets-dashboards.md): stories M5-S1 to M5-S10. Validated by the user on 12/11/2026.
- [UX1: Interface consistency and simplification](backlog/UX1-interface-consistency.md): stories UX1-S1 to UX1-S18. Validated by the user on 13/11/2026; three small checks in *Open checks*.
- [UX2: Atomic components](backlog/UX2-atomic-components.md): stories UX2-S1 to UX2-S5. Validated by the user on 13/11/2026.

## Open checks

Built but not verified yet, one line each. Tick and remove a line once it is checked; a story keeps its
own unchecked boxes too.

- [ ] **Sync passphrase out of the log** (M3-S2, M3-S5): Wails may log binding call arguments at debug
  level; confirm the passphrase never reaches the log file.
- [ ] **Ask on close** (M3-S8): closing from the taskbar or an OS shutdown may bypass the question.
- [ ] **Add from a sync folder** (M3-S7): a livro with an open password added through this path asks for
  its password (only the picker's own unlock flow is tested).
- [ ] **Forget on delete** (M3-S5): `LedgerService.Delete` with a vault that refuses to remove the entry
  (untested; a missing entry is not an error).
- [ ] **M3 definition of done:** the detailed vault checks and a half-synced file from a real cloud
  folder ([M3](backlog/M3-sync.md)).
- [ ] **M1-S1:** the Linux build check (the app ran on Linux during M3; how it was built was not recorded).
- [ ] **Single instance** on macOS and Linux (checked on Windows only).
- [ ] **Real window, light and dark,** for the changes of 12 and 13/11/2026 not seen there yet: Previstos
  rows without the badge, Início "Próximas contas" rework, preferences in the ledger (T13), sidebar ledger
  menu, the simpler ledger picker, row actions next to a text button.
- [ ] **UX1-S15 door 4:** drop a file onto the real window; the rail mode shows only a dot.
- [ ] **UX1-S5:** a screen reader label pass of the row actions and `fp-menu`.
- [ ] **UX1-S10:** the expanded "Mais opções" dialog scrolls inside only when the window is shorter than 700 px.
- [ ] **Confirm or drop:** the sync state refreshes after writes that do not refresh the accounts (noted
  for the old `SyncChip`; the sidebar ledger menu replaced it).
- [ ] **Confirm or drop:** screens other than Orçamento with multi-line content in `.fp-tr` (Orçamento rows
  overflowed on 03/11/2026; probably moot after the UX2 `ListRow` migration).
- [ ] **Low:** page overscroll with a touchpad in the real WebView2.

---

## UX3: Spending and budgets together

Today the same two questions ("how much did I spend on X?" and "am I within what I planned for X?") are
answered in four places with four looks: the Início cards "Orçamento" and "Gastos do mês", Planejar ›
Orçamento and Relatórios › Gastos. UX3 makes the limit a property of the spending row: one row per tag
everywhere (name, amount, bar), and when the tag has a limit the bar runs up to the limit and the text says
"de R$ Y". Tracking lives in Relatórios › Gastos and on Início; Planejar › Orçamento keeps only the
configuration. Agreed with the user on 12/11/2026; the approved mockup is the canvas "Gastos e orçamento —
proposta" (https://claude.ai/artifact/2SQXbZ4ZWTPNgWxbbX7sRu).

### UX3-S1: One spending row, with or without a limit

**As a** user, **I want** a tag's spending to look the same everywhere **so that** I read it at a glance.

**Acceptance criteria:**
- [x] `SpendRow` component (UX2 style, in `lib/components`): tag dot, name, `Amount`, optional "de R$ Y",
  and a bar. Without a limit the bar is proportional to the largest amount in the list; with a limit it is
  progress to the limit. Tone only changes near the limit (warning, from the existing budget threshold) or
  over it (negative, with "R$ X acima"); never color alone (text says it).
- [x] Pure status logic (within / near / over, remaining, overshoot) in a tested TS module, reusing the
  budget rules already in the core.
- [x] Shown in `DevComponents`; browser test for the three states if it needs layout.

### UX3-S2: Relatórios › Gastos shows the limits

- [x] "Para onde foi o dinheiro" uses `SpendRow`; tags with a limit show it, subtags with their own
  limit show it inside the parent.
- [x] A "Mostrar limites" switch (on by default), kept with the report filters.
- [x] Limits show on the rows only when the period is one month (decided with the user on 12/11/2026). For
  a longer period the rows show plain spending and the switch reads "Limites só em um mês"; the limit over
  time is what "Mês a mês" shows (UX3-S3).
- [x] On a tag without a limit, hover and focus show "+ Definir limite", which opens the same limit dialog
  as Planejar › Orçamento.

### UX3-S3: Mês a mês draws the limit

- [x] When one tag is chosen in "Mês a mês", each month shows the limit that was in force **in that month**
  (decided with the user on 12/11/2026): a dashed step line that follows changes of the limit and one-month
  exceptions, with no line in months without a limit. A sentence sums it up ("Passou do limite em 2 de 6
  meses: ago e nov"); months over their limit are marked without color alone. The chart table view gets a
  "Limite" column with the month's value (empty where there was none).

### UX3-S4: Início has one "Gastos do mês" card

- [x] One card replaces "Orçamento" and "Gastos do mês": the month total, a summary ("1 limite estourado ·
  1 perto"), tags with a limit first (over, near, within), then a divider and the largest tags without a
  limit, and "Ver gastos" to Relatórios › Gastos.
- [x] Saved Início layouts that had either old card get the new one in the first of their places
  (`HomeLayout` migration), and Personalizar lists only the new card.

### UX3-S5: Planejar › Orçamento is configuration only

- [x] The tab lists the monthly limits (tags and subtags), their total, a "Neste mês" column for one-month
  exceptions ("R$ 500 só em dez"), "+ Novo limite" and the row menu (edit, change only this month, remove).
- [x] The tracking parts (progress, status chips) leave this tab; its intro points to Relatórios › Gastos
  and Início.
- [x] Pomar updated: the spending row and its states in the Data visualization section (SpendRow card,
  "Linha de gasto" in Dados; ProgressBar marked as replaced, 13/11/2026).

### UX3 definition of done

The five stories are done; Início, Relatórios › Gastos and Planejar › Orçamento read the same row; the
user checks the three screens in the real window. **Done:** checked by the user in the real window on
13/11/2026.

---

## UX4: Layout consistency review

UX1 to UX3 fixed the cases that reached the user one at a time; the same kind of slip keeps coming back.
The cause is that **screens own layout CSS**: about 3,600 lines of `<style>` in `screens/` against about
1,100 in `lib/`, the same rules re-declared per screen (`.screen` in 17 files, `.list` 15, `.center` 15,
`.head` 14), about 70 raw font sizes and 70 raw spacings, and structural `fp-*` classes written by hand.
UX4 freezes that debt first, measures it, decides one pattern per element family and migrates family by
family in the atomic scheme of UX2 (screens compose, components style), each wave tightening the guard so
the debt cannot come back. Requested by the user on 13/11/2026; plan reviewed and revised the same day.
It absorbs **T3** (layout abstractions), whose cases become findings here.

Ground rules: the window floor is **960 × 600 px** (decided 13/11/2026, *Frontend › Window size*), so
the review has one width, 960 px with the sidebar open, plus the default 1280 px; what must adapt reacts to
its own space (`@container`), never to the window. Synthetic data only; screenshots stay in `local/`
(git-ignored). Usability and accessibility notes met on the way are logged as separate backlog items, not
part of this track. Counts above are approximate (regex passes on 13/11/2026).

### UX4-S1: Freeze the debt

- [x] `design-guard.test.ts` (UX2-S5) grows, at today's numbers, so they can only go down: a per-file budget
  of `<style>` lines in `screens/`; no new re-declaration of the shared names (`.screen`, `.list`,
  `.center`, `.head`, `.actions`, `.form`); in `screens/` and `lib/components/`, `color`, `background`,
  `font-size`, `font-weight`, `border-radius`, `gap`, `padding` and `margin` use `var(--…)` or 0 (1–2 px
  borders and grid column widths stay free), with a per-file allowlist.
- [x] A test that every component in `lib/components` is shown in `DevComponents`; the 18 not shown yet are an
  exception list that only shrinks (4 are app shell: `Sidebar`, `LedgerMenu`, `ToastHost`, `ShortcutsDialog`).
- [x] The media queries below 960 px (520, 639, 640, 720, 899) are removed (none fired in the app); the one E2E
  that used a 560 px viewport now checks 960 px.
- [x] `AGENTS.md`: before writing UI, look in the catalog (`DevComponents`, the Pomar); a missing pattern
  becomes a component (and a Pomar change), never local CSS; the guard is why.

Baseline on 13/11/2026: 73 files, 3,533 `<style>` lines in screens, 117 shared-name re-declarations, 302 raw
values. The 30-line budget of a new screen and the exception list are in the guard itself.

### UX4-S2: Inventory and style census

- [x] Static inventory per screen: `<style>` lines, re-declared names, raw values, `fp-*` classes used
  directly, components used.
- [x] A throwaway Playwright script on the mock build dumps the computed styles of each element family
  per screen (font size and weight, padding, gap, row height, radius) and groups the variants. Screenshots:
  one per screen (loaded, light, 960 px), plus dark and empty only where the census flags something.
- [x] Seed additions only as the census needs them: long names, large negative amounts, a long list (about 60
  entries; 200 was not needed), an empty livro.
- [x] A findings document in `docs/` (one table): id, screens, element family, what differs, the Pomar rule
  it breaks or "question for the user", severity, screens affected. The open T3 cases are folded in.
  Flows from first run to sync serve only as a coverage checklist, so every screen is reached.

Done 13/11/2026: [UX4 findings](ux4-findings.md), 32 findings in 8 families, ranked for UX4-S3. The census used
its own synthetic seed (no change to `src/mocks/seed.ts`); screens whose data the mock cannot create (budget
limits, schedules, statement payments, import history, rules, payees) were seen empty only, and the dark theme
was not captured yet: both are listed in the findings.

### UX4-S3: One pattern per family

- [x] From the findings, one pattern per element family, mapped to atoms, molecules and organisms, with
  the component inventory (keep, change, merge, new, remove) and the Pomar changes. Expected families: page
  and page head, card and section, list and table, empty state (owns its card and centering), form and field
  grid, dialog body and actions.
- [x] Families ranked by severity × screens affected; the top five or six become the waves (UX4-S4 onward,
  written as stories when this is approved), the rest goes to the backlog.
- [x] Approved by the user (13/11/2026).

Proposal 13/11/2026: [UX4 patterns](ux4-patterns.md). Decided with the user the same day: page intros move
to a help icon next to the title; on an empty screen the primary action lives only in the empty state; every
dialog has × plus a Cancelar footer; transaction details say "Saiu de / Foi para" (Débito / Crédito only in
"Editar partes"). The rest restates Pomar rules the screens had drifted from.

### UX4 waves: what every story includes

Each wave (UX4-S4 to UX4-S9) delivers its components in `lib/components` and in `DevComponents`; migrates
every screen of its family; tightens the design guard (budgets lowered with `GUARD_WRITE=1`, structural
`fp-*` classes of the family banned in `screens/`); updates the Pomar artifact and re-vendors what changed;
records the rule in `docs/decisions/frontend.md`; and updates the affected E2E. Patterns:
[UX4 patterns](ux4-patterns.md). Worst screens first (`ImportFlow`, `Register`).

### UX4-S4: Fields and filters

- [x] `Field` molecule: label, one control, hint or error; every control in it is `size-control` high with
  `radius-md`. TextField, Select and DateInput are built on it; MoneyInput, PayeeField and TagPicker keep
  their own markup with the same height and radius (TagPicker is one control high when empty).
- [x] `DateInput` atom replaces every native date input (17): dd/mm/aaaa, "19/10" and "19", ↑ ↓ a day,
  PgUp PgDn a month, H for today, a calendar from the button or Alt+↓; a pasted ISO day is accepted.
- [x] `Switch` atom for options that apply at once ("Mostrar limites", Contas view options, rules on/off,
  "Perguntar ao fechar", "Só sem tags", "Incluir lançamentos sem tags"); checkboxes select items and stay in
  forms with Salvar (Pomar Toggle and Checkbox).
- [x] `FilterBar` organism: one row with the frequent filters, the others in a "Filtros" panel, panel filters
  that are on as pills with ×, "Limpar filtros". Register (search and dates in the row), A revisar (dates in
  the row; account and import in the panel) and Relatórios (period and tags in the row; accounts and "sem
  tags" in the panel; saved filters at the end) use it. `ReportFilterBar` keeps the reports' state and saved
  filters on top of it.
- [x] `Segment` molecule, as wide as its buttons (Configurações); `OptionGrid` for the account kind.
- [x] The new account dialog's amount field lines up with Nome (D6).

Done 13/11/2026. Guard baseline: 3,454 `<style>` lines in screens (from 3,533), 292 raw values (from 302).
Not changed in this wave: the quick entry segment (its own pattern in the Pomar). The Pomar cards went with
UX4-S5.

### UX4-S5: Page head

- [x] `PageHead` organism: a back link above the title on inner screens ("← Contas", decided with the user
  on 13/11/2026 instead of an icon among the actions), the title at the left (one line, "…" with the full
  text in `title`), then secondary actions and the primary action at the right (they wrap to a second line, right aligned, when they do not
  fit); an optional second line for one figure: the register balance, now one line with its label at the
  size of a section title (it was a 30 px amount next to a small label).
- [x] `HelpTip` atom: a `circle-help` button next to the title opening a popover; the intros of Orçamento,
  Tags, Favorecidos, Regras, Importar and Sincronização moved into it. Tabbed screens (Planejar, Organizar,
  Importar) get the tab's primary action and help through a page slot (`lib/pageHead.svelte.ts`).
- [x] On an empty screen the primary action lives only in the EmptyState (Contas, Contas fixas, Orçamento,
  Tags, Favorecidos, Regras); with data it is in the page head. Tags and Regras gained the action in their
  empty state.
- [x] Contas view options moved to an "Exibir" popover in the page head; Início "Personalizar" moved to the
  page head. `Popover` (the crash-safe panel of the filter bar) is shared by FilterBar, HelpTip and Exibir.
- [x] Every screen uses it; no screen builds `fp-page-head` by hand.

Done 13/11/2026, with the Pomar cards of UX4-S4 and UX4-S5 (FilterBar, OptionGrid, HelpTip; Page, TextField
and densidade rules). Guard baseline: 3,364 `<style>` lines in screens, 114 shared-name re-declarations.
Seen at 960 px: the register keeps four secondary actions, so its action row takes two lines; whether some go
to a "⋯" menu is left for UX4-S7.

### UX4-S6: Tables and rows

- [x] Pomar Table widths in the register (value and balance 104 px, tags up to 184 px, actions 64 px, the
  description takes the rest), tags as the first chip plus "+N" (already so). No generic `Table` component:
  the register is virtualized and A revisar is not, so each keeps its grid on the shared `fp-table` classes;
  a component would only wrap the header row.
- [x] A revisar shows one line per entry: account in its own column (hidden in a narrow window, the name
  stays in the row's tooltip), payee and "Importado" next to the description; only a tag suggestion takes a
  second line, since it is the decision the row asks for. Editing tags widens the actions over the row.
- [x] Row actions: one visible action plus "⋯", shown on hover and focus. Register: edit, then details and
  delete in the menu. Tags: edit, then "Adicionar uma subtag". Regras: the on/off switch, edit, then up, down,
  duplicate and delete (up/down only where they apply). A revisar: "Adicionar tags" plus details. Contas
  already did so. `RowActions` gained `reveal` for table rows, so the screens drop their own copy of it.
- [x] Faturas: one card with the open, upcoming and closed statements as groups of rows, no accent border on
  the open one (B3); below 760 px of width the closing and due dates leave the row (they are in the details)
  so the month and the period stay on one line each.
- [ ] Tags counts aligned at the end (C5): left as is, the counts sit before the hover actions.

Done 13/11/2026. Guard baseline: 3,320 `<style>` lines in screens, 107 shared-name re-declarations, 284 raw
values. A clickable Badge now resets its own button look (the screens had a global `.plan-badge` rule each).

### UX4-S7: Buttons, links and wording

- [x] Button size rule: `md` by default, `sm` in card heads, rows, filter bars and popovers, `lg` only for the
  main action of a creation dialog. Almost every screen already followed it; fixed: "Voltar ao padrão" in
  Personalizar (now `md`) and the back button of an import in the history (now the same back link as the
  page head, `BackLink`).
- [x] `TextLink` atom (`action` in `accent-ink`, `name` in the text color, underline on hover and focus,
  optional truncation) replaces browser-default links and the link-styled buttons of eleven places (Regras,
  Informar saldo inicial, account and file names, report links, chart table rows).
- [x] Budgets say "limite" everywhere ("Novo limite", "Nenhum limite neste mês", the dialogs, toasts and
  menus); the tab keeps its name, Orçamento.
- [x] The register's page head keeps Importar extrato and Novo lançamento visible; Ajustar saldo inicial and
  Conciliar go to a "⋯" menu after the primary action (decided with the user on 14/11/2026), so the row fits at
  960 px.

Done 14/11/2026. Guard baseline: 3,241 `<style>` lines in screens, 276 raw values.

### UX4-S8: Cards and sections

- [x] Table header (asked by the user on 14/11/2026, option A of three): every table header is a band in
  `line` running edge to edge in the white card, with no line under it or between rows; `fp-table-card` for
  `fp-table` lists and `fp-htable` for HTML tables, both in the Pomar bundle (re-vendored). The band uses
  `line`, not `surface-sunken`: that one has the page's own tone and the top of the card disappeared.
  Every table moved to it (register, A revisar, import review and history, limits, payees and aliases,
  reconcile, installments, reports, chart tables) and lost its local header line.
  The band is one control high (36 px). A table that scrolls inside its card (the register) keeps its header
  out of the scroll area, reserving the scrollbar's room so the columns line up, and the scrollbar is thin and
  inset from the rounded corners (`fp-table-head`, `fp-table-scroll`); approved by the user on screenshots.
- [x] Limits list: "igual" (no exception this month) and "Todas as contas" are no longer written on every row
  (Pomar *O padrão não é informação*; screen readers still hear "igual"); row actions appear on hover and focus.

- [x] `Card` (`wide` 20 px, `work` 12 px, `none` for a table card, `center` for an EmptyState) and `Section`
  (`h2`/`h3` with `text-title-3`) in `lib/components` and the catalog; layout classes in the Pomar bundle
  (`fp-screen` with one gap, `fp-stack`, `fp-actions`, `fp-plain`, `fp-section`). List cards (Contas, Tags,
  Regras, Faturas) use the `work` padding; Sync is as wide as every other page.
- [x] No accent border on cards (none was left); the screen-level "nothing here" texts are compact
  EmptyStates (next 30 days in Contas fixas, the statements, backups). Texts inside dialogs stay text.
- [x] Screens use them: 33 files lost their `.screen`, `.center`, `.block`, `.form`, `.actions` and list-reset
  re-declarations (guard: 95 to 45 shared names, 3041 to 2773 style lines). What is left is not the plain
  pattern (the import review's 16 `.list` selectors, the ledger picker, the register's sized screen) and stays
  for the screens' own work.
- [x] Início › Próximas contas on the forecast row of the tables: one line per bill, an "Atrasadas · n" group
  line in `negative` with "Resolver" instead of the red block. Approved by the user on screenshots.

### UX4-S9: Dialogs

Done 14/11/2026. Guard baseline lowered (67 files: 2,755 `<style>` lines and 45 shared declarations across
55 screens; 226 raw values total, 155 in screens).

- [x] Every dialog: × in the head, footer with Cancelar (`quiet`) and the action at the right, Esc and ×
  cancel; creation dialogs may add a note at the left of the footer.
- [x] Transaction details say "Saiu de / Foi para"; "Débito / Crédito" only after "Editar partes".
- [x] Review fixes (asked by the user on 14/11/2026): a dialog that only shows something (shortcuts, formats,
  a purchase in installments, a chart, "cannot delete") has no footer instead of a lone "Cancelar"; details and
  ledger password close with "Fechar"; the × of the close-the-ledger warning drops the pending close like
  its "Cancelar".
- [x] Compra parcelada footer (asked by the user on 14/11/2026): "Ver só esta compra no extrato" as a link at the
  left; "Antecipar parcelas" primary and "Mudar as próximas" secondary at the right; "Mudar quantidade ou total"
  and "Cancelar parcelas restantes" in a "⋯" menu, instead of five buttons over two lines.

### UX4-S10: Forecasts and Planejar lists as tables

Asked by the user on 14/11/2026: the register's forecasts, Planejar › Contas fixas and Planejar › Sugestões
look like another app (14 px rows of 40 to 70 px, a primary button on every row, a red block for overdue
bills, three-line suggestions). Pattern approved on a mockup the same day; screenshots go to the user before
anything is published to the Pomar.

- [x] One forecast row (register, Contas fixas): one line in the table's columns, muted; the state column
  holds the dashed clock at rest, which realizes it (where a posted row has its reconcile circle), so no
  column waits empty for hover; pencil ("Mudar só esta") and "⋯" (skip, delete) on hover; an amount not
  defined yet is a "Definir valor" link in the amount cell. Changed from the approved mockup after the
  user's review: hover-only buttons left a hole in a table row.
- [x] Início upcoming card on the same forecast row (left for UX4-S8, with the cards).
- [x] Register: forecasts are a collapsible "Previstos" group at the top of the register table (next 30
  days, "3 de 36 · ainda não entram no saldo", "Ver todos (n)" for the rest), followed by a "Lançamentos"
  group; the separate scrolling forecasts box is gone.
- [x] Contas fixas: "Próximos 30 dias" as a table (Data, Descrição, Valor) with an "Atrasadas · n" group in
  `negative` and "A seguir", no tinted block; "O que se repete" as a table (Nome, Repetição, Próxima, Valor).
  The forecast has no account in the service, so the Conta column of the mockup was left out.
- [x] Orçamento (asked by the user on 14/11/2026, after the progress bars had moved to Relatórios): a table
  of limits only (Tag, Contas, Limite mensal); subtags indented, "também conta em" kept for screen readers;
  specific accounts as "n contas" with the names in the tooltip; the month's exception in the limit column.
  Each row links to Relatórios › Gastos at that tag, month and accounts ("Ver gastos ›"), and the month bar
  to the whole month ("Ver o mês nos relatórios ›").
- [x] Sugestões: one table (Repetição, Frequência, Vezes, Próxima, Valor, Confiança as a short badge);
  "Criar agendamento" is a calendar icon and "Ignorar" is in "⋯"; the intro is the page help and "Procurar
  repetições" the page-head action; ignored ones are a small table with the restore button.
- [x] Same table header band, row height and text size as the register; no primary button inside rows.
- [x] Pomar: forecast row, table without `fp-table-head` and the Planejar tables in the Table component
  (version 23, published once after the user approved the screenshots on 14/11/2026; the bundle did not change).

### UX4 definition of done

The waves of UX4-S3 are done and the guard holds them; `layout.spec.ts` asserts the empty state centered
in its card, the main list in view with long content and no horizontal scroll at 960 px; the Pomar and
`lib/components` describe the same elements; the user runs a short real-window pass (with the open
real-window checks) and approves.

---

## Technical tasks (not tied to a milestone)

Finished tasks are archived in [`backlog/technical-tasks-done.md`](backlog/technical-tasks-done.md).

- **T1: Strengthen the validation pipeline** (requested 24/10/2026; to be detailed with acceptance
  criteria before it starts). Today the checks are `go vet`, `go test`, the Vitest suite, the
  frontend type check and Playwright (`task test`, `task check`, `task e2e`). To add, all runnable
  locally with one task and repeatable in CI later:
  - **Static analysis (Go):** `staticcheck` or `golangci-lint` with a pinned, small rule set
    (errcheck, ineffassign, unused, gosimple, `sqlclosecheck`/`rowserrcheck` for the hand-written
    SQL), `gofmt`/`goimports` check, and `go mod tidy`/`verify` drift check.
  - **Static analysis (frontend):** ESLint with the Svelte 5 plugin (the runes-only rule of
    `AGENTS.md` enforced, no legacy `export let`, `$:` or stores for local state) and Prettier check;
    flag hardcoded UI strings outside Paraglide and unused i18n keys.
  - **Complexity and size:** cyclomatic and cognitive complexity limits (`gocyclo`/`gocognit` or
    the linter's equivalents; thresholds set from today's code so the gate starts green and only
    ratchets down), duplicate-code detection (`dupl`/`jscpd`) and a file-length warning.
  - **Security:** `govulncheck` (Go dependencies), `pnpm audit` for the frontend (production deps),
    `gosec` for the Go code (SQL built by string concatenation, weak crypto, file permissions),
    secret scanning (`gitleaks`) and a guard that no real statement, ledger database, snapshot or
    backup is staged (the privacy rule in `AGENTS.md`: `*.db`, `*.age`, `local/`, real `*.ofx`).
  - **Project invariants as checks:** a test or script that fails when a migration already applied
    is edited (hash of the shipped migration files), when a `ledger_id` column or a global
    `*sql.DB` appears, when a service returns user-facing text instead of `{code, params}`, or when
    a `Co-Authored-By`/attribution line is in a commit message.
  - **Tests as a gate:** race detector (`go test -race`) on the packages that use goroutines,
    coverage report per package with a floor that only goes up, and Playwright on the bundled
    Chromium only (never a branded browser, see `AGENTS.md`).
  - **Wiring:** one `task verify` that runs everything in a sensible order and stops at the first
    failure, a pre-commit hook for the fast subset (format, vet, lint, unit tests) and, once the
    repository has a remote runner, the same task in CI. Decide which checks block a commit and
    which only report. Record the chosen tools and versions in `technical-decisions.md` (new
    dependencies need justification there).
  - **Out of scope:** changing application behavior; fixing every finding at once (findings are
    triaged: fix, suppress with a written reason, or lower the rule).

- **T2: Code quality notes (review 26/10/2026; later revision, not a milestone).** Snapshot of
  a general evaluation. The Go core, typed errors, int64 money, session-scoped DB, Svelte 5
  runes, Paraglide, design tokens and integrity-heavy tests already match `AGENTS.md`. These
  notes are the debt to revisit; they do not change product scope. T1 is the gate; this is
  structure and evidence. Do not start a rewrite of screens or mocks in the middle of M4.

  **Judgement to keep:** trust the Go tests (especially `CheckIntegrity` after writes and the
  two-machine sync harness) more than Playwright as proof that the product is correct. E2E
  green means UI plus the in-memory mock ledger, not UI plus SQLite, goose and age.

  **Ranked for later (highest leverage first):**
  1. **Mock ↔ Go drift.** Playwright always uses `frontend/src/mocks/` (`accounts.ts`,
     `imports.ts`, plus sync/rules/tags), a second domain implementation of a few thousand
     lines. No contract test compares mock answers to the Go services. Highest risk when Go
     validation or importers change. Options when it hurts: thinner fakes, or a few Go-backed
     contract tests; not a full mock rewrite during M4.
  2. **`change_counter` on every mutating path.** `bookkeeping.inTx` is the canonical bump +
     commit. Ledger rename and open-password still `BeginTx` / `BumpChangeCounter` by hand
     (`internal/ledgers/ledgers.go`, `password_ops.go`). Sync "local changed" depends on every
     write bumping once. Later: one helper for ledger-meta writes, and a check that new write
     paths cannot skip the bump (fits T1's project-invariant checks).
  3. **Import pipeline size.** `internal/importers/pipeline.go` concentrates plan, commit,
     categorize and suggestions. Highest-churn, highest-regression file; split only when a
     story already touches it.
  4. **No lint/CI beyond `go vet`, Vitest, `task check` and Playwright.** Recorded as T1;
     start with a small pinned linter set, not every tool in that list at once.
  5. **Oversized screens.** `ImportFlow.svelte` and `Register.svelte` mix fetching, windowing,
     batch UX and dialogs. Extract when an M4 story already edits them; no dedicated
     "split the screens" story until then.
  6. **Wails v3 alpha native surface.** Folder dialogs, window-close interception, OS keyring
     and half-synced cloud files are the untested-in-automation layer (already noted on M3).
     A Wails upgrade stays its own task.

  **Also noted, lower priority:** `internal/db` SQL is exercised from bookkeeping/importer
  tests more than in isolation; card reads (`internal/cards`), writes (`bookkeeping`) and SQL
  (`db/card_*`) are three places to touch; a few screens call `Intl.NumberFormat` instead of
  `formatCount()`; isolated design nits (`#fff` on a tag swatch, `MoneyInput` placeholder
  `"0,00"`). PT-BR product words in Go comments are not a user-facing leak.

  **Out of scope for this note:** changing application behavior, inventing a new milestone,
  or blocking M4-S3 / M4-S5.

- **T3: Review the layout abstractions (noted 27/10/2026; folded into UX4 on 13/11/2026).**
  Layout mistakes of one kind keep reaching the user's screen. Seen so far: the empty state of
  Agendados, Sugestões and Faturas not centered in its white card (found while validating M4 in
  the real window), because each screen has to remember `fp-card center` and defines its own
  `.center` rule (`Accounts.svelte`, `Home.svelte`, `Payees.svelte` and now three more). The
  review should look at why the screens can get this wrong at all, not at fixing the next case:
  - **Shared building blocks:** whether `EmptyState` should carry its own card and centering
    (so a screen cannot place it badly), and which other patterns are repeated per screen with a
    local copy of the same CSS (`.center`, `.block`, `.screen`, headers with an action button,
    list cards, section titles). Prefer one component or design-system class per pattern.
  - **Where the rules live:** which of these belong in the vendored design system
    (`frontend/src/lib/design/`, changed only on purpose and recorded in `technical-decisions.md`)
    and which in app components in `frontend/src/lib/components/`.
  - **A check that catches it:** a visual pass at the common widths for every screen's empty,
    loaded and error states (Playwright screenshots or a layout assertion such as "the empty
    state is horizontally centered in its container"), so a new screen cannot ship the same
    slip. Fits T1 as a gate.
  - **Second case, the register (found 27/10/2026):** with 12 forecasts open the list of real
    entries had zero height, so the entry was missing even at the end of the scroll. The screen
    is as tall as the window and the list took "whatever is left" (`flex: 1; min-height: 0`),
    which is nothing when the blocks above grow. Fixed with a minimum height for the list and a
    maximum for the forecasts, but the pattern is the point: a fixed-height screen with a
    "the rest" child, repeated wherever a list sits under growing content (`Register`, and check
    `Statements`, `Agendados`, the import review). The review should give such screens one shared
    layout rule (a list that always keeps a minimum, blocks above that scroll or collapse) and a
    test that opens the biggest realistic content and asserts the main list is in view.
  - **Out of scope:** redesigning screens, changing behavior, or doing this in the middle of M4;
    fix the reported case when it appears (done for the cases above).

- **T4: Previstos of the register show one month by default (requested 27/10/2026; detailed
  28/10/2026, not started).** Today the register's Previstos section (`Register.svelte`, the
  `upcoming` list) shows every forecast the 12-month horizon generated (12 rows for one monthly
  schedule), open by default only when there are three or fewer. Wanted: the default view covers
  the **next month** only, and the user widens it from the section itself. The horizon of forecast
  generation (12 months, `ScheduleHorizonMonths`) does not change; this is only what the screen
  shows. The collapse toggle and the list's minimum height stay.

  **Decisions (proposed, confirm before starting):**
  - **Period:** "Próximo mês" (default), "3 meses", "6 meses", "Tudo". "Próximo mês" means forecasts
    dated up to `today + 1 month` (a rolling window, not the calendar month, so on the 30th the
    screen is not empty); "N meses" is the same rule with N. Always counted from today, never from
    the last visible forecast. A forecast already past due and still open (late) always shows,
    whatever the period, so nothing overdue hides.
  - **Where the choice lives:** a small `Select` in the section header, next to the count. Kept for
    the session in memory only (a module-level value shared by all registers, like the other view
    choices that are not data), not saved in `localStorage` and not per account; closing the app
    returns to "Próximo mês". The collapse choice (`upcomingChoice`) stays per screen as today.
  - **Count in the title:** "Previstos (3 de 12)" when the period hides some, "Previstos (12)" when
    it shows all, so nothing looks missing. Next to the selector, no extra explanation text.
  - **Default open state:** open when the visible list has three or fewer rows (was: the whole
    list), so the common case (one month of a few schedules) opens by itself.
  - **Filters:** as today the section is hidden while a filter is active (`!filtered`); unchanged.
  - **Other lists:** Agendados "coming" and Home keep their own windows; this story does not touch
    them (if the user wants the same rule there it is a separate request).

  **Acceptance criteria:**
  - [ ] With a monthly schedule over 12 months the register opens showing one forecast (plus any
    overdue) and the title says "3 de 12" style counts correctly.
  - [ ] Choosing 3 months, 6 months or Tudo widens the list at once, without reloading the
    real entries; the count follows.
  - [ ] An overdue open forecast shows under every period.
  - [ ] The choice survives navigating to another account and back during the session and is gone
    after a restart.
  - [ ] Nothing in generation, matching or balances changes (forecasts still never count in
    balances).
  - [ ] Filtering is client-side over the list the screen already loads (no new binding), unless the
    list is large enough to justify a `RegisterService` parameter; decide when starting.
  - [ ] Vitest for the window rule (`lib/` helper with today as a parameter: month-end days, 31 →
    shorter month, overdue, empty), a Playwright spec on mock bindings (default one month, widen,
    count text), PT-BR messages through Paraglide, and the `docs/` rows (this file, the register
    section of `technical-decisions.md` if it describes the list).
  - **Out of scope:** changing `ScheduleHorizonMonths`, per-account memory, Agendados and Home.

- **T6: Show which schedule a transaction belongs to (requested 27/10/2026; detailed 28/10/2026,
  not started).** A transaction knows its schedule (`transactions.schedule_id`, set when a schedule
  realizes a forecast, when a suggestion is turned into a schedule and links the old charges, and
  when an import promotes a forecast), and `RegisterService` already returns `scheduleId` on every
  row, but no screen shows it: only the Previstos list uses it, for its actions. So "Criar
  agendamento" from a suggestion says it links the past charges to the schedule and the user cannot
  see that link anywhere. Wanted: a mark on the register row (for example a small "Agendado" badge
  with the schedule's name, like the installment badge) and the same information in the transaction
  details, opening the schedule when clicked. To decide when detailing: the badge text, whether a
  click goes to the schedule in Agendados or opens its edit dialog, whether the register can be
  filtered by schedule, and what shows when the schedule was deleted (the link is removed, the
  transaction stays). Found while validating M4-S8 in the real window.

  **Decisions (proposed, confirm before starting):**
  - **Badge:** on posted rows of the register, a link-style badge `fp-badge fp-badge--accent`
    with a calendar-repeat Lucide icon and the schedule's **name** (truncated with the full name in
    `title`/aria), placed after the description like the installment badge. A row that is both
    scheduled and an installment shows both. Forecast rows in Previstos already have their actions
    and keep them; they do not get the badge (it would repeat what the section says).
  - **Click:** goes to Agendados with that schedule's edit dialog open (route parameter, like the
    plan filter `initialPlanId`), because the badge's question is "what rule created this?". The
    click does not open the transaction details.
  - **Details panel:** a read-only line "Agendamento: <name>" with the same link, in the panel
    header next to the date and status; nothing editable (the link is set by the schedule, not by
    hand).
  - **Name source:** `RegisterService` returns `scheduleName` beside `scheduleId` (one `LEFT JOIN`
    on `scheduled_transactions` in the register and statement queries that already
    `COALESCE(t.schedule_id, 0)`); the frontend never makes a call per row.
  - **Deleted schedule:** the link is already cleared (`schedule_id` goes `NULL`, the transaction
    stays), so the badge simply does not show; no "deleted schedule" placeholder. Confirm in a test
    that deleting a schedule leaves its posted transactions and drops the badge.
  - **Filter by schedule:** yes, small: Agendados rows get a "Ver lançamentos" action that opens
    the register of the schedule's account with `?agendamento=<id>`, shown as a removable chip like
    the plan and payee filters. No filter control inside the register's filter bar for now.
  - **Statements (cards):** the fatura view already has `scheduleId` on rows; it shows the same
    badge so a card charge made by a schedule looks the same everywhere.

  **Acceptance criteria:**
  - [ ] A transaction realized from a schedule, one linked by "Criar agendamento" from a suggestion
    (old charges) and one promoted by an import all show the badge with the schedule's name.
  - [ ] The badge opens Agendados on that schedule's edit dialog; Esc/closing returns to a sane
    state; keyboard operable with an accessible name.
  - [ ] The details panel shows the schedule line and link.
  - [ ] `?agendamento=<id>` filters the register, shows a chip, is cleared with the other filters
    and combines with them.
  - [ ] Deleting a schedule leaves its transactions and removes the badge (Go test for the join and
    the cleared link).
  - [ ] Mock bindings return `scheduleName`; Go test for the new field; Playwright spec for badge,
    click-through and filter; PT-BR messages; `docs/` rows (this file, the register contract in
    `technical-decisions.md`).
  - **Out of scope:** changing a transaction's schedule by hand, unlinking from the badge, a
    schedule history page.

- **T7: Renumbering the installments of a plan leaves their descriptions stale (found 28/10/2026;
  detailed 28/10/2026, not started).** Installment transactions are named "<name> - Parcela n/N" when a plan
  writes them, but a later change to the plan only updates `installment_no` and `count`: taking an
  installment out of a purchase ("Tirar da compra") renumbers the rest by date, and resizing changes
  N, while the description keeps the old text. Seen in the user's ledger: a plan of 2 installments
  whose remaining one is number 2 but is still called "Cadeira - Parcela 3/3". It misleads the
  reader and the next statement (which says "Parcela 2/2") seems not to match what the register
  says; matching itself uses the plan's number and count, so it still works. Wanted: every change
  that renumbers or resizes a plan also rewrites the marker of the descriptions it generated
  ("Parcela n/N"), for the forecast and the posted installments alike, and only when the description
  still has that generated form (a name the user edited is left alone). To decide when detailing:
  what to do with an imported installment whose description is the bank's text (it is kept as the
  bank wrote it), whether "Mudar quantidade ou total" counts, and a Go test per operation (detach,
  resize, group, cancel the rest) plus the mock port.

  **Decisions (proposed, confirm before starting):**
  - **One helper, one rule.** `planWriter.post` builds `"<plan.description> - Parcela n/N"`
    (`internal/bookkeeping/installments.go`). Add the inverse in the same place:
    `refreshInstallmentDescriptions(ctx, tx, plan)` reloads the plan's installments (forecast and
    posted) and, for each, rewrites the description **only if it equals the generated form for the
    number and count it had before the change** (`"<plan.description> - Parcela <old no>/<old
    count>"`); then writes the new form. Any other text (a name the user edited, the bank's own
    text of an imported installment, a description that carries a different base name) is left
    untouched. Because the comparison is against the old values, the helper takes the old
    `(no, count)` pairs captured before the renumbering, not a regex over the new text.
  - **Operations that call it** (each already runs in one DB transaction and bumps
    `change_counter` once, so the rewrite joins that same transaction): `DetachInstallment`
    ("Tirar da compra", renumbers the rest by date), `ResizeInstallmentPlan` ("Mudar quantidade ou
    total": yes, N changes, so it counts), `CancelRemainingInstallments` (the plan's count shrinks
    to what is left), `GroupAsInstallments` (when lines join an existing plan or are numbered by
    date), `EditInstallments` and `AnticipateInstallments` (check each: call the helper only if
    it changes numbers or the count).
  - **Imported installments:** an installment promoted from a statement keeps the bank's text as
    its description (it no longer matches the generated form, so the rule above leaves it alone).
    The badge in the register already shows the plan's `n/N` from the columns, so the marker
    never disagrees with the badge; only the text can differ from the number, and that is the
    bank's wording, kept on purpose.
  - **Payee and base name:** the plan's `description` is the base; if the plan itself is renamed
    elsewhere, that is a different operation (not in scope).
  - **Existing data:** a one-off repair for ledgers already carrying stale descriptions (the user's
    "Cadeira - Parcela 3/3" case) is not a migration; it is fixed by hand with the details panel,
    or by a "Corrigir descrições" action on the plan dialog only if the user asks. Do not add a
    migration that rewrites descriptions.
  - **Matching is unaffected:** it uses `installment_no` and `count`, not the text. A Go test pins
    that matching still works after a rewrite.

  **Acceptance criteria:**
  - [ ] After detaching installment 2 of 3, the former 3 is numbered 2 and its description says
    "Parcela 2/2" (also when it is still a forecast); the detached one leaves the plan and keeps
    its own text (it is no longer a plan installment).
  - [ ] Resizing a plan (count and/or total) rewrites "n/N" of every generated description, for
    forecast and posted installments alike; new installments created by the resize use the new N.
  - [ ] Cancelling the remaining installments and grouping lines into a plan leave every
    description consistent with the plan's numbers.
  - [ ] A description the user edited, and an imported installment with the bank's text, are never
    rewritten; a test per case.
  - [ ] One Go test per operation (detach, resize, group, cancel the rest, edit, anticipate) that
    also runs `CheckIntegrity` and asserts `change_counter` rose by exactly one.
  - [ ] The mock port (`frontend/src/mocks/installments.ts`) applies the same rule, with a
    Vitest case; one Playwright check on "Tirar da compra" showing the register text updated.
  - [ ] `docs/` rows: this file, and the installments section of `technical-decisions.md` (the
    description is generated, rewritten only while it still has the generated form).
  - **Out of scope:** rewriting the bank's text, a data migration, renaming a plan.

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

- **T9: Follow-ups of M5 (found 29/10/2026; to be detailed before it starts).** Small items left
  by the M5 build, none of which blocks the milestone:
  - **Register links from reports:** the register is per account, has no all-accounts view and
    ignores `de`/`ate` in the URL, so the links from Gastos, Orçamentos and Comparar tags open one
    account without the period. Wanted: the register reads `de`/`ate`, and a cross-account list
    (or a clear rule for which account opens). This also unblocks S5's open criterion "the distinct
    total equals the register's total" (add that test).
  - **Caixa tab filter bar:** the period control of the shared bar does nothing on the Caixa tab
    (the tag control is already hidden); the saved-filters menu lives in the same bar. Hide the
    period control for that tab through a per-tab prop, and mark the lowest point on the chart (today
    it is in the summary and the table only). Add a service-level Go test for cash flow.
  - **Budgets:** the realized amount costs one query per budget (bounded, fine today); installments
    are tested as card entries on different dates, not through the installment-plan API.
  - **Reports on the Gastos tab:** the mock logs an unhandled `report_filter_unknown_tag` while the
    tags load after a reload; harmless in the tests, worth removing.
  - **Fixtures in git worktrees:** the Mercado Pago PDF fixtures are converted to CRLF in a fresh
    worktree because there is no `.gitattributes`; add `*.pdf binary` (and the other fixtures) so
    parallel work in worktrees runs the full Go suite.
  - **Home "Gastos do mês" card (found 02/11/2026 during the validation):** the card draws one
    bar per tag **tree** (root), so a spending tagged in two trees shows up twice (for example
    Alimentação R$ 560,00 and Quem R$ 85,00 for a month whose total is R$ 560,00). It is correct
    under the overlap rule and the card says so, but a root such as "Quem" says little about where
    the money went. Wanted: decide whether the card should show the first-level tags inside the
    main trees (or let the user pick which trees count), keeping the overlap notice.
  - **Home "Próximas contas" and "Próximos agendados" repeat each other (found 02/11/2026 during
    the validation):** the M5 card "Próximas contas" (forecasts with a known amount plus statements
    due within 90 days) and the older M4 card "Próximos agendados" list almost the same entries; only
    the new one has the statements. Wanted: decide whether to merge them or remove one.
  - **Out of scope:** new report types and the M5 validation itself (the user's).

---

## Ideas (not committed)

- A second wave of component tests (follow-up of T12, archived): `BudgetProgress` states and the month
  control move to Vitest browser mode if they become components that take plain props.
- Command palette (Ctrl+K) and a global search shortcut ("/"): described by the Pomar and the design
  brief but not built. To decide: what it searches (screens, accounts, tags, payees, entries), whether
  it also runs actions (new entry, import, go to an account), and how it ranks recent items
  (follow-up of UX1-S16). The user asked for it on 12/11/2026, together with the next item.
- Customizable shortcuts in Configurações (requested 12/11/2026): change the key of each global shortcut
  (N, G/R/T/C, I, Ctrl+1…6, Ctrl+B, ?…). To decide: which shortcuts can change, conflict handling, reset to
  default; stored in the ledger, like every personal preference (T13). The shortcut registry that already
  feeds the sidebar and the shortcuts list would be the single source.
- One-time import of history from GnuCash.
- Envelope / zero-based budgets with rollover.
- Multi-currency UI.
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

- The app's own title bar: a frameless window with a title bar drawn by the app (ledger name, drag
  area, minimize/maximize/close), in the Pomar look and following the theme, instead of the native
  Windows one. To decide: what it holds besides the window controls, and how it behaves on macOS
  (traffic lights) and Linux.
- A custom app icon: design FinancePlus's own icon (taskbar, window, installer, shortcut) in place of
  the default Wails one, in the Pomar identity, with the sizes each platform needs.
- One password per ledger, for opening and for sync (raised by the user on 12/11/2026). Today the
  open password (optional, Argon2id hash in `meta`) and the sync frase-senha (age/scrypt, optionally
  remembered in the keyring) are separate. The idea:
  - The password is set when the ledger is created (optional), and is the same for opening the ledger
    and for encrypting the sync file.
  - It can be remembered on the machine (keyring) so it is not asked again; a per-ledger setting says
    whether this machine must type it to open the ledger.
  - Changing it: the next send goes with the new password. A receive that fails to decrypt means it
    changed on the other machine, so the app asks for it again (the current "changed on the other
    computer" flow).
  - Without a password the sync file is not encrypted. Going without one is an explicit choice of the
    user, never a default. This changes the current decision (the sync file is always age-encrypted)
    and needs a deliberate update of `technical-decisions.md`.
  Settled with the user on 12/11/2026: no migration (there are no real ledgers in use yet); the local
  ledger file stays unencrypted as today, and a remembered password stays in the machine's keyring.
  Still to decide: the wording of the explicit "no password" choice and of the warning for an
  unencrypted sync file in a cloud folder.
- A full audit of design inconsistencies (asked by the user on 13/11/2026). Several gaps showed up one
  screen at a time (row actions next to a text button, overdue rows out of line, cards of different
  heights). Go through every screen against the
  Pomar rules (Tabelas e densidade, Ações da linha, Valores e números, Selos e status) and the shared
  components, list each inconsistency with where it is and which rule it breaks, and turn the findings
  into stories. Known item to include: the ledger picker's "⋯" always visible while `ListRow` shows
  it only on hover or focus.
- Update `README.md` to the current state of the app (asked by the user on 13/11/2026): what it does,
  how to build and run it, the test commands, and where the docs live.
- Study GnuCash's statement import (asked by the user on 13/11/2026): which formats it reads (OFX/QFX,
  QIF, CSV with column mapping, MT940/MT942, aqbanking sources), how it matches imported lines to
  existing transactions and accounts (Bayesian matching, duplicate detection), and list the features
  worth bringing here for wider compatibility, as candidate stories for the importers.
- English UI translation (asked by the user on 13/11/2026): an `en` locale in Paraglide next to
  PT-BR, a language setting, and number and date formats that follow the locale. To decide: where
  the choice lives (machine or ledger) and how the design system vocabulary ("livro", "Gastei") reads
  in English.
- Other currencies, starting with USD (asked by the user on 13/11/2026). Today money is BRL only. To
  decide: currency per account or per ledger, how transfers between currencies are recorded
  (exchange rate, the double-entry trading-account pattern), how reports and net worth convert, and
  formatting (`Intl.NumberFormat` with the currency).
