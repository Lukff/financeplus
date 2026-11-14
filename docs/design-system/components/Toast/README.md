# Toast

Aviso curto e passageiro no canto inferior direito, que confirma uma ação ou relata um erro e oferece no máximo uma ação.

**Marcação:** `.fp-toast` (`--success` ou `--error`) com `role="status"` (ou `role="alert"` para erro) > `.fp-toast-ico` + `.fp-toast-text` (linha principal e `small`) + um `button`. Fundo invertido (`ink` com texto `bg`) nos dois temas. Svelte: um `toasts` store com `push({title, detail?, tone?, action?, timeout?})`; `ToastHost.svelte` empilha até três, `z-toast`.

- Sucesso some em 6 s; erro fica até ser fechado.
- Toda ação que altera dados em lote (importar, editar em lote, excluir) mostra Desfazer.
- Erro diz o que aconteceu e o que continua seguro, sem pedir desculpas.
- Não use para informação que o usuário precisa guardar; para isso, há o painel ou um Dialog.
- Ctrl+Z desfaz a última ação enquanto o toast estiver visível.
