# UX4: Layout consistency review

> Track archived from [`backlog.md`](../backlog.md). Stories UX4-S1 to UX4-S10 are done; the user ran the real-window pass and approved UX4 (definition of done met, 14/11/2026). Story IDs (for example `UX4-S1`) stay valid.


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

Done 13/11/2026: [UX4 findings](../ux4-findings.md), 32 findings in 8 families, ranked for UX4-S3. The census used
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

Proposal 13/11/2026: [UX4 patterns](../ux4-patterns.md). Decided with the user the same day: page intros move
to a help icon next to the title; on an empty screen the primary action lives only in the empty state; every
dialog has × plus a Cancelar footer; transaction details say "Saiu de / Foi para" (Débito / Crédito only in
"Editar partes"). The rest restates Pomar rules the screens had drifted from.

### UX4 waves: what every story includes

Each wave (UX4-S4 to UX4-S9) delivers its components in `lib/components` and in `DevComponents`; migrates
every screen of its family; tightens the design guard (budgets lowered with `GUARD_WRITE=1`, structural
`fp-*` classes of the family banned in `screens/`); updates the Pomar artifact and re-vendors what changed;
records the rule in `docs/decisions/frontend.md`; and updates the affected E2E. Patterns:
[UX4 patterns](../ux4-patterns.md). Worst screens first (`ImportFlow`, `Register`).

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

Done: the user ran the real-window pass and approved UX4 on 14/11/2026.
