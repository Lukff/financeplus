# CardGrid

A grade dos cartões de resumo (os do Início). Ela decide a largura e a altura: o cartão nunca traz as suas.

**Marcação:** `div.fp-cardgrid-area` > `div.fp-cardgrid` > um `.fp-card` por célula. Dentro do cartão, nesta ordem: o cabeçalho, `div.fp-card-body` (o conteúdo) e, se o cartão leva a algum lugar, `div.fp-card-foot` com o link. Svelte: `CardGrid.svelte`, com os cartões como filhos; `ChartCard` já tem essa estrutura (`footer` é o pé).

- Duas colunas quando cada uma tem pelo menos 320px (área de 656px ou mais), senão uma. Nunca três.
- Um último cartão sem par ocupa a linha inteira: nunca sobra um cartão ao lado de uma coluna vazia.
- A linha tem a altura do conteúdo mais alto, até 420px (`--cardgrid-max-height`); o que passa rola no corpo, com o cabeçalho e o pé no lugar. Os cartões da linha se igualam.
- Nenhuma altura fixa em cartão ou conteúdo. Um gráfico de linha usa `fill`: a altura dele é a mínima, e ele cresce até o pé.
- O pé fica embaixo. Um EmptyState no corpo fica centralizado nas duas direções; texto, listas e tabelas começam no topo.
