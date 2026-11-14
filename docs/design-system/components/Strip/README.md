# Strip

Faixa de aviso da página: um lugar só para o que vale para a tela inteira (projeção, fila para revisar, divergência), um selo com ícone e palavra seguido de uma frase.

**Marcação:** `div.fp-strip` com uma variante: `--info` (`info-soft`), `--warning` (`warning-soft`), `--negative` (`negative-soft`) ou `--forecast` (`forecast-soft`). Dentro, um `fp-badge` (ícone e palavra: "Projeção") e uma frase em `ink`, 12,5px/600. Svelte: props `tone` e o conteúdo; ação opcional como botão `quiet` ao fim.

- **Uma faixa por assunto, uma frase.** Não some selo, frase e pílula dizendo a mesma coisa (um controle por decisão).
- O tom segue o status: `forecast` para o que ainda não aconteceu (Caixa: "Projeção: não é o saldo real…"), `warning` para fila que pede ação, `negative` só para o que pede ação agora, `info` para o neutro.
- Fica no topo da tela, logo abaixo do título e dos filtros, e some quando não há o que dizer. Não empilhe duas.
- Raio `radius-lg`, sem sombra e sem borda.
