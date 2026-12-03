# Amounts and numbers

How to show money on any screen. The Amount component implements these rules.

## Format

- Always `Intl.NumberFormat('pt-BR', { minimumFractionDigits: 2, maximumFractionDigits: 2 })`: `1.234,56`.
- "R$ " stays on standalone numbers (cards, panel, totals, dialogs). In table columns, the header says it is money and the cells carry only the number.
- The minus sign is `−` (U+2212). A hyphen misaligns and disappears in some fonts.
- Tabular figures always; amounts right-aligned in any column.

## Sign and color by type

| Type | Example | Sign | Color | Extra clue |
|---|---|---|---|---|
| Expense | `−287,43` | − | `ink` | category on the row |
| Income | `+9.200,00` | + | `positive` | the sign |
| Transfer | `−1.000,00` | according to the account | `ink-muted` | arrow chip "para Tesouro Selic" |
| Forecast | `−2.100,00` | accordingly | `forecast` | dashed clock, row in `forecast-soft` |
| Estimated forecast | `≈ −210,00` | accordingly | `forecast` | ≈ prefix |
| Forecast without an amount | "valor a definir" | — | `forecast` | text in place of the number |
| Ignored or duplicate | `−180,00` struck through | accordingly | `ink-muted` 60% | badge "Duplicada" |

- The sign is from the point of view of the open account: in the Nubank register, an expense goes out (−); in the card register, a purchase increases the card statement and also shows with − (it is money spent); a refund shows with +. Debt accounts have their own rules, in the section Amounts in debt accounts.
- Account balances and group totals carry no sign when positive. A negative checking account balance carries − and the text "no vermelho" next to it.
- Liabilities (card, loan) show the amount owed without a sign, with the word that gives the meaning: "a pagar", "vence 27/10". In the register of a debt account the rules of the section Amounts in debt accounts apply.

## Actual and forecast

- Forecast never mixes with actual without a mark: it sits in its own group at the top of the register, with a `forecast-soft` background, `forecast` color and the forecast badge or icon.
- Future balances appear as "Previsto em 10/11: R$ 2.873,27", with a dashed border in `forecast`.
- When an imported entry matches a forecast one, the "Casa com previsto" badge (dashed) shows the pair before confirming.

## Hierarchy

- At most one `text-display` number per screen.
- In the details panel: `text-amount-lg`. In tables: `text-amount` (13/800). In summaries inside cards: 18–20px, 800.
- A change shows arrow, sign and period: "+R$ 1.184,20 desde 30/09". Green only when the direction is good for the user.

## Amounts in debt accounts

Credit card and loan. Underneath, the ledger keeps the debt as a credit; on screen, nobody needs to read that. The rule applies to presentation only: the accounting core does not change. Accounts the user owns (checking, cash wallet, investment, receivable) keep the usual reading.

| Entry in the debt account's register | Sign | Color | Reading |
|---|---|---|---|
| Purchase or withdrawal | − | `ink` | money spent, like any expense |
| Payment coming from an own account | + | neutral, that of a transfer (`ink-muted`) | money changing place; not income |
| Refund or reimbursement | + | `ink`, never `positive` | what was spent comes back; not a gain |

- The balance is called **"Devo agora"** in the account header and **"Devo depois"** in the register's running column. Never "Saldo": on a debt the word suggests money available.
- "Devo agora" is the screen's number (`text-amount-lg`).
- Card statements and Home's "O que eu devo" card stay as they were: the amount owed without a sign, in `ink`, with the word that gives the meaning.

## Other currencies

A ledger has one main currency (BRL or USD) chosen at creation. Checking, savings, cash wallet, investment, receivable and loan accounts can use another currency.

| Item | Rule |
|---|---|
| Symbols | **`R$`** for BRL and **`$`** for USD, in both `pt-BR` and `en` (`−$ 100,00` or `−$ 100.00`). |
| Decimal places | Follows the currency's ISO 4217 standard (0 places for JPY, 3 for BHD, 2 for the rest). In 0-place currencies, typing runs from right to left without a decimal separator. |
| Account in the main currency | Nothing extra: no currency badge and no conversion. |
| Account in another currency | Always shows the amount in its own currency, with a discreet badge (`USD`) when the context does not identify it; the approximate equivalent (`≈`) in the main currency appears only next to balances, never on every register row. |
