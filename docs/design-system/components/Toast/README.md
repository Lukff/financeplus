# Toast

Short, passing notice in the bottom right corner, which confirms an action or reports an error and offers at most one action.

**Markup:** `.fp-toast` (`--success` or `--error`) with `role="status"` (or `role="alert"` for an error) > `.fp-toast-ico` + `.fp-toast-text` (main line and `small`) + one `button`. Inverted background (`ink` with `bg` text) in both themes. Svelte: a `toasts` store with `push({title, detail?, tone?, action?, timeout?})`; `ToastHost.svelte` stacks up to three, `z-toast`.

- Success goes away in 6 s; an error stays until closed. So does a notice nothing on screen asked for and that would be missed in 6 s, such as a newer version found when the app opens.
- Every action that changes data in batch (import, batch edit, delete) shows "Desfazer".
- An error says what happened and what is still safe, without apologizing.
- Do not use it for information the user needs to keep; there is the panel or a Dialog for that.
- Ctrl+Z undoes the last action while the toast is visible.
