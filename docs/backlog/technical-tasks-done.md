# Technical tasks and changes done outside a story

> Finished technical tasks and changes that shipped without a backlog story, one line each, oldest first.
> Contracts and conventions they set are in [`technical-decisions.md`](../technical-decisions.md); open
> tasks stay in [`backlog.md`](../backlog.md).

## Changes without a story

- **24/10/2026, bring back a deleted livro from its sync folder:** choosing a folder whose livro is not on
  this computer offers "Trazer o livro", which runs the add-from-folder flow (`sync_folder_other_ledger`
  carries `ledger_id` and `registered_here`).
- **03/11/2026, Orçamento rows and chart axes:** budget rows grow with their content instead of
  overlapping in the fixed-height `.fp-tr`; chart x axes drop overlapping labels; month names capitalize
  the first letter only ("Novembro de 2026").
- **12/11/2026, Início "Próximas contas":** name alone on the first line and state on the second, then
  reworked: overdue rows in one red block ("N contas atrasadas", "Resolver"), then "A seguir", one line per
  row with the amount read per Pomar.
- **12/11/2026, Início without the "Sem tags" card:** the "A revisar" strip is the one place for untagged
  entries; the Contas row badge covers the per-account shortcut.
- **12/11/2026, Início without the "Lançar agora" card:** redundant with "Novo lançamento" (N) and the
  G/R/T shortcuts.
- **12/11/2026, Relatórios › Gastos limits:** the Mês a mês limit line was 100 times too high (centavos
  plotted against reais); every tag opens in Gastos and a single-tag filter shows its own limit line.
- **12/11/2026, simpler ledger picker:** the whole row opens the ledger; rename, password and delete in
  the row menu; "Novo livro" next to the title; a long list scrolls inside itself.
- **13/11/2026, overdue bills in Planejar:** "Próximos 30 dias" groups overdue entries in the same red
  block as Início, aligned with the rows under "A seguir".
- **13/11/2026, Início cards share one height** (`--home-card-height`, 420 px; content scrolls inside).
- **13/11/2026, account groups fold in Contas:** a group opens and closes from its name; the closed
  groups are kept per machine.
