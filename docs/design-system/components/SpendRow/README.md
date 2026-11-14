# SpendRow

O gasto de uma tag, com ou sem limite: a mesma linha em Início ("Gastos do mês"), Relatórios › Gastos e onde mais um gasto por tag aparecer. Substitui o ProgressBar.

**Marcação:** `.spend` (+ `--sub` para subtag) > `.row` (botão quando abre o detalhe) > `.top` (ponto, nome, `Amount`, nota) + `.track` (+ `--limit`) > `.fill--plain|within|near|over`. Svelte: props `label`, `value`, `limit` (centavos ou nulo), `largest` (maior valor da lista), `color` (cor do slot da tag), `sub`, `onselect`, `action` (snippet "+ Definir limite"), `children` (subtags).

- **Sem limite:** barra de 6px na cor da tag, proporcional ao maior valor da lista (mínimo 2%), sem trilho. Nota vazia.
- **Dentro** (abaixo de 80% do limite): trilho `surface-sunken`, preenchimento `positive`, nota "de R$ 800,00" em `ink-muted`.
- **Perto** (80% a 100%, o mesmo limiar do orçamento no núcleo): preenchimento e nota em `warning`, peso 700, "restam R$ 50,00".
- **Acima:** barra cheia em `negative`, nota "R$ 112,40 acima" em `negative`, peso 700.
- O texto sempre diz o estado; a cor só reforça. O rótulo acessível da linha diz tudo ("alimentação: R$ 682,40 de R$ 800,00, perto do limite, restam R$ 117,60").
- **Subtag:** dentro da linha da tag-mãe, recuada, nome 13/600 em `ink-muted`, sem ponto e sem barra; mostra o próprio limite quando tem.
- **"+ Definir limite":** numa tag sem limite, aparece no hover e no foco (sempre visível sem hover) e abre o mesmo diálogo de limite de Planejar › Orçamento.
- **Ordem na lista:** acima, perto, dentro e, depois de um divisor, as tags sem limite por valor. Resumo em texto no topo ("1 limite estourado · 1 perto").
- Limites só aparecem quando o período é um mês; em períodos maiores a linha é gasto puro, e o limite ao longo do tempo fica no "Mês a mês" (linha tracejada em degraus).
- Linha clicável diz para onde leva, no fim: `›` (`chevron-right`) quando abre a tag, `↗` (`external-link`, o mesmo de "Ver lançamentos") quando abre o extrato ("Direto em …", "Sem tags"). Em `ink-muted`, `accent-ink` no hover e no foco; o nome acessível diz o destino.
