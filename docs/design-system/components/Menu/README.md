# Menu (RowActions)

Menu "⋯" de uma linha: uma lista curta de ações que não cabem visíveis. O `RowActions` junta a ação visível da linha com o menu.

**Marcação:** `span.fp-row-actions` > ação visível opcional + `span.fp-menu` > `button.fp-iconbtn.fp-iconbtn--sm` (ícone `ellipsis`, `aria-haspopup="menu"`, `aria-expanded`, `aria-label` que nomeia a linha: "Mais ações: Aluguel") + `div.fp-popover.fp-menu-pop[popover="manual"][role=menu]` com `button.fp-option[role=menuitem]` (ícone opcional + rótulo), `hr.fp-menu-sep` antes da exclusão e `fp-option--negative` nos itens destrutivos. Svelte: `Menu.svelte` com props `label`, `items` (`{label, icon?, tone?: 'negative', ariaLabel?, onselect}`), `disabled`; `RowActions.svelte` com `label`, `items` e o snippet `primary` (a ação visível).

- A lista abre em `popover="manual"` (camada de cima do navegador), para que o rolo da tabela ou um contêiner com `overflow` não a corte. Posição `fixed`, calculada junto ao botão e invertida quando falta espaço.
- **Exclusão por último**, depois de um separador, em `negative` e com ícone; se o chamador listar fora de ordem, o menu reordena.
- Fecha ao clicar fora (`pointerdown`), Esc (devolve o foco ao "⋯"), Tab, rolagem e redimensionamento. **Nunca fecha em `focusout`**: apertar o mouse num vão entre itens tira o foco por um instante, e fechar aí derruba o WebView2.
- Teclado: ↓ ou ↑ no botão abre e foca o primeiro ou o último item; ↑↓ andam pelos itens; Enter ou Espaço executa. O foco volta ao "⋯" ao escolher, para que um diálogo aberto pelo item devolva o foco ao lugar certo.
- Uma ação visível só por linha, o resto aqui. Regras em Tabelas e densidade (Ações da linha).
