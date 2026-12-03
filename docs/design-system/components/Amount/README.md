# Amount

Display of an amount in reais with sign, color and style that say the type of movement; the full rules are in the section Amounts and numbers.

**Markup:** `<span class="fp-amount">−287,43</span>` with the type modifier (`--income`, `--transfer`, `--forecast`, `--void`) and size modifier (`--display`, `--lg`, `--md`). In columns, add `fp-num`. Svelte: `Amount.svelte` with props `value` (centavos, signed from the account's point of view), `kind` (`expense` | `income` | `transfer` | `forecast`), `estimated`, `void`, `currency` (show "R$", default only outside tables), `size`. Always format with `Intl.NumberFormat('pt-BR')`.

- Sign always visible in registers: `−` (U+2212, never a hyphen) and `+`. Account balances and totals carry no sign when positive.
- Only income has color (`positive`). Expense stays in `ink`: the list of expenses does not become a red sea.
- Transfer in `ink-muted` and with the arrow chip on the row.
- Forecast in `forecast`; estimated gets "≈ " before the sign; with no amount yet, show "valor a definir".
- Duplicate or ignored: struck through and faded.
- Tabular figures always (`fp-tnum` is already in `.fp-amount`).
