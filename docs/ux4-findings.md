# UX4 findings: layout consistency

> Output of UX4-S2 ([backlog](backlog/UX4-layout-consistency.md), *UX4: Layout consistency review*), 13/11/2026. Input for UX4-S3
> (one pattern per family). Each finding names its element family, the screens, what differs, the rule it
> breaks (a Pomar rule or a decision in `docs/decisions/`) or **Q** when no rule decides it (a question for the
> user), severity (**H** high, **M** medium, **L** low) and how many screens it touches.

## How it was measured

- **Static inventory** of `frontend/src/screens` and `lib/components`: `<style>` lines, re-declared selectors,
  raw values and `fp-*` classes per file (the numbers of the design guard, UX4-S1).
- **Computed-style census** on the mock build (Playwright, bundled Chromium): 23 views (17 screens and tabs,
  the register, the card statements and 3 dialogs) at 960 and 1280 px, with an empty livro and with a
  synthetic seed (5 accounts with a long name, 11 tags in trees, about 60 entries over 6 months, a large
  negative balance). Per element family: font size and weight, line height, padding, gap, height, radius,
  margins. One screenshot per view at 960 px, light theme.
- Scripts and raw output stay in `local/ux-review/` (git-ignored); nothing here comes from real data.

**Not covered yet:** dark theme (only where a finding needs it, in UX4-S3); the real window; screens whose
data the mock seed cannot create (budgets with limits, schedules, statement payments, import history, rules,
payees, sync with a folder), which were seen empty only; dialogs other than quick entry, new account and
transaction details.

## Headline numbers

| What | Variants found |
|---|---|
| Card padding and inner gap | 8 (18/20 px is the common one; 32/24, 8, 0; gap 0, 8, 12, 16 px) |
| Text fields and selects (height × radius) | 15 (heights 28, 30, 34, 36, 40, 52 px; radius 8, 10, 14 px) |
| Buttons | 2 sizes mixed on the same screens (36 px / radius 10, 30 px / radius 8), plus a 42 px Salvar |
| Section titles | h3 at 16 px on 24 views, h2 at 15 px on 10: the lower level is the larger one |
| Raw font sizes in `<style>` | 59 declarations; off-scale sizes 11.5, 12.5 and 13.5 px in 11 files |
| Raw gaps and paddings | about 70 (2, 4, 6, 10 px next to the `space-*` tokens) |

What is already consistent: page container and title (21 px / 800 at the same x on every screen), page tabs,
badges, chips, the empty state component, dialog shell and title, tag colors.

## Findings by family

### A. Page and page head

| Id | Screens | What differs | Rule | Sev | Screens |
|---|---|---|---|---|---|
| A1 | Register, Importar, Faturas | "Back" is in three places: first item of the action row (Register), alone at the right of the title (Importar), right of the title before a secondary button (Faturas). | Q | M | 3 |
| A2 | Contas, Planejar (both tabs), Organizar, Register | The primary action sits in a different place each time: own row at the left under the view toggles (Contas), own row at the right above the intro (Planejar, Organizar), own row at the left under the secondary actions (Register). | Q | H | 5 |
| A3 | Planejar, Organizar, Importar, Sync, Contas | The page intro is below the action (Planejar, Organizar), above the content (Importar), inside a card (Sync) or missing (Contas). | Q | M | 5 |
| A4 | Register, Faturas | A long account name wraps the title to two lines and pushes the balance and actions down; no truncation rule for titles. | Q | M | 2 |
| A5 | Sync | Cards are narrower (about 560 px) than every other page at the same window. | Page layout decision (`work`/`wide`) | L | 1 |
| A6 | 24 views | Section titles: h3 is 16 px and h2 is 15 px; the larger text has the lower heading level, and the same kind of title uses h2 on some screens and h3 on others. | Pomar type scale; heading order (a11y) | M | 24 |

### B. Cards and sections

| Id | Screens | What differs | Rule | Sev | Screens |
|---|---|---|---|---|---|
| B1 | All | Card padding and gap have 8 combinations; the drop zone, the ledger picker and the review table each have their own. | Pomar density (`densidade.md`) | M | 12 |
| B2 | Contas, Tags vs Faturas, Configurações | A list is one card with rows (Contas, Tags) or one card per item (Faturas, Configurações). | Q | M | 4 |
| B3 | Faturas | The open statement is the only card in the app with an accent border. | Q | L | 1 |

### C. Lists, rows and tables

| Id | Screens | What differs | Rule | Sev | Screens |
|---|---|---|---|---|---|
| C1 | Faturas | At 960 px the statement row wraps the month and the date range to three or four lines; the row does not adapt to its width. | Window floor 960 px (`@container`) | H | 1 |
| C2 | Register | Description and tag columns truncate ("Pagamento de …", "al… restaura…") while the row has free space at the right. | Q (column widths) | H | 1 |
| C3 | Contas, Tags, A revisar | Row actions differ: pencil + ⋯ on hover (Contas), + and pencil on hover (Tags), "Adicionar tags" + ⋯ always visible (A revisar). | UX1 row actions decision | M | 3 |
| C4 | A revisar vs Register | The same entries are 32 px rows in the register and 75–100 px three-line rows in A revisar (account path link and button under the description). | Q | M | 2 |
| C5 | Tags | The count column floats mid-row instead of aligning at the end like amounts in Contas. | Q | L | 1 |

### D. Filters, forms and controls

| Id | Screens | What differs | Rule | Sev | Screens |
|---|---|---|---|---|---|
| D1 | Register, A revisar, Relatórios | Three filter layouts: labels above in three rows (Register), a three-column grid that leaves "Até" alone on a row (A revisar), a filter card with selects, a switch and saved filters (Relatórios). | Q | H | 3+ |
| D2 | Register, Relatórios, dialogs | Fields side by side have different heights and radii (select 40 px, text 36 px, date 30 px; Tags picker, select and payee field each look different in the same row). | Pomar TextField / Select | H | 6 |
| D3 | Register, A revisar | Dates use the browser's native input (dd/mm/yyyy and its icon) instead of the Pomar DateInput. | Pomar DateInput | M | 2 |
| D4 | Relatórios › Gastos, Contas | On/off options are a switch ("Incluir lançamentos sem tags") and a checkbox ("Mostrar limites") on the same screen; Contas uses checkboxes for view options. UX3-S2 asked for a switch. | Pomar Toggle; UX3-S2 | M | 2 |
| D5 | Configurações, quick entry, new account | Picking one option has three looks: full-width segment, compact segment, and a grid of outlined buttons. | Q | L | 3 |
| D6 | Nova conta | The amount field is narrower than the name field above it (right edges differ). | Layout bug | L | 1 |
| D7 | Relatórios | "Filtros salvos" centers its text; every other select is left aligned. | Pomar Select | L | 1 |

### E. Buttons, links and wording

| Id | Screens | What differs | Rule | Sev | Screens |
|---|---|---|---|---|---|
| E1 | Início, Relatórios, Configurações, dialogs | 36 px and 30 px buttons mixed on the same screen without a rule for when each is used; quick entry Salvar is 42 px with radius 14. | Pomar Button sizes | M | 7 |
| E2 | A revisar | "Regras" is a browser-default blue underlined link; the account path under each row is also an underlined link. | Pomar link color (accent) | M | 1 |
| E3 | Planejar (Contas fixas, Orçamento) | The empty state repeats the primary button that is already above it. | Q | L | 2 |
| E4 | Planejar › Orçamento | The button says "Novo orçamento" and the empty state "Nenhum orçamento"; UX3-S5 named it "+ Novo limite" and the rest of UX3 says "limite". | UX3-S5 vocabulary | M | 1 |

### F. Dialogs

| Id | Screens | What differs | Rule | Sev | Screens |
|---|---|---|---|---|---|
| F1 | Quick entry, Nova conta, transaction details | Closing differs: × in the head (quick entry, details) or none (new account); footers are hint + large Salvar, Cancelar + primary, or Fechar + primary. | Pomar Dialog | M | 3 |
| F2 | Transaction details | Shows "Partes do lançamento" with "Débito" / "Crédito" outside an advanced section. | AGENTS.md vocabulary (accounting terms only in the advanced splits section); Q whether this view counts as advanced | M | 1 |

### G. Empty states and Início

| Id | Screens | What differs | Rule | Sev | Screens |
|---|---|---|---|---|---|
| G1 | Faturas | "Nada previsto para as próximas faturas" is plain text; other screens use the EmptyState component. | Q | L | 1 |
| G2 | Início | The chart card subtitle wraps ("Últimos 6 / meses") beside its actions, and "Personalizar" floats between card rows. | Q | M | 1 |

### H. Values in code (static)

| Id | Where | What | Rule | Sev | Files |
|---|---|---|---|---|---|
| H1 | 50 files | Font sizes and weights set by hand instead of the `text-*` classes; off-scale sizes 11.5, 12.5, 13.5 px. | Pomar type scale | M | 50 |
| H2 | about 40 files | Gaps and paddings of 2, 4, 6, 10 px next to `space-*` tokens. | Pomar spacing tokens | L | 40 |
| H3 | 2 files | `var(--radius-md, 8px)` fallbacks duplicate the token value. | Tokens | L | 2 |

## T3 cases

- **Empty state not centered in its card:** centered on every empty view seen (Planejar, Orçamento, Importar,
  Histórico, Regras, Favorecidos, Início and Contas of an empty livro). Kept as a layout assertion in the UX4
  definition of done.
- **Register list squeezed by forecasts above it:** not reproducible in the mock (no schedules to seed); stays
  as the "main list in view with long content" assertion of the definition of done.

## Usability and accessibility notes (outside UX4)

- A6 also breaks the heading order for screen readers.
- C4 and D1: the review and the register answer the same task with different layouts.
- Logged here so they are not lost; they become backlog items of their own if UX4-S3 does not absorb them.

## Families ranked for UX4-S3 (severity × screens)

1. **Filters and form fields** (D1, D2, D3, D4, D7, D6): the most visible drift; three layouts and 15 field variants.
2. **Page head** (A1, A2, A3, A4): one place for back, primary action, intro and long titles.
3. **Lists, rows and tables** (C1–C5): row actions, column widths, adapting rows (container queries).
4. **Buttons and links** (E1, E2, E4): sizes with a rule, accent links, UX3 wording.
5. **Cards and section titles** (B1, B2, A6): one card padding, one section title, list-in-a-card rule.
6. **Dialogs** (F1, F2): one close and footer pattern; F2 needs a decision on wording.

Left for later: B3, C5, D5, E3, G1, G2, H2, H3 and A5 (low or single-screen).
