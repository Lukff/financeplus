# Button

Botão de ação com texto, em seis variantes e três tamanhos; use um único primário por área de tela.

**Marcação:** `<button type="button" class="fp-btn fp-btn--primary">`. Svelte: `Button.svelte` com props `variant` (`primary` | `secondary` | `soft` | `ghost` | `quiet` | `danger`), `size` (`sm` | `md` | `lg`), `icon` (nome Lucide, opcional), `shortcut` (texto do kbd, opcional), `disabled` e o conteúdo no slot.

- `primary`: a ação que conclui a tarefa (Novo lançamento, Importar, Salvar). Um por cartão, painel ou diálogo.
- `secondary`: ações de mesma importância lado a lado, sobre `bg` (ganha `shadow-card`).
- `soft`: ação sugerida dentro de um contexto já destacado (Criar regra no prompt de correção).
- `ghost`: ação secundária com cara de link (Ajustar, Ver tudo).
- `quiet`: dispensar (Cancelar, Agora não).
- `danger`: só na confirmação de algo que apaga dados (Excluir livro, Desfazer importação). Nunca como primeira opção de um menu.

**Faça:** verbos no infinitivo ou no passado do usuário ("Importar 13 lançamentos", "Gastei"); diga o número quando ele importa. Mostre o atalho com `fp-kbd` quando existir. **Não faça:** dois primários juntos; ícone sem texto (use IconButton); texto em caixa alta.

**Tamanhos:** `md` (`size-control`, 36px) em toda parte; `sm` (30px) só dentro de um cabeçalho de cartão, de uma linha, de uma barra de filtros ou de um popover; `lg` (42px) só na ação principal de um diálogo de criação (Salvar do Novo lançamento). Link de texto não é botão: use TextLink.

Teclado: Enter e Espaço acionam; o anel `focus-ring` aparece só com `:focus-visible`.
