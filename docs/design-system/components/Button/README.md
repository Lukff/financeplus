# Button

Text action button, in six variants and three sizes; use a single primary per screen area.

**Markup:** `<button type="button" class="fp-btn fp-btn--primary">`. Svelte: `Button.svelte` with props `variant` (`primary` | `secondary` | `soft` | `ghost` | `quiet` | `danger`), `size` (`sm` | `md` | `lg`), `icon` (Lucide name, optional), `shortcut` (kbd text, optional), `disabled` and the content in the slot.

- `primary`: the action that completes the task ("Novo lançamento", "Importar", "Salvar"). One per card, panel or dialog.
- `secondary`: actions of equal importance side by side, on `bg` (gets `shadow-card`).
- `soft`: suggested action inside an already highlighted context ("Criar regra" in the correction prompt).
- `ghost`: secondary action that looks like a link ("Ajustar", "Ver tudo").
- `quiet`: dismiss ("Cancelar", "Agora não").
- `danger`: only in the confirmation of something that erases data ("Excluir perfil", "Desfazer importação"). Never as the first option of a menu.

**Do:** verbs in the infinitive or in the user's past tense ("Importar 13 lançamentos", "Gastei"); say the number when it matters. Show the shortcut with `fp-kbd` when there is one. **Don't:** two primaries together; icon without text (use IconButton); text in capitals.

**Sizes:** `md` (`size-control`, 36px) everywhere; `sm` (30px) only inside a card header, a row, a filter bar or a popover; `lg` (42px) only on the main action of a creation dialog ("Salvar" in the new entry dialog). A text link is not a button: use TextLink.

Keyboard: Enter and Space activate; the `focus-ring` ring appears only with `:focus-visible`.
