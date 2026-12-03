# Tables and density

Rules for the work surfaces: account register, import review, tags, rules and card statements.

## Two densities

| | Wide screens | Work screens |
|---|---|---|
| Examples | Home, ledger picker, reports, dialogs | register, import, tags, rules |
| Sidebar | the same in both: full (`size-sidebar`) or collapsed (`size-rail`), by the user's choice (button at the foot of the bar or Ctrl+B), never by the screen | same |
| Container | several cards, gap `space-4` | one card with the table, padding 12–16px |
| Row | 36–42px | `size-row` (32px) |
| Text | 14px | 13px; header 12/700 |

## Table

- No zebra stripes, no vertical lines, no dividers between rows. Separation by group (`fp-group`: label on the left, thin line, summary on the right).
- Column order in the register: selection, date, description, payee, category and tags, status, amount, balance. In the import: selection, date, statement text (mono), payee, category, origin, status, amount.
- Weights: description 600 in `ink`; date and payee in `ink-muted`; amount 800; balance 600 in `ink-muted`.
- Widths: date 44–46px, status 18px, amount and balance 88–92px, category 150–184px; the description takes the rest and truncates.
- States: hover `surface-hover`; selected `accent-soft`; focus `inset 2px focus-ring`; forecast `forecast-soft`; ignored faded and struck through.
- Per-row actions: see Row actions, below.

## Selection and batch

- Two or more rows selected: the BatchBar appears with count and total. One row: the details panel.
- The selection total is always visible while there is a selection.
- Shift+click or Shift+↑↓ extends; Ctrl+A selects what is filtered (never what the filter hides).

## Filters

- One row of filters above the table (FilterBar): in the row, only the most used (search and period); the others in a "Filtros" button that opens a panel. Each panel filter that is on becomes a pill in `accent-soft` with the value written and an ×; "Limpar filtros" appears when something is filtered.
- An option that takes effect immediately ("só sem tags", "incluir sem tags") is a Toggle; a checkbox is for choosing items (the accounts of a report).
- A filter that empties the list shows an EmptyState with "Limpar filtros".

## Perceived performance

- Virtualize above 200 rows; keep the header and groups fixed while scrolling.
- No spinners for local operations; the response is immediate.

## Row actions

- A row shows **one visible action** (the most likely: edit, "Histórico", "Definir valor") and the rest in a **"⋯"** menu (icon `ellipsis`, small IconButton with an `aria-label` that names the row: "Mais ações: Aluguel"). It is the Menu pattern with RowActions.
- In the menu, **deletion comes last**, after a separator, in `negative` and with an icon. Deletion never shares the neutral style of the others. If the caller lists out of order, the menu reorders.
- The actions appear **on hover and on focus** of the row, on the right; never hidden behind hover only, because keyboard users need to see them.
- If the most likely action changes with the state (unknown amount: "Definir valor" stays visible and "Marcar como realizado" moves down into the menu), that is fine, as long as there is still only one visible action.
- Keyboard: ↓ or ↑ on "⋯" opens the menu; ↑↓ move through the items; Esc closes and returns focus to "⋯"; Tab leaves.

## Do not repeat the default or show zero

- **The default is not information.** If almost every row says the same thing ("Todo mês" on every budget), write it on none: mark only the **exception** ("Só neste mês", in `warning`).
- **Zero does not appear as a secondary number.** "Previstos: R$ 0,00" disappears; the forecast appears only when above zero, together with "Restam" on the same line. Screen readers still get the full numbers.
- One badge per cell, and only what changes the user's decision.
- The month or period appears only once: not in text, in a native field and in a loose icon at the same time.

## One control per decision

- Each user decision has **one** control. Choosing a report's period is one selector (3, 6, 12, 24 months, all, custom), not a selector plus a row of buttons that choose the same window.
- A page notice (projection, queue, divergence) is **one** `fp-strip`, with a badge and a sentence, not a badge plus a sentence plus a pill.
- Segmented buttons (`fp-segment`) never wrap their text: each has the width of its text and uses `aria-pressed`. Inside a group row or a 30 px header, use `fp-segment--sm` (22 px buttons, 12 px text).
- The amount's label says the right date: "Hoje" only when the period ends today; otherwise, "Em 31/10/2026".
