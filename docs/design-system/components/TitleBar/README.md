# TitleBar

A barra de título desenhada pelo app no lugar da moldura do sistema, no topo de toda tela (escolha de livro, bloqueio e primeira execução incluídas). Discreta: mesmo fundo da página (`bg`), sem divisor, 36px (`size-control`).

**Marcação:** `header.fp-titlebar` em três colunas: `.fp-titlebar-brand` (`.fp-titlebar-mark` e `.fp-titlebar-name`, "Finance**Plus**" com "Plus" em `accent-ink`), o comando `button.fp-titlebar-cmd` no centro e `.fp-titlebar-end` com `.fp-titlebar-drag` e `.fp-titlebar-ctl` (`.fp-titlebar-min`, `.fp-titlebar-max`, `.fp-titlebar-close`). Svelte: props `commandShortcut`, `controls`, `maximized` e callbacks `oncommand`, `onminimize`, `onmaximize`, `onclose`.

- **Comando no centro da janela**, como o Command Center do VS Code: caixa de 24px de altura, entre 240 e 480px de largura, contorno `line` e fundo transparente; lupa, "Buscar ou executar um comando" e a tecla em vigor, centralizados. Ao passar o mouse, fundo `surface-hover` e contorno `line-strong`. Abre a barra de comandos (CommandPalette). Sem livro aberto, não aparece.
- **Botões da janela** à direita, 46px cada, desenhados em SVG fino (traço de 1px, como os do sistema): minimizar, maximizar (vira "Restaurar" com a janela maximizada) e fechar. Tom `ink-muted`; ao passar o mouse, `surface-hover`, e o fechar fica em `negative`. Cada um com `aria-label`. Onde o sistema desenha os seus (macOS), `controls` fica desligado.
- **Arrastar** pela marca e pelos espaços vazios; duplo clique maximiza. As áreas de arrastar usam `app-region: drag` (o WebView2 as trata como a barra do sistema) e `--wails-draggable` (Linux); os botões marcam `--wails-non-client-region` (`minimize`, `maximize`, `close`). O arrasto nunca cobre o comando. Fora do app é só uma propriedade sem efeito.
- O nome do livro não entra na barra (a barra lateral já mostra); fica no título da janela, "FinancePlus · Pessoal", para a barra de tarefas e o Alt+Tab.
