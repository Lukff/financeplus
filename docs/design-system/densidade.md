# Tabelas e densidade

Regras para as superfícies de trabalho: registro de conta, revisão de importação, tags, regras e faturas.

## Duas densidades

| | Telas amplas | Telas de trabalho |
|---|---|---|
| Exemplos | Início, seletor de livros, relatórios, diálogos | registro, importação, tags, regras |
| Barra lateral | a mesma nas duas: completa (`size-sidebar`) ou recolhida (`size-rail`), por escolha do usuário (botão do pé da barra ou Ctrl+B), nunca pela tela | idem |
| Contêiner | vários cartões, gap `space-4` | um cartão com a tabela, padding 12–16px |
| Linha | 36–42px | `size-row` (32px) |
| Texto | 14px | 13px; cabeçalho 12/700 |

## Tabela

- Sem zebra, sem linhas verticais, sem divisores entre linhas. Separação por grupo (`fp-group`: rótulo à esquerda, fio fino, resumo à direita).
- Ordem das colunas no registro: seleção, data, descrição, favorecido, categoria e tags, situação, valor, saldo. Na importação: seleção, data, texto do extrato (mono), favorecido, categoria, origem, situação, valor.
- Pesos: descrição 600 em `ink`; data e favorecido em `ink-muted`; valor 800; saldo 600 em `ink-muted`.
- Larguras: data 44–46px, situação 18px, valor e saldo 88–92px, categoria 150–184px; a descrição ocupa o resto e trunca.
- Estados: hover `surface-hover`; selecionada `accent-soft`; foco `inset 2px focus-ring`; prevista `forecast-soft`; ignorada esmaecida e riscada.
- Ações por linha: veja Ações da linha, abaixo.

## Seleção e lote

- Duas ou mais linhas selecionadas: a BatchBar aparece com contagem e total. Uma linha: o painel de detalhes.
- O total da seleção é sempre visível enquanto houver seleção.
- Shift+clique ou Shift+↑↓ estende; Ctrl+A seleciona o que está filtrado (nunca o que está escondido pelo filtro).

## Filtros

- Uma linha de filtros acima da tabela (FilterBar): na linha, só os mais usados (busca e período); os outros num botão "Filtros" que abre um painel. Cada filtro do painel que estiver ligado vira uma pílula em `accent-soft` com o valor escrito e um ×; "Limpar filtros" aparece quando algo está filtrado.
- Opção que vale na hora (só sem tags, incluir sem tags) é Toggle; caixa de seleção é para escolher itens (contas de um relatório).
- Filtro que zera a lista mostra EmptyState com "Limpar filtros".

## Desempenho percebido

- Virtualize acima de 200 linhas; mantenha cabeçalho e grupos fixos ao rolar.
- Nada de spinners para operações locais; a resposta é imediata.

## Ações da linha

- Uma linha mostra **uma ação visível** (a mais provável: editar, "Histórico", "Definir valor") e o resto num menu **"⋯"** (ícone `ellipsis`, IconButton pequeno com `aria-label` que nomeia a linha: "Mais ações: Aluguel"). É o padrão Menu com RowActions.
- No menu, a **exclusão vem por último**, depois de um separador, em `negative` e com ícone. Exclusão nunca divide o estilo neutro das outras. Se o chamador listar fora de ordem, o menu reordena.
- As ações aparecem **no hover e no foco** da linha, à direita; nunca escondidas só no hover, porque quem navega pelo teclado precisa vê-las.
- Se a ação mais provável muda com o estado (valor desconhecido: "Definir valor" fica visível e "Marcar como realizado" desce para o menu), tudo bem, desde que continue uma ação visível só.
- Teclado: ↓ ou ↑ no "⋯" abre o menu; ↑↓ andam pelos itens; Esc fecha e devolve o foco ao "⋯"; Tab sai.

## Não repita o padrão nem mostre zero

- **O padrão não é informação.** Se quase toda linha diz a mesma coisa ("Todo mês" em todo orçamento), não escreva em nenhuma: marque só a **exceção** ("Só neste mês", em `warning`).
- **Zero não aparece como número secundário.** "Previstos: R$ 0,00" some; o previsto só aparece quando é maior que zero, junto de "Restam" na mesma linha. Leitor de tela ainda recebe os números completos.
- Um selo por célula, e só o que muda a decisão do usuário.
- O mês ou o período aparece uma vez só: não em texto, em campo nativo e num ícone solto ao mesmo tempo.

## Um controle por decisão

- Cada decisão do usuário tem **um** controle. Escolher o período de um relatório é um seletor (3, 6, 12, 24 meses, tudo, personalizado), não um seletor mais uma fileira de botões que escolhem a mesma janela.
- Um aviso de página (projeção, fila, divergência) é **uma** faixa `fp-strip`, com selo e uma frase, não um selo mais uma frase mais uma pílula.
- Botões segmentados (`fp-segment`) nunca quebram o texto: cada um tem a largura do seu texto e usa `aria-pressed`. Dentro de uma linha de grupo ou de um cabeçalho de 30 px, use `fp-segment--sm` (botões de 22 px, texto de 12 px).
- O rótulo do valor diz a data certa: "Hoje" só quando o período termina hoje; senão, "Em 31/10/2026".
