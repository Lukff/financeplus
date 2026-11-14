# FilterBar

Barra de filtros acima de uma lista: os filtros mais usados ficam na linha, os outros num painel "Filtros", e cada filtro do painel que está ligado aparece como pílula.

**Marcação:** `div[role=group]` > linha (`fp-field` lado a lado, controles de uma altura só) + `details` com `summary.fp-btn--secondary` ("Filtros (n)") e `.fp-popover` com os campos; abaixo, pílulas `accent-soft` (texto e botão ×) e "Limpar filtros" (`quiet`). Svelte: `FilterBar.svelte` com props `label`, `pills` (`{key, label, onremove}`), `filtered`, `onclear` e snippets `main`, `more`, `end`.

- Na linha: busca e período. No painel: valor, tag, favorecido, situação, conta, importação, toggles.
- A pílula diz o filtro e o valor ("Conta: Nubank", "Só sem tags"); o × tira só aquele.
- O painel abre para o lado que tem espaço e fecha com Esc ou clique fora; um clique dentro não o fecha.
- `end` leva o que não é filtro (filtros salvos dos relatórios), alinhado à direita.
