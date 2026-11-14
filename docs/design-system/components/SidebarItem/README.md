# SidebarItem

Item da barra lateral, em duas formas: completa com ícone e rótulo e recolhida só com ícone. Quem escolhe é o usuário, pelo botão do pé da barra ou por Ctrl+B; nenhuma tela abre ou fecha a barra sozinha, e a escolha é lembrada entre as sessões.

**Marcação:** `a.fp-navitem` com ícone Lucide de 18px e rótulo; ativo com `aria-current="page"`; contador `.fp-count` no fim. Recolhido: `a.fp-navitem.fp-navitem--rail` com `aria-label` e `title`, e `.fp-dot` para pendência. A barra completa é `nav.fp-nav` (largura `size-sidebar`), a recolhida tem `size-rail`. Topo: `button.fp-ledger` com `.fp-avatar` mostra o livro aberto; logo abaixo, o botão primário Novo lançamento. Svelte: `Sidebar.svelte` com props `collapsed`, `current`, `ledger`, `onswitch` e `ontoggle` (callbacks), `pending` (contagens por item); `SidebarItem.svelte` com `href`, `icon`, `label`, `count`, `current`.

- **Seis destinos**, nesta ordem: Início, Contas, Planejar, Relatórios; no pé da barra, separados dos de uso diário, Organizar e Configurações. Planejar reúne contas fixas, orçamento e sugestões; Organizar reúne tags, favorecidos e regras. Trocar de livro é feito só pelo botão do livro aberto, no topo (ícone `chevrons-up-down`); não há um segundo item de troca no rodapé, que fica para o SyncStatus.
- O nome do livro aberto está sempre visível: no botão do topo (completa) ou no avatar redondo, um IconButton `accent` com a inicial (recolhida, com o nome no `title`). Nas duas formas, clicar nele fecha o livro e volta ao seletor.
- Ctrl+1 a Ctrl+6 vão direto para cada item, na ordem da barra, e não mudam a forma da barra; Ctrl+B recolhe e expande.
- O botão de recolher e expandir fica no pé da barra, nas duas formas, só com ícone: completa com `panel-left-close` e `aria-label` "Recolher barra lateral"; recolhida com `panel-left-open` e `aria-label` "Expandir barra lateral". O atalho fica no `title` ("Recolher barra lateral · Ctrl B"), nunca como texto visível: é um controle discreto. Usa `aria-expanded`. É a mesma ação do atalho, e vale para todas as telas.
- O ativo usa `accent-soft` e `accent-ink`; nada de barra colorida na borda.

## Importar fora da barra

Importar extrato não é um destino da barra; é uma tela escondida que tem quatro portas, e a barra mostra **Contas** marcada enquanto ela está aberta:

1. **Contas**: botão "Importar extrato" com o atalho `I` e, por conta, "n a revisar" quando há fila. A aba, a bolinha da barra e a faixa do Início leem a mesma contagem.
2. **Registro de uma conta**: abre o importador já nessa conta.
3. **Início**: uma faixa quando há fila de revisão e, num livro novo (há contas, todas zeradas, nada no mês), um convite para importar.
4. **Soltar um arquivo** em qualquer tela (menos no próprio importador): aparece "Solte para importar", com "Escolher depois" como conta padrão.
