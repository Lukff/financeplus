# DateInput

Campo de data no formato dd/mm/aaaa, digitável por teclado, com atalhos Hoje, Ontem e Anteontem e um calendário opcional.

**Marcação:** `.fp-field` > `.fp-control` com `input.fp-input.fp-tnum` e um IconButton de calendário; atalhos em `.fp-quick` com `aria-pressed`; calendário em `.fp-popover` > `.fp-cal` (hoje: `.is-today`, escolhido: `aria-pressed="true"`, outros meses: `.is-out`). Svelte: props `value` (ISO `2026-10-19`, bind), `label`, `quick` (bool), `min`, `max`.

- Aceita entradas curtas: "19" usa o mês e ano correntes; "19/10" usa o ano corrente.
- ↑ e ↓ somam ou tiram um dia; PgUp e PgDn, um mês; H volta para hoje.
- O calendário abre com Alt+↓ ou pelo botão, começa no domingo e fecha com Esc.
- Meses aparecem como "out/2026" em filtros e cabeçalhos, "outubro de 2026" no calendário.
- Hora é opcional e separada (só ordena lançamentos do mesmo dia).
