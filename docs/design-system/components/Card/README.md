# Card

A superfície branca que agrupa um bloco da tela. Dois paddings, nada no meio: `wide` (20px, `space-5`) nas telas amplas (Início, configurações, sincronização) e `work` (12px, `space-3`) em volta de listas e formulários de trabalho (Contas, Tags, Regras, Faturas). Uma tabela vai num `fp-table-card`, sem padding.

**Marcação:** `div.fp-card` com `fp-card--wide` ou `fp-card--work`; `fp-card--center` para um cartão que só tem um EmptyState. Svelte: `Card.svelte` com `pad` (`wide` | `work` | `none`), `center` e `as` (`div` | `section`).

- Cartões lado a lado como num painel vão numa grade (veja CardGrid), que define largura e altura.
- Nenhuma borda colorida: o cartão se separa do fundo pela sombra `shadow-card`; destaque é trabalho de selo ou de texto.
- Lista de itens é um cartão com linhas, nunca um cartão por item.
- Sem sombra dentro de cartão e sem cartão dentro de cartão.
