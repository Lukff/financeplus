# AccountCard

Card with the account balances, grouped into "O que eu tenho" and "O que eu devo", each row with the type icon, name, short status and balance.

**Markup:** `section.fp-card` > `h2.fp-card-title` + `.fp-acc-group` (label and total) + `a.fp-acc` (`.fp-tile` with icon, `.fp-acc-name` with an optional `small`, `.fp-amount`). Svelte: props `groups` (`{label, total, accounts: [{id, name, kind, balance, note?}]}`), event `open(accountId)`.

- Icons by type (Lucide): bank `landmark`, cash `banknote`, investment `trending-up`, card `credit-card`, loan `car` or `hand-coins`.
- Liabilities show the amount owed without a sign; the line below says the status (card statement closed, "vence 27/10"; installments remaining).
- Never use "Ativos", "Passivos", "Despesas" or "Receitas" as a label here. The accounting tree appears only in Contas › advanced mode.
- Each row opens the account register. Closed and hidden accounts do not appear.
