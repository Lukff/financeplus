# Diálogos de criação

Padrão dos diálogos que criam algo: Novo lançamento, Novo agendamento, Nova conta, limite de orçamento. O componente Dialog dá a casca; estas regras dizem o que entra nela. A ideia: o caminho comum cabe numa olhada, e o raro está a um clique.

## O que aparece ao abrir

- No máximo **seis controles** visíveis ao abrir, onde for possível. Conta como controle cada campo, seletor ou grupo de botões; o botão de fechar e as ações do rodapé não contam.
- Tudo o que é raro vai para **"Mais opções"**, fechado por padrão: tags, favorecido, início e fim, meses, regra de fim de semana. É um botão com `aria-expanded`; a ordem do Tab segue a ordem visual.
- "Mais opções" abre sozinho ao editar algo que já usa uma dessas opções, e lembra o estado só até o app fechar.
- Fechado, o painel mostra uma linha de resumo ("Internet · ~R$ 119,90 · todo mês, no dia 12"), para o usuário ver o que será salvo sem abrir.

## Altura

- O diálogo aberto cabe em uma janela de **700 px de altura sem rolar**. Se o conteúdo passar disso, o que sobra vai para "Mais opções", não para uma barra de rolagem.
- Quando houver rolagem (janela mais baixa, "Mais opções" aberto), rola o corpo do diálogo; título e rodapé ficam fixos.
- O rodapé diz o que falta em vez de desabilitar em silêncio: "Falta: nome e valor", pelo `footerNote` do Dialog.

## Recorrência é uma frase

- Repetição não é um formulário de datas, é uma frase com lacunas escolhíveis: "Repete **todo mês**, no dia **12**". Os campos da frase são selects e números inline.
- Abaixo da frase, uma prévia das próximas cinco datas, com o dia da semana ("(era dom 05/04)" quando a data foi movida por fim de semana). A prévia confirma a frase; não repete o que ela já diz.

## Um apoio por campo, um nível de contêiner

- **Uma linha de apoio por campo**, no máximo (`fp-hint`, `ink-muted`, uma frase curta). Se o campo precisa de duas, o rótulo está ruim.
- **Um nível de contêiner**: o corpo do diálogo é o contêiner. Não ponha cartão, caixa tracejada ou fundo `surface-sunken` dentro dele, e muito menos uma caixa dentro de outra. Agrupe por espaço (`space-4` entre campos, `space-6` entre grupos) e por título de seção.
- Rótulos curtos e no vocabulário do usuário: "Quanto tem nela hoje? (opcional)", "Quanto deve hoje? (opcional)". Tipos de conta em grade 4×2 com nome curto; o nome inteiro vai em `aria-label` e `title`.

## O valor principal

- O valor principal do diálogo é o campo MoneyInput em tamanho `lg`: a caixa `fp-money` (52px) com o número em `text-amount-lg` (30/36, 800). É o número que salta primeiro no diálogo.
- Valores secundários (saldo inicial na Nova conta, por exemplo) ficam no tamanho `md`.
- Um diálogo tem um valor `lg` no máximo.

## Um anel de foco

- Um campo mostra **um único anel**: o `fp-control` desenha o anel em `:focus-within` e o controle de dentro (input, select, textarea) não soma o contorno genérico. Dois anéis é defeito.

## Ações

- Todo diálogo dispensável mostra `×` no cabeçalho à direita; `Esc` e `×` cancelam pelo mesmo caminho (`beforeCancel` e fechar).
- Cancelar (`quiet`) e a ação principal à direita, com o verbo e o objeto, como no Dialog. Diálogo sem ação pendente não tem Cancelar (veja Dialog). Diálogos de criação podem acrescentar uma nota discreta à esquerda do rodapé (`margin-right: auto` ou `footerNote`).
- Nos detalhes do lançamento, a leitura mostra "Saiu de" e "Foi para" para cada parte e nos totais; "Débito" e "Crédito" aparecem só depois de clicar em "Editar partes" / "Dividir este gasto".
