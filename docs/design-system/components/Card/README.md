# Card

The white surface that groups a block of the screen. Two paddings, nothing in between: `wide` (20px, `space-5`) on wide screens (Home, settings, sync) and `work` (12px, `space-3`) around work lists and forms (accounts, tags, rules, card statements). A table goes in a `fp-table-card`, without padding.

**Markup:** `div.fp-card` with `fp-card--wide` or `fp-card--work`; `fp-card--center` for a card that only holds an EmptyState. Svelte: `Card.svelte` with `pad` (`wide` | `work` | `none`), `center` and `as` (`div` | `section`).

- Cards side by side as in a dashboard go in a grid (see CardGrid), which sets width and height.
- No colored border: the card separates from the background by the `shadow-card` shadow; emphasis is the job of a badge or of text.
- A list of items is one card with rows, never one card per item.
- No shadow inside a card and no card inside a card.
