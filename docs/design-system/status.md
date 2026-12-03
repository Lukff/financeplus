# Badges and status

Every product status has a fixed badge: tone, icon and word. Use Badge with the ready-made status; do not invent per-screen variations.

| Status | Tone | Icon (Lucide) | Text | Where it appears |
|---|---|---|---|---|
| Uncategorized | warning, dashed | `tag` | "Sem categoria" | register, import, review list |
| Forecast | forecast, outline | dashed `clock` | "Previsto" | register, upcoming due dates, cash flow |
| Reconciled | positive | `circle-check` | "Conciliado" | status column, panel |
| Cleared | neutral | `check` | "Compensado" | status column, panel |
| Not reconciled | — | none | (empty cell) | status column |
| Duplicate | neutral, faded row | `copy` | "Duplicada · fica de fora" | import |
| Suggestion | neutral; warning below 80% | `lightbulb` | "Sugestão 92%" | import, quick entry |
| Rule | neutral | `zap` | "Regra" | import |
| Corrected | accent | `pencil` | "Você corrigiu" | import (triggers the rule prompt) |
| Matches a forecast | forecast, dashed | `link` | "Parcela prevista da geladeira" | import |
| Installment | neutral | none | **3/10** "parcela" | register, card statements, import |
| Overdue | negative | `triangle-alert` | "Atrasada" | upcoming due dates, Home |
| Over budget | negative | `arrow-up-right` | "Acima do orçamento" | budgets, Home |
| Card statement closed / open | neutral | none | "Fatura fechada" | accounts, upcoming due dates |

## Rules

- Icon and word always together. In the table's status column (18px), the icon stands alone, but with `aria-label` and `title`.
- Dashed means "not yet defined": missing a category, has not happened yet, is still to be matched.
- Red (`negative`) only for what asks for action now. If nothing needs to be done, it is not red.
- One badge per cell in tables; the others go to the details panel.
- Suggestion confidence: 80% or more in a neutral tone; below 80% in `warning`, and it enters the "Baixa confiança" filter.
- Counters (`fp-count`, filter tabs) inherit the tone of the status they count: uncategorized in `warning`, forecasts in `forecast`.
