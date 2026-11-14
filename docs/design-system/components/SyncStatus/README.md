# SyncStatus

Indicador do estado de sincronização do livro aberto, no rodapé da barra lateral; é um botão que abre os detalhes e a ação certa para o estado.

**Marcação:** `button.fp-sync.fp-sync--<estado>` > `.fp-sync-ico` (ícone Lucide) + `.fp-sync-text` (`strong` e `span`). Na barra recolhida, só `.fp-sync-ico` dentro de um IconButton redondo com o texto no `aria-label`. Svelte: props `state` (`ok` | `local` | `newer` | `diverged` | `locked` | `off`), `detail`, `collapsed`; evento `click`.

| Estado | Tom | Texto | Ao clicar |
|---|---|---|---|
| `ok` | positive | Sincronizado · pasta e hora | Mostra a última sincronização |
| `local` | warning | Alterações locais · N mudanças | Enviar agora |
| `newer` | forecast | Versão mais nova na nuvem | Baixar agora (faz backup antes) |
| `diverged` | negative, contorno | Versões divergentes | Abre a escolha lado a lado (bloqueia edição) |
| `locked` | warning | Em uso em outro computador · nome e hora | Explica e oferece assumir com confirmação |
| `off` | neutro | Só neste computador | Configurar sincronização |

- Ícone e texto sempre juntos; a cor nunca é a única pista.
- Divergência é o único estado que interrompe: além do indicador, abre um Dialog.
