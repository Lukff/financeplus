# Table

Dense table pattern for registers, import and tag management: 32px rows, grid columns, states by background and ring, amounts on the right.

**Markup:** `.fp-table[role=table]` with the `--cols` variable (the grid columns); rows `.fp-tr[role=row]` with `--head`, `--body`, `--selected`, `--focus`, `--forecast`, `--void` (duplicate or ignored) or `--total`; group separator `.fp-group` with label and summary; numeric cells `.fp-num` with `fp-amount`; raw bank statement text `.fp-raw`. The table sits inside a `fp-card fp-table-card` (no padding; header and rows with a 16px inset). HTML table (reports, installments): `table.fp-htable`. Svelte: `Table.svelte` takes `columns` (`{key, label, width, align}`), `rows`, `groupBy`, `selected` (Set, bind), `focusedId` (bind), a slot per cell; virtualize above 200 rows.

- Header: a band in `line` with the height of a control (`size-control`, 36px), edge to edge of the card (the card's top corners clip it); text 12/700 in `ink-muted`. `line` and not `surface-sunken`: the latter has the tone of the page background and the top of the card would disappear. No line under the header or between rows. In the HTML table the band has rounded corners.
- A table that does not scroll: the header row goes directly in the table, without `.fp-table-head` (which would reserve the scrollbar and misalign the fractional columns).
- A table that scrolls inside the card: the header (`.fp-table-head`) stays outside the scroll and reserves the scrollbar space (`scrollbar-gutter: stable`); the body (`.fp-table-scroll`) has a thin, inset scrollbar, away from the rounded corners.
- Height `size-row` (32px), header 36px, no zebra stripes and no lines between cells: hierarchy comes from weight (description 600, date and payee in `ink-muted`) and from alignment.
- Hover `surface-hover`, selected `accent-soft`, keyboard focus `inset 2px focus-ring`. Selected and focused can coexist.
- An entry created by a schedule carries, after the description, an `accent` badge with only the schedule icon (name in the tooltip), which opens the schedule; in the details, the same badge comes with the name.
- Forecasts sit in a collapsible group ("Previstos · 3 de 36 · ainda não entram no saldo") at the top of the table, above the "Lançamentos" group: a `fp-segment--sm` in the group header, only with the group open, chooses the period ("Próximo mês", "3 meses", "6 meses", "Tudo"), counted from today; overdue ones always appear. The forecast row uses the same columns, in `ink-muted`; the status column always shows the dashed clock, which is the "Marcar como realizado" button; an amount not yet defined is the "Definir valor" link in the amount cell; pencil and "⋯" appear on hover as on any row.
- No column stays empty waiting for hover, and no primary button goes inside a row.
- Status is an 18px icon column with `aria-label`: ✓ cleared, ✓ in a `positive` circle reconciled, dashed clock forecast, empty not reconciled.
- Keyboard: ↑↓ or J/K move focus, Space selects, Shift+↑↓ extends, Enter opens the panel, E edits the cell, Esc clears.
- Long columns truncate with an ellipsis and show the full text in `title`.
- Row actions: one visible action and the rest in the "⋯" menu (components Menu and RowActions), with deletion last; see Tables and density.
- Tags on the row: the chip of the first tag and, if there are others, a `+N` (`fp-chip--more`) with the list in `title` and in the accessible name. Never a row of chips that pushes the description.
- Configuration lists (schedules, limits, suggestions) use the same table, with the tab's action in the page header. A screen that only sets values (limits) does not track them: each row leads to the filtered report ("Ver gastos ›").
