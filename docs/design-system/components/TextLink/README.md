# TextLink

Link de texto: leva a outro lugar ou faz uma ação pequena dentro de uma frase ("Regras", "Informar saldo inicial", "Ver só essas contas").

**Marcação:** `a` (ou `button` quando não navega) sem borda nem fundo, sublinhado só no hover e no foco (`text-underline-offset: 2px`). Svelte: `TextLink.svelte` com props `href` ou `onclick`, `tone` (`action` | `name`) e `truncate`.

- `action`: cor `accent-ink`. Uma ação ou um destino escrito na frase.
- `name`: cor do texto ao redor. O nome de algo que abre o seu lugar (uma conta, um arquivo de importação, um lançamento); `truncate` corta com "…" numa linha.
- Nunca a cor e o sublinhado padrões do navegador.
- Voltar para a tela anterior é BackLink: "← Contas" em `ink-muted`, acima do título (veja Page).
