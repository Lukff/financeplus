# MetricCard

Summary card for wide screens: a label, a big number and a context line; it also serves for small lists of pending items.

**Markup:** `section.fp-card.fp-metric` with `aria-label` > `.fp-card-label` + `.fp-metric-value` + `.fp-metric-sub` (with `.fp-delta`). Svelte: props `label`, `value` (centavos or text), `delta` (`{value, tone: 'up-good' | 'bad' | 'neutral', caption}`), slot for extra content.

- One number per card. If you need two ("Entrou" and "Saiu"), use rows with an arrow icon and the amount right-aligned.
- The delta says the direction with arrow and sign and the period in text ("desde 30/09"). Green only when the direction is good for the user; spending going up is neutral or `bad`.
- Net worth on Home uses `text-display`. The numbers of the other cards are **22px** (28px line, 800, tracking -0.01em): three numbers of the same size side by side in "Neste mês" (with an arrow on "Sobrou" and "Faltou"), which stack together when the card gets narrow.
- Pending-item cards carry counters with the status tone and lead straight to the filtered list.
- Only on wide screens (Home, reports). Work screens show numbers in the header, without a card.
