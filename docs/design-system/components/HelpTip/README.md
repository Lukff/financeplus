# HelpTip

Ícone de ajuda ao lado do título de uma tela ou aba; abre a explicação num popover. Substitui o parágrafo de introdução.

**Marcação:** `details` > `summary.fp-iconbtn.fp-iconbtn--sm` com `circle-help` e `aria-label` "Sobre {título}" + `.fp-popover[role=note]` (320px) com o texto. Svelte: `HelpTip.svelte` com props `title` e `text`.

- Uma frase ou duas: o que a tela é e onde fica o que não está nela ("O acompanhamento fica em Relatórios › Gastos").
- Fecha com Esc ou clique fora; não esconde nada de que o usuário precise para agir.
