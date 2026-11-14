# Amount

Exibição de valor em reais com sinal, cor e estilo que dizem o tipo do movimento; as regras completas estão na seção Valores e números.

**Marcação:** `<span class="fp-amount">−287,43</span>` com o modificador do tipo (`--income`, `--transfer`, `--forecast`, `--void`) e do tamanho (`--display`, `--lg`, `--md`). Em colunas, junte `fp-num`. Svelte: `Amount.svelte` com props `value` (centavos, com sinal do ponto de vista da conta), `kind` (`expense` | `income` | `transfer` | `forecast`), `estimated`, `void`, `currency` (mostrar "R$", padrão só fora de tabelas), `size`. Formate sempre com `Intl.NumberFormat('pt-BR')`.

- Sinal sempre visível em registros: `−` (U+2212, nunca hífen) e `+`. Saldos e totais de contas não levam sinal quando positivos.
- Só receita tem cor (`positive`). Despesa fica em `ink`: a lista de gastos não vira um mar vermelho.
- Transferência em `ink-muted` e com o chip de setas na linha.
- Previsto em `forecast`; estimado ganha "≈ " antes do sinal; sem valor ainda, mostre "valor a definir".
- Duplicada ou ignorada: riscada e esmaecida.
- Algarismos tabulares sempre (`fp-tnum` já está em `.fp-amount`).
