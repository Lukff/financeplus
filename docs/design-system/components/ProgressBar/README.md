# ProgressBar

> **Substituído pelo SpendRow (UX3, 13/11/2026).** O app não usa mais este componente para orçamento; fica aqui como referência histórica.

Barra de uso de orçamento por tag, com estados normal, perto do limite (90% ou mais) e acima, e uma projeção opcional até o fim do mês.

**Marcação:** `.fp-budget` (+ `--near` ou `--over`) > `.fp-budget-head` (TagChip + `.fp-budget-status`) + `.fp-bar[role=progressbar]` > `.fp-bar-projection` (opcional) e `.fp-bar-fill`. Svelte: props `tag`, `spent`, `limit` (centavos), `projected` (opcional), `period` ("out/2026").

- Normal: preenchimento `accent`, texto "Sobram R$ 319,80 · 82%" em `ink-muted`.
- Perto (90% a 100%): `warning`, texto em `warning` e peso 700.
- Acima: barra cheia em `negative`, selo "Acima" e "Passou R$ 112,40 · 122%". O texto sempre diz o estado, a cor só reforça.
- Projeção: listras em 45° da mesma cor com 45% de opacidade, mais uma dica em texto ("No ritmo atual, termina o mês em 96%").
- A barra tem 8px e ponta arredondada; não ponha números dentro dela.
