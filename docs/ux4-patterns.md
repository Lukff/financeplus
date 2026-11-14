# UX4 patterns: one pattern per element family

> Output of UX4-S3 ([backlog](backlog/UX4-layout-consistency.md), *UX4: Layout consistency review*), 13/11/2026, from the
> [findings](ux4-findings.md). **Status: approved by the user on 13/11/2026; stories UX4-S4 to UX4-S9 in the backlog.** Once approved, the rules
> move to `docs/decisions/frontend.md` and the Pomar as each wave lands, and this file keeps the plan.

Many findings were already decided by the Pomar and the app had drifted from it: the back button and the
actions sit on the title row (*Page*), filters are one row above the table (*Tabelas e densidade*), a row shows
one visible action plus "⋯" (*Ações da linha*), tags in a row are one chip plus "+N" (*Table*), work screens use
one card with the table (*Tabelas e densidade*). Those patterns are restated below; what was new was decided
with the user on 13/11/2026 (marked **decided**).

## Atomic map

Screens compose; components style (`docs/decisions/frontend.md`). **New** components are in bold.

| Level | Components |
|---|---|
| Atoms | Button, IconButton, Amount, Badge, TagChip, **TextLink**, **Switch**, **DateInput**, **HelpTip** |
| Molecules | **Field** (label + control + hint/error), TextField, MoneyInput, Select, PayeeField, TagPicker, Segment, **OptionGrid**, RowActions, Menu, ListRow, SpendRow, CardHeader, Metric |
| Organisms | **PageHead**, **FilterBar** (replaces ReportFilterBar), **Table**, **Section**, **Card**, EmptyState, Dialog, Sidebar |

## 1. Page head (A1–A4, E3, G2)

- **PageHead** organism: one row with the title (`h1`, `text-title-2`) at the left and the actions at the
  right: secondary actions, then the primary action. On inner screens a back link sits above the title
  ("← Contas"; changed with the user on 13/11/2026 from an icon among the actions). A second line under the title is allowed for one figure (the register balance).
- **Intro text: in a HelpTip (decided).** A `circle-help` IconButton next to the title opens a popover with
  the explanation; no intro paragraph on the page. Each tab of a screen may have its own.
- **Primary action on an empty screen (decided):** it leaves the page head and lives only in the EmptyState;
  with data it returns to the page head.
- Long titles stay on one line and truncate with "…" (full text in `title` and in the accessible name).
- Tabs (PageTabs) come right under the page head; view options (Contas: hidden and closed, advanced mode)
  are a "Exibir" menu in the page head, not a row of checkboxes.
- Início: "Personalizar" moves to the page head.

## 2. Filters and fields (D1–D7)

- **Field** molecule: label above (`text-label`), one control, hint or error below. Every control in a Field
  has the same height (`size-control`, 36 px) and radius (`radius-md`); TextField, MoneyInput, Select,
  PayeeField, TagPicker and DateInput all follow it. Select text is left aligned.
- **DateInput** atom (Pomar DateInput) replaces the native date input everywhere.
- **FilterBar** organism: one row above the list, as the Pomar says: search, period, then the other filters
  in a "Filtros" popover; filters that are on become pills (`accent-soft`) with the value written and an ×;
  "Limpar filtros". Register, A revisar and Relatórios use it; the saved report filters live in it.
- **Switch** atom for options that apply at once (Pomar Toggle); a checkbox selects items or sits in a form
  with Salvar (Pomar Checkbox).
- Choosing one of a few short options: **Segment**, each button as wide as its text (Pomar rule; Configurações
  stops stretching it). Choosing among many options with an icon or a hint (account type): **OptionGrid**.

## 3. Lists, rows and tables (C1–C5, B2)

- **Table** organism (Pomar Table): `size-row` 32 px rows, header 28 px, column widths from the Pomar (date
  44–46, value 88–92, tags 150–184, description takes the rest and truncates), tags as the first chip plus
  "+N". Register and A revisar use the same Table; A revisar adds its columns (origin) instead of stacking
  three lines per row.
- Row actions: one visible action plus "⋯" on hover and focus, everywhere (Contas, Tags, A revisar, Faturas,
  Regras).
- A row that must adapt to its width uses a container query on its list (Faturas: the date range hides
  below a width, the month stays on one line).
- Work screens (register, import, tags, rules, statements): **one card with the list**; Faturas groups its
  statements as rows of one card (open, upcoming, closed as groups), not one card per statement. Wide
  screens (Início, Relatórios, Configurações): several cards.
- Meta columns (counts, amounts) align at the end of the row.

## 4. Buttons, links and wording (E1, E2, E4)

- Button sizes: `md` (36 px) by default; `sm` (30 px) only inside a card head, a row, a filter bar or a
  popover; `lg` only for the main action of a creation dialog. One primary per area (Pomar).
- **TextLink** atom: accent color, underline on hover and focus only; no browser-default link.
- Wording: budgets are "limites" (UX3): "+ Novo limite", "Nenhum limite neste mês".

## 5. Cards and section titles (B1, B3, A6, G1)

- **Card** organism with two paddings only: `wide` (cards of wide screens, 20 px) and `work` (the list card of
  work screens, 12 px, per the Pomar). No other card padding in screens.
- **Section** organism: a section title is always `h2` with `text-title-3`; inside a card, CardHeader with
  `h3` (or `h2` when the card is the section). The heading order follows the page.
- No accent border on a card (the open statement uses its badge, as the others do).
- Every "nothing here" text is an EmptyState (compact variant inside a section).

## 6. Dialogs (F1, F2)

- **Close (decided):** every dialog has × in the head and a footer with Cancelar (`quiet`) and the action at
  the right; Esc and × cancel. Creation dialogs may add a note at the left of the footer.
- **Wording (decided):** transaction details use "Saiu de / Foi para"; "Débito / Crédito" only after
  "Editar partes" (the advanced splits section).

## Component inventory

| Component | Decision |
|---|---|
| ReportFilterBar | **Merge** into FilterBar |
| CardHeader | Keep; titles follow the Section rule |
| EmptyState | **Change**: compact variant; owns the primary action of an empty screen |
| Dialog | **Change**: × always, footer Cancelar + action |
| Select, TextField, MoneyInput, PayeeField, TagPicker | **Change**: one height and radius through Field |
| Button | **Change**: size rule above |
| PageTabs, ListRow, SpendRow, Amount, Badge, TagChip, RowActions, Menu, Metric | Keep |
| PageHead, HelpTip, Field, DateInput, FilterBar, Switch, Table, Section, Card, TextLink, OptionGrid | **New** |

**Pomar changes** (made and re-vendored in each wave): new cards for the new components; Page gets the
action order, HelpTip and the empty-screen rule; Dialog gets the × rule; Button gets the size rule; densidade
gets Field heights, FilterBar and Switch vs checkbox.

## Waves (ranked by severity × screens; one story each)

1. **UX4-S4 Fields and filters:** Field, DateInput, Switch, FilterBar; register, A revisar, Relatórios, the
   dialogs' fields.
2. **UX4-S5 Page head:** PageHead, HelpTip, empty-screen rule, "Exibir" menu; every screen.
3. **UX4-S6 Tables and rows:** Table, row actions, container query; register, A revisar, Tags, Regras, Faturas.
4. **UX4-S7 Buttons, links and wording:** size rule, TextLink, "limite".
5. **UX4-S8 Cards and sections:** Card, Section, EmptyState compact; every screen.
6. **UX4-S9 Dialogs:** × and footer, "Saiu de / Foi para"; every dialog.

Each wave: the components (shown in DevComponents), every screen of the family migrated, the design guard
tightened (budgets lowered, structural `fp-*` classes of the family banned in screens), the Pomar updated and
re-vendored, the affected E2E updated. Left for later (backlog): D5 beyond Configurações, G2 details, H2, H3.
