<script lang="ts">
  import FolderSync from "@lucide/svelte/icons/folder-sync";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import KeyRound from "@lucide/svelte/icons/key-round";
  import Lock from "@lucide/svelte/icons/lock";
  import type { LedgerSummary } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatTimestampDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH, passwordProblem } from "$lib/ledgerPassword";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import AddFromFolderFlow from "./AddFromFolderFlow.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";
  import TextField from "$lib/components/TextField.svelte";

  // One dialog state per action; `error` is the translated message of the last failed attempt.
  let createOpen = $state(false);
  let createName = $state("");
  let createError = $state("");

  let renameTarget = $state<LedgerSummary | null>(null);
  let renameOpen = $state(false);
  let renameName = $state("");
  let renameError = $state("");

  let deleteTarget = $state<LedgerSummary | null>(null);
  let deleteOpen = $state(false);
  let deleteTyped = $state("");
  let deleteError = $state("");

  // Open password (an app lock). "unlock" asks before opening a locked ledger; the others are the
  // set / change / remove flow, which starts from the manage dialog when the ledger is locked.
  // Passwords live only in these fields and are cleared as soon as a dialog closes.
  let unlockTarget = $state<LedgerSummary | null>(null);
  let unlockOpen = $state(false);
  let unlockPassword = $state("");
  let unlockError = $state("");
  let unlockInput = $state<HTMLInputElement>();

  let passwordTarget = $state<LedgerSummary | null>(null);
  let manageOpen = $state(false);
  let setOpen = $state(false);
  let changeOpen = $state(false);
  let removeOpen = $state(false);
  let currentPassword = $state("");
  let newPassword = $state("");
  let repeatPassword = $state("");
  let passwordError = $state("");

  // The preselected row gets focus on startup (Enter opens it), but Chromium paints the focus ring
  // for an autofocused element as if the keyboard put it there. The ring stays hidden until the user
  // moves with the keyboard or the focus leaves that row.
  let quietFocus = $state(true);
  function wakeFocus(event: KeyboardEvent) {
    if (event.key !== "Enter" && event.key !== " ") quietFocus = false;
  }

  let loadError = $state("");
  let addFlow = $state<AddFromFolderFlow>();

  $effect(() => {
    ledgerState.refresh().catch((error) => (loadError = errorMessage(error)));
  });

  function startCreate() {
    createName = "";
    createError = "";
    createOpen = true;
  }

  async function create() {
    try {
      await ledgerState.create(createName);
    } catch (error) {
      createError = errorMessage(error);
      return false; // keep the dialog open
    }
  }

  function startRename(ledger: LedgerSummary) {
    renameTarget = ledger;
    renameName = ledger.name;
    renameError = "";
    renameOpen = true;
  }

  async function rename() {
    if (!renameTarget) return;
    try {
      const renamed = await ledgerState.rename(renameTarget.id, renameName);
      toasts.push({ title: m.toast_ledger_renamed({ name: renamed.name }), tone: "success" });
    } catch (error) {
      renameError = errorMessage(error);
      return false;
    }
  }

  function startDelete(ledger: LedgerSummary) {
    deleteTarget = ledger;
    deleteTyped = "";
    deleteError = "";
    deleteOpen = true;
  }

  async function remove() {
    if (!deleteTarget) return;
    const { id, name } = deleteTarget;
    try {
      await ledgerState.remove(id, deleteTyped);
      toasts.push({ title: m.toast_ledger_deleted({ name }), detail: m.toast_ledger_deleted_detail(), tone: "success" });
    } catch (error) {
      deleteError = errorMessage(error);
      return false;
    }
  }

  function clearPasswords() {
    unlockPassword = currentPassword = newPassword = repeatPassword = "";
    unlockError = passwordError = "";
  }

  function startPassword(ledger: LedgerSummary) {
    passwordTarget = ledger;
    clearPasswords();
    if (ledger.locked) manageOpen = true;
    else setOpen = true;
  }

  function startChange() {
    clearPasswords();
    manageOpen = false;
    changeOpen = true;
  }

  function startRemove() {
    clearPasswords();
    manageOpen = false;
    removeOpen = true;
  }

  /** The message for a new password that is not acceptable yet, or "" when it is fine. */
  function newPasswordProblem(): string {
    switch (passwordProblem(newPassword, repeatPassword)) {
      case "too_short":
        return m.error_ledger_password_too_short({ min: String(MIN_PASSWORD_LENGTH) });
      case "too_long":
        return m.error_ledger_password_too_long({ max: String(MAX_PASSWORD_LENGTH) });
      case "mismatch":
        return m.ledger_password_mismatch();
      default:
        return "";
    }
  }

  async function runPassword(action: (id: string) => Promise<unknown>, toast: string) {
    if (!passwordTarget) return;
    try {
      await action(passwordTarget.id);
      toasts.push({ title: toast, tone: "success" });
      clearPasswords();
    } catch (error) {
      passwordError = errorMessage(error);
      return false; // keep the dialog open
    }
  }

  function setPassword() {
    const problem = newPasswordProblem();
    if (problem) {
      passwordError = problem;
      return false;
    }
    const name = passwordTarget?.name ?? "";
    return runPassword((id) => ledgerState.setPassword(id, newPassword), m.toast_ledger_password_set({ name }));
  }

  function changePassword() {
    const problem = newPasswordProblem();
    if (problem) {
      passwordError = problem;
      return false;
    }
    const name = passwordTarget?.name ?? "";
    return runPassword(
      (id) => ledgerState.changePassword(id, currentPassword, newPassword),
      m.toast_ledger_password_changed({ name }),
    );
  }

  function removePassword() {
    const name = passwordTarget?.name ?? "";
    return runPassword((id) => ledgerState.removePassword(id, currentPassword), m.toast_ledger_password_removed({ name }));
  }

  async function unlock() {
    if (!unlockTarget) return;
    try {
      await ledgerState.open(unlockTarget.id, unlockPassword);
      unlockPassword = "";
    } catch (error) {
      // One generic message for any failure; the field is emptied and focused for another try.
      unlockError = errorMessage(error);
      unlockPassword = "";
      unlockInput?.focus();
      return false;
    }
  }

  async function open(ledger: LedgerSummary) {
    if (ledger.locked) {
      unlockTarget = ledger;
      clearPasswords();
      unlockOpen = true;
      return;
    }
    try {
      await ledgerState.open(ledger.id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      ledgerState.refresh().catch(() => {});
    }
  }
</script>

<svelte:window onkeydown={wakeFocus} />

<main class="picker">
  <header class="head">
    <div class="title">
      <h1 class="text-title-1">{m.picker_title()}</h1>
      <p class="fp-muted">{m.picker_text()}</p>
    </div>
    {#if !loadError && ledgerState.ledgers.length > 0}
      <!-- Next to the title, so they stay in view however long the list is. -->
      <div class="actions">
        <Button variant="secondary" icon={Plus} onclick={startCreate}>{m.ledger_new()}</Button>
        <!-- Adding a ledger from a sync folder is a once-per-machine step: it stays in this menu. -->
        <RowActions label={m.ledger_more_add()} items={[{ label: m.sync_add_button(), icon: FolderSync, onselect: () => addFlow?.start() }]} />
      </div>
    {/if}
  </header>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if ledgerState.ledgers.length === 0}
    <div class="fp-card center">
      <EmptyState
        icon={BookOpen}
        title={m.ledger_empty_title()}
        text={m.ledger_empty_text()}
        actions={[
          { label: m.ledger_new(), variant: "primary", onclick: startCreate },
          { label: m.sync_add_button(), variant: "secondary", onclick: () => addFlow?.start() },
        ]}
      />
    </div>
  {:else}
    <ul class="list">
      {#each ledgerState.ledgers as ledger, index (ledger.id)}
        <li class="fp-card row">
          <!-- The whole row opens the ledger; the rest lives in the row menu. The most recently opened
               ledger comes first and is the preselected one: it has focus. -->
          <!-- svelte-ignore a11y_autofocus -->
          <button
            type="button"
            class={["open", index === 0 && "open--first", index === 0 && quietFocus && "open--quiet"]}
            aria-label={m.ledger_open_named({ name: ledger.name })}
            autofocus={index === 0}
            onblur={index === 0 ? () => document.hasFocus() && (quietFocus = false) : undefined}
            onclick={() => open(ledger)}
          >
          <span class="fp-avatar" aria-hidden="true">{[...ledger.name][0]?.toUpperCase()}</span>
          <div class="info">
            <strong class="text-body-strong name">
              {ledger.name}
              {#if ledger.locked}
                <Lock class="fp-ico fp-ico--sm lock" aria-label={m.ledger_locked()} role="img" />
              {/if}
            </strong>
            <span class="text-caption fp-muted">
              {ledger.lastOpened
                ? m.ledger_last_opened({ date: formatTimestampDate(ledger.lastOpened) })
                : m.ledger_never_opened()}
            </span>
          </div>
          <ChevronRight class="fp-ico go" aria-hidden="true" />
          </button>
          <RowActions
            label={m.row_menu_aria({ name: ledger.name })}
            items={[
              { label: m.ledger_rename(), ariaLabel: m.ledger_rename_named({ name: ledger.name }), icon: Pencil, onselect: () => startRename(ledger) },
              { label: m.ledger_password_label(), ariaLabel: m.ledger_password_named({ name: ledger.name }), icon: KeyRound, onselect: () => startPassword(ledger) },
              { label: m.ledger_delete(), ariaLabel: m.ledger_delete_named({ name: ledger.name }), icon: Trash2, tone: "negative", onselect: () => startDelete(ledger) },
            ]}
          />
        </li>
      {/each}
    </ul>
  {/if}
</main>

<AddFromFolderFlow
  bind:this={addFlow}
  onadded={(ledger) => open(ledger)}
  onopen={(id) => {
    const ledger = ledgerState.ledgers.find((l) => l.id === id);
    if (ledger) open(ledger);
  }}
/>

<Dialog
  bind:open={createOpen}
  title={m.ledger_create_title()}
  description={m.ledger_create_text()}
  confirmLabel={m.ledger_create_confirm()}
  confirmDisabled={!createName.trim()}
  onconfirm={create}
>
  <!-- svelte-ignore a11y_autofocus -->
  <TextField
    label={m.ledger_name_label()}
    hint={m.ledger_name_hint()}
    error={createError}
    bind:value={createName}
    oninput={() => (createError = "")}
    data-autofocus
    autocomplete="off"
  />
</Dialog>

<Dialog
  bind:open={renameOpen}
  title={m.ledger_rename_title({ name: renameTarget?.name ?? "" })}
  confirmLabel={m.ledger_rename_confirm()}
  confirmDisabled={!renameName.trim()}
  onconfirm={rename}
>
  <TextField
    label={m.ledger_name_label()}
    error={renameError}
    bind:value={renameName}
    oninput={() => (renameError = "")}
    data-autofocus
    autocomplete="off"
  />
</Dialog>

<Dialog
  bind:open={deleteOpen}
  title={m.ledger_delete_title({ name: deleteTarget?.name ?? "" })}
  description={m.ledger_delete_text()}
  tone="danger"
  confirmLabel={m.ledger_delete_confirm()}
  confirmDisabled={deleteTyped !== deleteTarget?.name}
  onconfirm={remove}
>
  <TextField
    label={m.ledger_delete_confirm_label()}
    error={deleteError}
    bind:value={deleteTyped}
    oninput={() => (deleteError = "")}
    data-autofocus
    autocomplete="off"
  />
</Dialog>

<Dialog
  bind:open={unlockOpen}
  title={m.ledger_unlock_title({ name: unlockTarget?.name ?? "" })}
  description={m.ledger_unlock_text()}
  confirmLabel={m.ledger_unlock_confirm()}
  confirmDisabled={!unlockPassword}
  onconfirm={unlock}
  oncancel={clearPasswords}
>
  <PasswordField
    label={m.ledger_password_label()}
    error={unlockError}
    bind:value={unlockPassword}
    bind:input={unlockInput}
    oninput={() => (unlockError = "")}
    data-autofocus
  />
</Dialog>

<Dialog
  bind:open={setOpen}
  title={m.ledger_password_set_title({ name: passwordTarget?.name ?? "" })}
  description={m.ledger_password_lock_note()}
  confirmLabel={m.ledger_password_set_confirm()}
  confirmDisabled={!newPassword || !repeatPassword}
  onconfirm={setPassword}
  oncancel={clearPasswords}
>
  <p class="fp-hint">{m.ledger_password_no_recovery()}</p>
  <PasswordField
    label={m.ledger_password_new()}
    hint={m.ledger_password_hint({ min: String(MIN_PASSWORD_LENGTH) })}
    bind:value={newPassword}
    oninput={() => (passwordError = "")}
    data-autofocus
  />
  <PasswordField
    label={m.ledger_password_repeat()}
    error={passwordError}
    bind:value={repeatPassword}
    oninput={() => (passwordError = "")}
  />
</Dialog>

<Dialog
  bind:open={manageOpen}
  title={m.ledger_password_manage_title({ name: passwordTarget?.name ?? "" })}
  description={m.ledger_password_manage_text()}
  hideActions
>
  <p class="fp-hint">{m.ledger_password_lock_note()}</p>
  <p class="fp-hint">{m.ledger_password_no_recovery()}</p>
  <div class="dialog-actions">
    <Button variant="quiet" onclick={() => (manageOpen = false)}>{m.action_close()}</Button>
    <Button variant="secondary" onclick={startRemove}>{m.ledger_password_remove()}</Button>
    <Button variant="primary" data-autofocus onclick={startChange}>{m.ledger_password_change()}</Button>
  </div>
</Dialog>

<Dialog
  bind:open={changeOpen}
  title={m.ledger_password_change_title({ name: passwordTarget?.name ?? "" })}
  description={m.ledger_password_no_recovery()}
  confirmLabel={m.ledger_password_change()}
  confirmDisabled={!currentPassword || !newPassword || !repeatPassword}
  onconfirm={changePassword}
  oncancel={clearPasswords}
>
  <PasswordField
    label={m.ledger_password_current()}
    bind:value={currentPassword}
    oninput={() => (passwordError = "")}
    data-autofocus
  />
  <PasswordField
    label={m.ledger_password_new()}
    hint={m.ledger_password_hint({ min: String(MIN_PASSWORD_LENGTH) })}
    bind:value={newPassword}
    oninput={() => (passwordError = "")}
  />
  <PasswordField
    label={m.ledger_password_repeat()}
    error={passwordError}
    bind:value={repeatPassword}
    oninput={() => (passwordError = "")}
  />
</Dialog>

<Dialog
  bind:open={removeOpen}
  title={m.ledger_password_remove_title({ name: passwordTarget?.name ?? "" })}
  description={m.ledger_password_remove_text()}
  tone="danger"
  confirmLabel={m.ledger_password_remove()}
  confirmDisabled={!currentPassword}
  onconfirm={removePassword}
  oncancel={clearPasswords}
>
  <PasswordField
    label={m.ledger_password_current()}
    error={passwordError}
    bind:value={currentPassword}
    oninput={() => (passwordError = "")}
    data-autofocus
  />
</Dialog>

<style>
  .dialog-actions {
    display: flex;
    justify-content: flex-end;
    gap: var(--space-2);
    margin-top: var(--space-4);
  }
  .name :global(.lock) {
    display: inline-block;
    vertical-align: -2px;
    margin-left: var(--space-1);
    color: var(--ink-muted);
  }
  .picker {
    box-sizing: border-box;
    width: 100%;
    max-width: 720px;
    height: 100%;
    margin: 0 auto;
    padding: var(--space-8) clamp(var(--space-4), 5vw, var(--space-8));
    overflow: auto;
    display: flex;
    flex-direction: column;
    /* Centered vertically, but "safe": a long list scrolls from the top instead of being cut. */
    justify-content: safe center;
    gap: var(--space-6);
  }
  h1,
  p {
    margin: 0;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    justify-content: space-between;
    gap: var(--space-3) var(--space-5);
  }
  .title {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  /* A long list scrolls inside itself: the title and the add buttons stay in view. */
  .list {
    flex: 0 1 auto;
    min-height: 0;
    overflow-y: auto;
    list-style: none;
    margin: 0;
    padding: 2px;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .row {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    padding: var(--space-2);
  }
  .open {
    flex: 1;
    min-width: 0;
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-2);
    border: 0;
    border-radius: var(--radius-md);
    background: transparent;
    color: inherit;
    font: inherit;
    text-align: left;
    cursor: pointer;
  }
  .open:hover {
    background: var(--surface-hover);
  }
  .open:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: -2px;
  }
  .open--quiet:focus-visible {
    outline: none;
  }
  .open :global(.go) {
    color: var(--ink-muted);
  }
  .info {
    flex: 1 1 9rem;
    min-width: 0;
    display: flex;
    flex-direction: column;
  }
  .name {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: var(--space-2);
    justify-content: flex-start;
    gap: var(--space-3);
  }
  .center {
    display: flex;
    justify-content: center;
  }
</style>
