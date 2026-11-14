# MetricCard

Cartão de resumo das telas amplas: um rótulo, um número grande e uma linha de contexto; também serve para pequenas listas de pendências.

**Marcação:** `section.fp-card.fp-metric` com `aria-label` > `.fp-card-label` + `.fp-metric-value` + `.fp-metric-sub` (com `.fp-delta`). Svelte: props `label`, `value` (centavos ou texto), `delta` (`{value, tone: 'up-good' | 'bad' | 'neutral', caption}`), slot para conteúdo extra.

- Um número por cartão. Se precisar de dois (Entrou e Saiu), use linhas com ícone de seta e valor alinhado à direita.
- Delta diz a direção com seta e sinal e o período em texto ("desde 30/09"). Verde só quando a direção é boa para o usuário; gasto subindo é neutro ou `bad`.
- O patrimônio líquido no Início usa `text-display`. Os números dos demais cartões são de **22px** (linha de 28px, 800, tracking -0.01em): três números do mesmo tamanho lado a lado em "Neste mês" (com seta em Sobrou e Faltou), que se empilham juntos quando o cartão fica estreito.
- Cartões de pendências levam contadores com o tom do status e levam direto à lista filtrada.
- Só em telas amplas (Início, relatórios). Telas de trabalho mostram números no cabeçalho, sem cartão.
