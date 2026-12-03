# QuickEntry

Quick entry dialog, opened with N (or G, R, T, C to pick the type right away) from any screen, in the From → To model and without accounting terms.

**Markup:** `.fp-scrim` > `form.fp-dialog.fp-dialog--wide[role=dialog]` > title, `.fp-segment` (type), MoneyInput without a direction selector, description TextField, From → To row with Select and TagPicker, `.fp-quick` date shortcuts and actions. Svelte: props `open` (bind), `type` (`expense` | `income` | `transfer` | `card`), `defaults` (last account used, today's date); events `save`, `saveAndNew`.

- Focus opens on the amount. The Tab order follows the sentence: how much, what, from where, to where (or category), when.
- "Gastei": "Saiu de" (account) + "Categoria"; "Foi para" stays hidden and means Expenses.
- "Recebi": "Foi para" (account) + "Categoria" + optional "Veio de" (income source).
- "Transferi": "Saiu de" and "Foi para", both accounts; no category.
- "Cartão": "Cartão" + "Categoria" + "Parcelas" (1x to 24x). With installments, shows "10x de R$ 289,90 · primeira na fatura de nov" and creates the forecast entries.
- Forecast (new entry only): "Previsto" Switch right below the type ("Ainda não aconteceu. Entra nas projeções e no Início até você confirmar."). When on, "O valor é" appears (Segment `sm`: "sempre o mesmo", "uma estimativa", "ainda não sei"); "uma estimativa" changes the amount label to "Quanto (estimado)"; "ainda não sei" hides the amount and says it counts as zero. "Data" becomes "Data prevista" with "Em 1 semana", "Em 1 mês" and the date field; installments disappear; the footer says "Sem divisão avançada em previstos" and the button becomes "Salvar previsto". Applies to "Gastei", "Recebi" and "Transferi".
- The payee is suggested from the description; the category is suggested from the payee and shows the suggestion badge.
- Enter saves and closes; Ctrl+Enter saves and clears for the next one; Esc closes (asks for confirmation if something was typed).
