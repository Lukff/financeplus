Pomar é o sistema visual do FinancePlus, um app desktop de finanças pessoais (Svelte 5 + Wails) com partidas dobradas por baixo e uma interface feita para quem não é contador. A ideia que guia tudo: **macio por fora, denso por dentro**. Início, seletor de livros, diálogos e cartões de resumo são arejados e amigáveis; registro, revisão de importação e gestão de tags são compactos e sóbrios. Os dois lados usam a mesma paleta, os mesmos raios e a mesma fonte, para o app parecer uma coisa só.

## Princípios

1. **Os números são o assunto.** Algarismos tabulares, alinhados à direita, com sinal explícito. Em cada tela existe um número que salta primeiro (patrimônio no Início, saldo no registro, total na importação).
2. **Densidade com calma.** Hierarquia por peso, tamanho e texto secundário em `ink-muted`, não por caixas e linhas. Tabelas sem zebra e sem grade.
3. **Status num relance.** Cada estado tem selo com ícone e palavra (seção Selos e status). A cor ajuda, nunca decide sozinha.
4. **Amigável, sem ser infantil.** Cantos redondos, cores suaves, texto direto. Sem mascote, sem ilustração, sem emoji.
5. **A contabilidade existe, mas fica um nível abaixo.** Débito, crédito e os nomes das contas raiz aparecem só no modo avançado, dentro do bloco tracejado do painel.
6. **Teclado primeiro.** Toda ação frequente tem atalho visível em `fp-kbd`, e Ctrl+K encontra o resto.

## Voz e texto

- Português do Brasil, segunda pessoa implícita, frases curtas. "Qual livro vamos abrir?", "Lembrar dessa escolha?".
- Rótulos de ação no vocabulário do usuário: **Gastei, Recebi, Transferi, Comprei no cartão**. Contas agrupadas como **O que eu tenho** e **O que eu devo**. "Saiu de" e "Foi para" no lugar de origem e destino.
- Nunca na interface comum: débito, crédito, conta de despesa, lançamento contábil, ativo, passivo.
- Botões dizem o que acontece e quantas coisas ("Importar 13 lançamentos"). Mensagens de erro dizem o que houve e o que continua seguro, sem desculpas.
- Formatos: `R$ 1.234,56`; `20/10/2026`; mês curto `out/2026`, longo `outubro de 2026`; horas `08:12`. Sinal de menos é `−` (U+2212).
- Caixa de frase em tudo (títulos, botões, abas). Nomes de tags em minúsculas, como o usuário digitou.

## Cor

- Fundo da janela `bg` (lilás muito claro, ou quase preto arroxeado no escuro). Cartões, painéis e campos em `surface`; áreas rebaixadas dentro deles em `surface-sunken`; hover em `surface-hover`.
- Texto principal `ink`, secundário `ink-muted`. Os dois passam de 5,8:1 em todos os fundos dos dois temas.
- **Acento violeta** (`accent`, texto `on-accent`): ação principal, seleção, item ativo, foco. Para texto e ícones de destaque use `accent-ink`; fundos de seleção, `accent-soft`. O acento nunca pinta valores nem status.
- **Semânticas** (cada uma com `-soft` para fundo): `positive` receitas e conciliado; `negative` atrasado, estouro, divergência e exclusão; `warning` sem categoria, baixa confiança, perto do limite, alterações locais; `info` pendências neutras; `forecast` tudo que é previsto e ainda não aconteceu.
- Despesa comum não é vermelha: fica em `ink`. Vermelho é reservado ao que pede atenção.
- **Tags**: oito slots (`tag-1` a `tag-8`) com fundo e texto de chip derivados (`tag-N-bg`, `tag-N-ink`). Detalhes em Visualização de dados.
- Temas claro e escuro têm o mesmo peso. O app segue o sistema operacional e põe `data-theme="light"` ou `"dark"` em `<html>`; os tokens trocam sozinhos.

## Tipografia

- Uma família: **Manrope** (OFL), variável de 200 a 800, servida do arquivo em `fonts/` (o app roda offline; nada de CDN). Os algarismos tabulares vêm da própria fonte: `.fp` liga `tnum` e `lnum` em tudo.
- Escala: `text-display` 32 (o número principal), `text-title-1` 28 (saudação), `text-title-2` 21 (título de tela de trabalho), `text-title-3` 15 (título de cartão), `text-body` 14/500, `text-body-strong` 14/700, `text-label` 13/700, `text-caption` 12/600, `text-micro` 11/700, `text-amount-lg` 30/800, `text-amount` 13/800.
- Títulos e números em 800, rótulos em 700, texto corrido em 500. Não use 400 abaixo de 14px: a Manrope fica fina demais em telas comuns.
- Monoespaçada (`font-mono`, fontes do sistema) só para o texto bruto do extrato e regras (`text-statement`).

## Espaço, forma e profundidade

- Escala de 4px: `space-1` a `space-12`, mais `space-0-5` (2px) para vãos entre marcas de gráfico.
- Raios: `radius-md` 10 para controles e linhas, `radius-lg` 14 para cartões de lista, popovers e barra de lote, `radius-xl` 20 para cartões e painéis, `radius-pill` para chips, selos e filtros.
- Telas amplas: margens `space-8`, cartões `shadow-card` com `space-5` de padding, gap `space-4`. Telas de trabalho: tabela num único cartão, linhas de `size-row` (32px). A barra lateral não depende da tela: fica completa (`size-sidebar`) ou recolhida (`size-rail`) conforme o usuário escolheu, pelo botão do pé da barra ou por Ctrl+B.
- Sombra só para separar objetos de `bg`: `shadow-card` em cartões (no escuro vira contorno de 1px), `shadow-pop` em popovers e diálogos, `shadow-float` na barra de lote. Nunca sombra dentro de cartão.
- Bordas: `line` para divisores; `line-strong` para contornos de controles (3:1). Tracejado tem significado: algo ainda não definido ou opcional (previsto, sem categoria, adicionar, modo avançado).

## Iconografia

- **Lucide** (ISC), traço 2px, cantos redondos, 16px em controles, 18px na navegação, 12–13px em selos. Instale `lucide-svelte` ou copie os SVGs; sempre `currentColor`.
- Ícones de referência: início `house`, contas `wallet`, planejar `calendar-clock`, organizar (tags, favorecidos, regras) `tags`, importar `download`, orçamentos `target`, relatórios `bar-chart-3` (`chart-column` nas versões novas do Lucide), configurações `sliders-horizontal`, mais ações da linha `ellipsis`, ajustar saldo inicial `scale`, escolher mês ou data `calendar-days`, trocar de livro `chevrons-up-down` (no botão do livro aberto, no topo da barra), sincronização `cloud-check` / `cloud-upload` / `cloud-download` / `git-branch` / `lock`, gastei `minus`, recebi `plus`, transferência `arrow-left-right`, cartão `credit-card`, regra `zap`, sugestão `lightbulb`, corrigida `pencil`, duplicada `copy`, previsto `clock` com traço tracejado, conciliado `circle-check`, compensado `check`, atrasada `triangle-alert`.
- Ícone sozinho só em botões universais (fechar, mais, navegar) e sempre com `aria-label`.

## Telas

Seis destinos na barra, nesta ordem (Ctrl+1…6): **Início**, **Contas**, **Planejar** (contas fixas, orçamento, sugestões) e **Relatórios**; no pé da barra, **Organizar** (tags, favorecidos, regras) e **Configurações**. As abas de Planejar e Organizar são navegações (`?aba=`), então o botão voltar e os links funcionam. Fora da barra: **Importar extrato** (abre de Contas, do registro, do Início ou ao soltar um arquivo; Contas fica marcada), Sincronização e a escolha de versão.

Todas as telas ficam numa coluna centralizada de até `size-content` (1280px), com margem `space-8` (veja Page). Avisos da página usam uma faixa (Strip). Diálogos de criação seguem Diálogos de criação.

## Foco, teclado e movimento

- Foco visível em todo elemento interativo: `outline: 2px solid var(--focus-ring)` com 2px de afastamento, só em `:focus-visible`. Em linhas de tabela, `inset 0 0 0 2px`.
- Atalhos globais que existem no app: **N** novo lançamento; **G**, **R**, **T** e **C** abrem o novo lançamento já no tipo (Gastei, Recebi, Transferi, Comprei no cartão); **I** importar extrato; **Ctrl+1…6** as seis telas da barra, na ordem em que aparecem; **Ctrl+B** recolhe e expande a barra; **Ctrl+F** vai para o filtro de texto (só nas telas de lançamentos, que mostram o atalho no campo; fora delas o Ctrl+F não faz nada); **?** a lista de atalhos. A lista é gerada do mesmo registro da barra, então as duas nunca divergem. Todas as teclas, menos a do **?**, podem ser trocadas em Configurações › Atalhos do teclado; toda dica de tecla (`fp-kbd` em botões e campos) mostra a tecla em vigor, e some quando o atalho fica sem tecla.
- **Ctrl+K** abre a barra de comandos; **/** abre a mesma barra no modo pesquisa.
- Movimento curto e funcional: `duration-fast` para hover, `duration-base` para popovers, `duration-slow` para painéis, curva `easing-standard`. Com `prefers-reduced-motion`, nada anima.

## Marca

- Nome escrito "FinancePlus", em Manrope 800, com "Plus" em `accent-ink`. Ícone do app: quadrado arredondado em `accent` com um sinal de mais em `on-accent` (grupo Marca).

## Consumindo no app

1. Copie `fonts/manrope-latin-wght-normal.woff2` para os assets do frontend e use o `tokens.css` gerado por este sistema (variáveis `--<token>`, com `[data-theme="dark"]`).
2. Importe `components/bundle.css` uma vez. Cada componente é marcação semântica com classes `fp-*`; transforme em `.svelte` com as props descritas no README de cada um.
3. Ponha a classe `fp` no elemento raiz do app e `data-theme` no `<html>`.
4. Siga as seções Valores e números, Selos e status, Tabelas e densidade, Visualização de dados e Diálogos de criação para as regras de conteúdo.
