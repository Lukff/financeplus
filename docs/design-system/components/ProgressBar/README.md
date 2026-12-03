# ProgressBar

> **Replaced by SpendRow (UX3, 13/11/2026).** The app no longer uses this component for budgets; it stays here as a historical reference.

Budget usage bar per tag, with normal, near the limit (90% or more) and over states, and an optional projection to the end of the month.

**Markup:** `.fp-budget` (+ `--near` or `--over`) > `.fp-budget-head` (TagChip + `.fp-budget-status`) + `.fp-bar[role=progressbar]` > `.fp-bar-projection` (optional) and `.fp-bar-fill`. Svelte: props `tag`, `spent`, `limit` (centavos), `projected` (optional), `period` ("out/2026").

- Normal: `accent` fill, text "Sobram R$ 319,80 · 82%" in `ink-muted`.
- Near (90% to 100%): `warning`, text in `warning` and weight 700.
- Over: full bar in `negative`, "Acima" badge and "Passou R$ 112,40 · 122%". The text always says the state, color only reinforces.
- Projection: 45° stripes of the same color at 45% opacity, plus a text hint ("No ritmo atual, termina o mês em 96%").
- The bar is 8px with a rounded end; do not put numbers inside it.
