# CategoryBars

Standard chart of spending by category: a composition bar in fixed slot order and, below it, horizontal bars sorted by amount with label, amount and percentage in text.

**Markup:** a `fp-card` with a header (label and total in `fp-amount`), the composition in flex segments with a 2px gap (`space-0-5`) and a `role=table` list of grid rows (label with marker, bar, amount, %). Svelte: props `items` (`{tagId, label, slot, value}`), `total`, `period`, `selectedId` (bind); events `drill(tagId)` and `showTable`.

- Horizontal bars, never a pie: it compares better and fits a label. The donut only works for at most three slices.
- The composition follows the slot order (neighboring colors always the same, validated for color blindness); the list follows the amount.
- Uncategorized uses `tag-none` with 45° hatching and the "revisar" badge; categories beyond the first eight become "outras" in `tag-none`.
- Each row shows the amount in text: color identifies, the number informs. "Ver como tabela" always present.
- Hover on a bar shows a tooltip with amount, %, number of entries and change against the previous month. A click opens the subcategories in the side panel, which use the parent category's color.
- Grid and axes, when present, in `viz-grid` and `viz-axis`; bars 14px thick with a 4px end.
