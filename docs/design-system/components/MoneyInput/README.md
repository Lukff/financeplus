# MoneyInput

Campo de valor em reais com o sentido (Saída ou Entrada) explícito ao lado, entrada por centavos e algarismos tabulares alinhados à direita.

**Marcação:** `.fp-control.fp-money` > `.fp-sign` (dois botões com `aria-pressed`) + `.fp-affix` "R$" + `input.fp-input.fp-input--num` com `inputmode="decimal"`. Em tabelas e no lote, a versão compacta é `.fp-control` sem `.fp-money` e sem `.fp-sign`. Svelte: props `value` (número em centavos, bind), `direction` (`out` | `in`, bind), `showDirection` (bool), `label`, `error`, `size` (`md` | `lg`).

- O usuário digita só algarismos; o campo forma `287,43` da direita para a esquerda e põe o ponto de milhar sozinho (`9.200,00`).
- `−` e `+` trocam o sentido sem tirar o foco; colar "R$ 1.234,56" ou "1234.56" funciona.
- Nos formulários simples (Gastei, Recebi) o sentido já vem marcado e o seletor pode ficar oculto; ele aparece no lançamento genérico e na edição de partidas.
- Entrada mostra o número em `positive`; saída em `ink`. O sinal nunca depende só da cor: o seletor diz "Saída" ou "Entrada".
- Zero, vazio e mais de duas casas decimais são erros com mensagem.

Nunca peça ao usuário para digitar o sinal ou escolher débito e crédito.

**Tamanhos.** `lg` é o valor principal de um diálogo (Quanto, Valor, Limite do mês): a caixa `.fp-money` de 52px com o número em `text-amount-lg` (30/36, 800). O CSS já traz esse tamanho em `.fp-money .fp-input`. `md` é o campo comum, para valores secundários como o saldo inicial da Nova conta. Um `lg` por diálogo; veja Diálogos de criação.
