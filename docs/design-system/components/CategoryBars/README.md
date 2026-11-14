# CategoryBars

Gráfico padrão de gastos por categoria: uma barra de composição em ordem fixa de slot e, abaixo, barras horizontais ordenadas por valor com rótulo, valor e porcentagem em texto.

**Marcação:** um `fp-card` com cabeçalho (rótulo e total em `fp-amount`), a composição em segmentos flex com 2px de vão (`space-0-5`) e uma lista `role=table` de linhas em grade (rótulo com marcador, barra, valor, %). Svelte: props `items` (`{tagId, label, slot, value}`), `total`, `period`, `selectedId` (bind); eventos `drill(tagId)` e `showTable`.

- Barras horizontais, nunca pizza: compara melhor e cabe rótulo. A rosca só serve para no máximo três fatias.
- A composição segue a ordem dos slots (cores vizinhas sempre as mesmas, validadas para daltonismo); a lista segue o valor.
- Sem categoria usa `tag-none` com hachura em 45° e o selo "revisar"; categorias além das oito primeiras viram "outras" em `tag-none`.
- Cada linha mostra o valor em texto: a cor identifica, o número informa. "Ver como tabela" sempre presente.
- Hover numa barra mostra dica com valor, %, número de lançamentos e variação contra o mês anterior. Clique abre as subcategorias no painel ao lado, que usam a cor da categoria-mãe.
- Grade e eixos, quando houver, em `viz-grid` e `viz-axis`; barras com 14px de espessura e ponta de 4px.
