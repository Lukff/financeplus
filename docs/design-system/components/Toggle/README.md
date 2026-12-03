# Toggle

On and off switch for preferences that take effect immediately, with no save button.

**Markup:** `<label class="fp-check"><input type="checkbox" role="switch" class="fp-switch">Texto</label>`. Svelte: props `checked` (bind), `label`, `description` (text below, optional), `disabled`.

- The label describes the on state ("Mostrar previstos"), never a question.
- Use it for persistent filters (forecasts in the register) and settings (sync on close, ledger password).
- If the change has a consequence the user needs to understand, put the explanation right below. Example: when turning on the ledger password, say that it only blocks opening through the app and does not encrypt the file.
- In forms with "Salvar", use Checkbox.
