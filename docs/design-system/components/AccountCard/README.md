# AccountCard

Cartão com os saldos das contas, agrupados em "O que eu tenho" e "O que eu devo", cada linha com ícone do tipo, nome, situação curta e saldo.

**Marcação:** `section.fp-card` > `h2.fp-card-title` + `.fp-acc-group` (rótulo e total) + `a.fp-acc` (`.fp-tile` com ícone, `.fp-acc-name` com `small` opcional, `.fp-amount`). Svelte: props `groups` (`{label, total, accounts: [{id, name, kind, balance, note?}]}`), evento `open(accountId)`.

- Ícones por tipo (Lucide): banco `landmark`, dinheiro `banknote`, investimento `trending-up`, cartão `credit-card`, empréstimo `car` ou `hand-coins`.
- Passivos mostram o valor devido sem sinal; a linha de baixo diz a situação (fatura fechada, vence 27/10; parcelas restantes).
- Nunca use Ativos, Passivos, Despesas ou Receitas como rótulo aqui. A árvore contábil aparece só em Contas › modo avançado.
- Cada linha abre o registro da conta. Contas fechadas e ocultas não aparecem.
