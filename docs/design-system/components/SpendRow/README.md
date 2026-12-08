# SpendRow

The spending of a tag, with or without a limit: the same row on Home ("Gastos do mês"), "Relatórios › Gastos" and wherever else spending by tag appears. Replaces ProgressBar.

**Markup:** `.spend` (+ `--sub` for a subtag) > `.row` (a button when it opens the detail) > `.top` (dot, name, `Amount`, note) + `.track` (+ `--limit`) > `.fill--plain|within|near|over`. Svelte: props `label`, `value`, `limit` (centavos or null), `largest` (largest value in the list), `color` (color of the tag's slot), `sub`, `onselect`, `action` ("+ Definir limite" snippet), `children` (subtags), `shared`, `description`, `onactive` (below).

- **No limit:** 6px bar in the tag color, proportional to the largest value in the list (minimum 2%), no track. Empty note.
- **Within** (below 80% of the limit): `surface-sunken` track, `positive` fill, note "de R$ 800,00" in `ink-muted`.
- **Near** (80% to 100%, the same threshold as the budget in the core): fill and note in `warning`, weight 700, "restam R$ 50,00".
- **Over:** full bar in `negative`, note "R$ 112,40 acima" in `negative`, weight 700.
- The text always says the state; color only reinforces. The row's accessible label says everything ("alimentação: R$ 682,40 de R$ 800,00, perto do limite, restam R$ 117,60").
- **Subtag:** inside the parent tag's row, indented, name 13/600 in `ink-muted`, no dot and no bar; shows its own limit when it has one.
- **"+ Definir limite":** on a tag without a limit, appears on hover and focus (always visible without hover) and opens the same limit dialog as "Planejar › Orçamento".
- **List order:** over, near, within and, after a divider, the tags without a limit by amount. Text summary at the top ("1 limite estourado · 1 perto").
- Limits only appear when the period is one month; in longer periods the row is plain spending, and the limit over time lives in "Mês a mês" (dashed stepped line).
- A clickable row says where it leads, at the end: `›` (`chevron-right`) when it opens the tag, `↗` (`external-link`, the same as "Ver lançamentos") when it opens the register ("Direto em …", "Sem tags"). In `ink-muted`, `accent-ink` on hover and focus; the accessible name says the destination.
- **Compared with another row** (`shared`, centavos): where a list can count the same spending twice, pointing at or focusing a row dims every other bar and paints the part also in the chosen one; the amount reads "R$ X de R$ Y" and the limit note stays. The chosen row's `description` says what the others share with it. The click keeps its destination.
