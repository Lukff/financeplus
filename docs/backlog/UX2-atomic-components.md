# UX2: Atomic components

> Track archived from [`backlog.md`](../backlog.md). Stories UX2-S1 to UX2-S5 are done; the user checked Contas, Início and a list screen in the real window (definition of done met, 13/11/2026).
> Story IDs stay valid.

Screens build rows, amounts, badges and card heads by hand with `fp-*` classes and local CSS (about 200 uses in
43 files), so the same element drifts from screen to screen and a layout fix has to be repeated. UX2 moves
those patterns into components that map one to one to Pomar classes; screens compose, components style.
Visible behavior does not change, except where a story says so. Agreed with the user on 12/11/2026.

### UX2-S1: `Amount` and `Badge` atoms

**As a** developer, **I want** one component for an amount and one for a badge **so that** sign, liability
reading and tones are decided in one place.

**Acceptance criteria:**
- [x] `Amount.svelte`: centavos in, `formatBRL` with `−`, sizes in the Pomar bundle only (none, `md`, `lg`; there is no `sm` class),
  optional liability reading through `lib/liability.ts`, muted variant.
- [x] `Badge.svelte`: closed tone set from the Pomar (no new variants), optional `href` (renders a link).
- [x] Both shown in `DevComponents`; Vitest for the props that change the output.
- [x] Accounts uses them (first consumer); no visible change.

### UX2-S2: `ListRow` and `AccountRow` (fixes the Contas narrow-window bug)

**As a** user, **I want** account rows to keep the amount on the same line as the name **so that**
Contas reads well in a narrow window.

**Acceptance criteria:**
- [x] `ListRow.svelte` with three slots: start (tile and name, the name truncates first), middle (badges),
  end (amount, one visible action, `RowActions`). The end block never wraps.
- [x] `AccountRow.svelte` on top of it: pencil visible; "Ajustar saldo inicial" moves into the row menu.
- [x] Checked in the real window at about 1440 px with "16 a revisar" and card rows ("a pagar").
- [x] Specs that clicked "Ajustar saldo inicial" open it through the menu.

### UX2-S3: `CardHeader` and `Metric`

- [x] One card head (title, total or action, "Expandir") and one metric block (label, amount, change),
  used by Início and Relatórios.
  `CardHeader.svelte` (title, heading level, subtitle, `aside` slot) and `Metric.svelte` (label, `Amount`, sizes display/lg/kpi, tone, caption and label-extra slots, `dl` mode) are in `DevComponents`. Pending: the real-window check of Início and Relatórios.

### UX2-S4: Move the remaining lists to `ListRow`

- [x] Every list that is a row list uses `ListRow`; amounts and badges everywhere use `Amount` and `Badge`.
  Pending: the real-window check.
  - Moved to `ListRow`: Agendados (due and schedule lists), Sugestões de agendamento (found and dismissed), "Próximas contas" on Início, Tags (tree rows, `as="div"` inside the nested `li`).
  - Left as they are, with amounts and badges moved to the atoms: Faturas (accordion heads and table-like statement rows; the plan badge stays a `button.fp-badge` because `Badge` has no button form), Importações (two real tables), Revisão (selectable grid with inline editing), Regras (multi-line cards with six controls and a wrap layout, not a one-line row), Favorecidos (two real tables, no badges or amounts, so nothing to change).
  - `ListRow` gained `as` (`li` or `div`); `Amount` gained `text` (verbatim text such as "~ R$ 10,00" or "a definir") and `tone` (`income`/`transfer`) for values not read through an account.

### UX2-S5: Guard against hand-built elements

- [x] A test fails when a file in `screens/` uses `fp-amount`, `fp-badge` or `fp-acc` directly (`lib/design-guard.test.ts`, with a short allowlist of reasoned exceptions).
- [x] `technical-decisions.md` records the rule "screens compose, components style".

### UX2 definition of done

The five stories are done, the guard passes, the full E2E suite passes and the user checks Contas, Início
and one list screen in the real window.
