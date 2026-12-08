<script lang="ts">
  import { tick } from "svelte";
  import { logFailure } from "$lib/logFailure";
  import FolderSync from "@lucide/svelte/icons/folder-sync";
  import ChevronRight from "@lucide/svelte/icons/chevron-right";
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import Monitor from "@lucide/svelte/icons/monitor";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import KeyRound from "@lucide/svelte/icons/key-round";
  import Lock from "@lucide/svelte/icons/lock";
  import { SyncService, type LedgerSummary } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatTimestampDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH, passwordProblem } from "$lib/ledgerPassword";
  import { UI_CURRENCIES, currencySymbol } from "$lib/currency";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import AddFromFolderFlow from "./AddFromFolderFlow.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import RowActions from "$lib/components/RowActions.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";
  import Segment from "$lib/components/Segment.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import TextField from "$lib/components/TextField.svelte";
  import ProfileAvatar from "$lib/components/ProfileAvatar.svelte";
  import ProfileLookPicker from "$lib/components/ProfileLookPicker.svelte";

  let createOpen = $state(false);
  let createName = $state("");
  let createCurrency = $state("BRL");
  let createColor = $state("");
  let createIcon = $state("");
  let createError = $state("");
  let createProtect = $state(false);

  let renameTarget = $state<LedgerSummary | null>(null);
  let renameOpen = $state(false);
  let renameName = $state("");
  let renameError = $state("");

  let deleteTarget = $state<LedgerSummary | null>(null);
  let deleteOpen = $state(false);
  let deleteTyped = $state("");
  let deleteError = $state("");

  // Keep passwords only in local state and clear them when any dialog closes.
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
  let askOffOpen = $state(false);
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
  let computerOpen = $state(false);
  let computerRow = $state<HTMLDivElement>();
  async function closeComputer() {
    computerOpen = false;
    await tick();
    computerRow?.querySelector("button")?.focus();
  }
  let addFlow = $state<AddFromFolderFlow>();

  $effect(() => {
    ledgerState.refresh().catch((error) => (loadError = errorMessage(error)));
  });

  // Without an OS keyring the password has nowhere to live: protecting a livro is not offered.
  let keyring = $state(true);
  $effect(() => {
    SyncService.VaultAvailable()
      .then((available) => (keyring = available))
      .catch(logFailure);
  });

  function startCreate() {
    createName = "";
    createCurrency = "BRL";
    createColor = "";
    createIcon = "";
    createError = "";
    createProtect = false;
    clearPasswords();
    createOpen = true;
  }

  async function create() {
    if (createProtect) {
      const problem = newPasswordProblem();
      if (problem) {
        passwordError = problem;
        return false;
      }
    }
    try {
      await ledgerState.create(createName, createProtect ? newPassword : "", createCurrency, {
        color: createColor,
        icon: createIcon,
      });
      clearPasswords();
    } catch (error) {
      createError = errorMessage(error);
      return false;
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
      toasts.push({
        title: m.toast_ledger_deleted({ name }),
        detail: m.toast_ledger_deleted_detail(),
        tone: "success",
      });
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
    if (ledger.hasPassword) manageOpen = true;
    else setOpen = true;
  }

  function startChange() {
    clearPasswords();
    manageOpen = false;
    changeOpen = true;
  }

  async function changeAsk(ask: boolean) {
    if (!passwordTarget) return;
    if (!ask) {
      clearPasswords();
      manageOpen = false;
      askOffOpen = true;
      return;
    }
    const name = passwordTarget.name;
    try {
      passwordTarget = await ledgerState.setAskPassword(passwordTarget.id, true);
      toasts.push({ title: m.toast_ledger_password_ask_on({ name }), tone: "success" });
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    }
  }

  function stopAsking() {
    const name = passwordTarget?.name ?? "";
    return runPassword(
      (id) => ledgerState.setAskPassword(id, false, currentPassword),
      m.toast_ledger_password_ask_off({ name }),
    );
  }

  function startRemove() {
    clearPasswords();
    manageOpen = false;
    removeOpen = true;
  }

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
      return false;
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
    return runPassword(
      (id) => ledgerState.removePassword(id, currentPassword),
      m.toast_ledger_password_removed({ name }),
    );
  }

  async function unlock() {
    if (!unlockTarget) return;
    try {
      await ledgerState.open(unlockTarget.id, unlockPassword);
      unlockPassword = "";
    } catch (error) {
      unlockError = errorMessage(error);
      unlockPassword = "";
      unlockInput?.focus();
      return false;
    }
  }

  async function open(ledger: LedgerSummary, password = "") {
    if (ledger.locked && !password) {
      unlockTarget = ledger;
      clearPasswords();
      unlockOpen = true;
      return;
    }
    try {
      await ledgerState.open(ledger.id, password);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      ledgerState.refresh().catch(logFailure);
    }
  }
</script>

<svelte:window onkeydown={wakeFocus} />

<main class="picker">
  {#if computerOpen}
    {#await import("./Settings.svelte") then { default: Settings }}
      <Settings onback={closeComputer} />
    {/await}
  {:else}
    <header class="head">
      <div class="title">
        <h1 class="text-title-1">{m.picker_title()}</h1>
        <p class="fp-muted">{m.picker_text()}</p>
      </div>
      <div class="actions">
        {#if !loadError}
          {#if ledgerState.ledgers.length > 0}
            <Button variant="secondary" icon={Plus} onclick={startCreate}>{m.ledger_new()}</Button>
          {/if}
          <!-- Adding a ledger from a sync folder is a once-per-machine step: it stays in this menu. -->
          <RowActions
            label={m.ledger_more_add()}
            items={[{ label: m.sync_add_button(), icon: FolderSync, onselect: () => addFlow?.start() }]}
          />
        {/if}
      </div>
    </header>

    {#if loadError}
      <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
    {:else if ledgerState.ledgers.length === 0}
      <div class="fp-card fp-card--center">
        <EmptyState
          icon={BookOpen}
          title={m.ledger_empty_title()}
          text={m.ledger_empty_text()}
          actions={[{ label: m.ledger_new(), variant: "primary", onclick: startCreate }]}
        />
      </div>
    {:else}
      <ul class="list">
        {#each ledgerState.ledgers as ledger, index (ledger.id)}
          <li class="fp-card row">
            <!-- Preselect and focus the most recently opened ledger. -->
            <!-- svelte-ignore a11y_autofocus -->
            <button
              type="button"
              class={["open", index === 0 && "open--first", index === 0 && quietFocus && "open--quiet"]}
              aria-label={m.ledger_open_named({ name: ledger.name })}
              autofocus={index === 0}
              onblur={index === 0 ? () => document.hasFocus() && (quietFocus = false) : undefined}
              onclick={() => open(ledger)}
            >
              <ProfileAvatar color={ledger.color} icon={ledger.icon} />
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
              reveal
              label={m.row_menu_aria({ name: ledger.name })}
              items={[
                {
                  label: m.ledger_rename(),
                  ariaLabel: m.ledger_rename_named({ name: ledger.name }),
                  icon: Pencil,
                  onselect: () => startRename(ledger),
                },
                {
                  label: m.ledger_password_label(),
                  ariaLabel: m.ledger_password_named({ name: ledger.name }),
                  icon: KeyRound,
                  onselect: () => startPassword(ledger),
                },
                {
                  label: m.ledger_delete(),
                  ariaLabel: m.ledger_delete_named({ name: ledger.name }),
                  icon: Trash2,
                  tone: "negative",
                  onselect: () => startDelete(ledger),
                },
              ]}
            />
          </li>
        {/each}
      </ul>
    {/if}
    <div class="fp-row" bind:this={computerRow}>
      <Button variant="quiet" icon={Monitor} onclick={() => (computerOpen = true)}>{m.settings_tab_computer()}</Button>
    </div>
  {/if}
</main>

<AddFromFolderFlow
  bind:this={addFlow}
  onadded={(ledger, password) => open(ledger, password)}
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
  confirmDisabled={!createName.trim() || (createProtect && (!newPassword || !repeatPassword))}
  onconfirm={create}
  oncancel={clearPasswords}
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
  <div class="fp-field">
    <span class="fp-label" id="create-ledger-currency">{m.ledger_currency_label()}</span>
    <Segment
      labelledby="create-ledger-currency"
      options={UI_CURRENCIES.map((c) => ({
        value: c,
        label:
          c === "USD"
            ? m.currency_name_usd({ symbol: currencySymbol(c) })
            : m.currency_name_brl({ symbol: currencySymbol(c) }),
      }))}
      bind:value={createCurrency}
    />
    <p class="fp-hint">{m.ledger_currency_hint()}</p>
  </div>
  <ProfileLookPicker bind:color={createColor} bind:icon={createIcon} />
  <label class="fp-check">
    <input type="checkbox" bind:checked={createProtect} disabled={!keyring} onchange={() => (passwordError = "")} />
    {m.ledger_create_protect()}
  </label>
  {#if !keyring}
    <p class="fp-hint" data-testid="ledger-no-keyring">{m.ledger_password_no_keyring()}</p>
  {:else if createProtect}
    <p class="fp-hint">{m.ledger_password_lock_note()}</p>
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
  {/if}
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
  confirmDisabled={!keyring || !newPassword || !repeatPassword}
  onconfirm={setPassword}
  oncancel={clearPasswords}
>
  {#if !keyring}
    <p class="fp-hint" data-testid="ledger-no-keyring">{m.ledger_password_no_keyring()}</p>
  {/if}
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
  <Switch
    label={m.ledger_password_ask_label()}
    description={m.ledger_password_ask_hint()}
    checked={passwordTarget?.locked ?? false}
    onchange={changeAsk}
    testid="ledger-password-ask"
  />
  <p class="fp-hint">{m.ledger_password_lock_note()}</p>
  <p class="fp-hint">{m.ledger_password_no_recovery()}</p>
  <div class="fp-dialog-actions">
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
  bind:open={askOffOpen}
  title={m.ledger_password_ask_off_title({ name: passwordTarget?.name ?? "" })}
  description={m.ledger_password_ask_off_text()}
  confirmLabel={m.ledger_password_ask_off_confirm()}
  confirmDisabled={!currentPassword}
  onconfirm={stopAsking}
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
</style>
