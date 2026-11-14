# Table

Padrão de tabela densa para registros, importação e gestão de tags: linhas de 32px, colunas em grade, estados por fundo e anel, valores à direita.

**Marcação:** `.fp-table[role=table]` com a variável `--cols` (as colunas da grade); linhas `.fp-tr[role=row]` com `--head`, `--body`, `--selected`, `--focus`, `--forecast`, `--void` (duplicada ou ignorada) ou `--total`; separador de grupo `.fp-group` com rótulo e resumo; células numéricas `.fp-num` com `fp-amount`; texto bruto do extrato `.fp-raw`. A tabela fica dentro de um `fp-card fp-table-card` (sem padding; cabeçalho e linhas com recuo de 16px). Tabela HTML (relatórios, parcelas): `table.fp-htable`. Svelte: `Table.svelte` recebe `columns` (`{key, label, width, align}`), `rows`, `groupBy`, `selected` (Set, bind), `focusedId` (bind), slot por célula; virtualize acima de 200 linhas.

- Cabeçalho: uma faixa em `line` com a altura de um controle (`size-control`, 36px), de ponta a ponta do cartão (os cantos de cima do cartão a recortam); texto 12/700 em `ink-muted`. `line` e não `surface-sunken`: esta tem o tom do fundo da página e o topo do cartão sumiria. Nenhum fio sob o cabeçalho nem entre as linhas. Na tabela HTML a faixa tem os cantos arredondados.
- Tabela que não rola: a linha de cabeçalho vai direto na tabela, sem `.fp-table-head` (que reservaria a barra e desalinharia as colunas fracionárias).
- Tabela que rola dentro do cartão: o cabeçalho (`.fp-table-head`) fica fora da rolagem e reserva o espaço da barra (`scrollbar-gutter: stable`); o corpo (`.fp-table-scroll`) tem uma barra fina e recuada, longe dos cantos arredondados.
- Altura `size-row` (32px), cabeçalho 36px, sem zebra e sem linhas entre células: a hierarquia vem do peso (descrição 600, data e favorecido em `ink-muted`) e do alinhamento.
- Hover `surface-hover`, selecionada `accent-soft`, foco do teclado `inset 2px focus-ring`. Selecionada e em foco podem coexistir.
- Um lançamento criado por um agendamento leva, depois da descrição, um badge `accent` só com o ícone de agendamento (nome no tooltip), que abre o agendamento; nos detalhes, o mesmo badge vem com o nome.
- Previstos ficam num grupo recolhível ("Previstos · 3 de 36 · ainda não entram no saldo") no topo da tabela, acima do grupo "Lançamentos": um `fp-segment--sm` no cabeçalho do grupo, só com o grupo aberto, escolhe o período (Próximo mês, 3 meses, 6 meses, Tudo), contado a partir de hoje; atrasados aparecem sempre. A linha prevista usa as mesmas colunas, em `ink-muted`; a coluna de situação mostra sempre o relógio tracejado, que é o botão "Marcar como realizado"; valor ainda não definido é o link "Definir valor" na célula de valor; lápis e "⋯" aparecem no hover como em qualquer linha.
- Nenhuma coluna fica vazia à espera do hover, e nenhum botão primário vai dentro de uma linha.
- Situação é uma coluna de ícone de 18px com `aria-label`: ✓ Compensado, ✓ em círculo `positive` Conciliado, relógio tracejado Previsto, vazio Não conciliado.
- Teclado: ↑↓ ou J/K movem o foco, Espaço seleciona, Shift+↑↓ estende, Enter abre o painel, E edita a célula, Esc limpa.
- Colunas longas truncam com reticências e mostram o texto inteiro no `title`.
- Ações da linha: uma ação visível e o resto no menu "⋯" (componentes Menu e RowActions), com a exclusão por último; veja Tabelas e densidade.
- Tags na linha: o chip da primeira tag e, se houver outras, um `+N` (`fp-chip--more`) com a lista no `title` e no nome acessível. Nunca uma fileira de chips que empurra a descrição.
- Listas de configuração (agendamentos, limites, sugestões) usam a mesma tabela, com a ação da aba no cabeçalho da página. Uma tela que só define valores (limites) não acompanha: cada linha leva ao relatório filtrado ("Ver gastos ›").
