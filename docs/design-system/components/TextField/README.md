# TextField

Campo de texto de uma linha com rótulo acima, dica ou erro abaixo e borda `line-strong` que vira `accent` no foco.

**Marcação:** `.fp-field` > `label.fp-label` + `.fp-control` (borda e foco) > `input.fp-input`, e `.fp-hint` ou `.fp-hint--error`. Ícones e `fp-kbd` entram dentro de `.fp-control`. Svelte: props `label`, `value` (bind), `placeholder`, `hint`, `error`, `icon`, `shortcut`, `size` (`sm` | `md`).

- O rótulo é sempre visível; o placeholder dá um exemplo, nunca substitui o rótulo.
- Erro: borda `negative`, mensagem com ícone que diz o que fazer, `aria-invalid` e `aria-describedby`.
- Busca: ícone de lupa e o atalho `/` à direita.
- Todo campo de um formulário ou de uma barra de filtros tem a mesma altura (`size-control`) e o mesmo raio, para campos lado a lado alinharem; `fp-control--sm` só dentro de uma célula de tabela.
- Data: sempre DateInput, nunca o campo de data do navegador.

A borda `line-strong` existe para o campo ser visível sobre `surface` e `bg` (3:1). Não troque por um campo só preenchido.
