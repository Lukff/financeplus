# MoneyInput

Amount field in reais with the direction ("Saída" or "Entrada") explicit next to it, entry by centavos and tabular figures right-aligned.

**Markup:** `.fp-control.fp-money` > `.fp-sign` (two buttons with `aria-pressed`) + `.fp-affix` "R$" + `input.fp-input.fp-input--num` with `inputmode="decimal"`. In tables and in batch editing, the compact version is `.fp-control` without `.fp-money` and without `.fp-sign`. Svelte: props `value` (number in centavos, bind), `direction` (`out` | `in`, bind), `showDirection` (bool), `label`, `error`, `size` (`md` | `lg`).

- The user types digits only; the field forms `287,43` from right to left and places the thousands separator by itself (`9.200,00`).
- `−` and `+` switch the direction without taking focus away; pasting "R$ 1.234,56" or "1234.56" works.
- In the simple forms ("Gastei", "Recebi") the direction comes already set and the selector can be hidden; it appears in the generic entry and when editing splits.
- Inflow shows the number in `positive`; outflow in `ink`. The sign never depends on color alone: the selector says "Saída" or "Entrada".
- Zero, empty and more than two decimal places are errors with a message.

Never ask the user to type the sign or to choose debit and credit.

**Sizes.** `lg` is the main amount of a dialog ("Quanto", "Valor", "Limite do mês"): the 52px `.fp-money` box with the number in `text-amount-lg` (30/36, 800). The CSS already provides that size in `.fp-money .fp-input`. `md` is the ordinary field, for secondary amounts such as the opening balance in the new account dialog. One `lg` per dialog; see Creation dialogs.
