<script lang="ts">
  import Pencil from "@lucide/svelte/icons/pencil";
  import Plus from "@lucide/svelte/icons/plus";
  import Trash2 from "@lucide/svelte/icons/trash-2";
  import BookOpen from "@lucide/svelte/icons/book-open";
  import type { LedgerSummary } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatTimestampDate } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import IconButton from "$lib/components/IconButton.svelte";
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

  let loadError = $state("");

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

  async function open(ledger: LedgerSummary) {
    try {
      await ledgerState.open(ledger.id);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      ledgerState.refresh().catch(() => {});
    }
  }
</script>

<main class="picker">
  <header>
    <h1 class="text-title-1">{m.picker_title()}</h1>
    <p class="fp-muted">{m.picker_text()}</p>
  </header>

  {#if loadError}
    <p class="fp-hint fp-hint--error" role="alert">{loadError}</p>
  {:else if ledgerState.ledgers.length === 0}
    <div class="fp-card center">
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
          <span class="fp-avatar" aria-hidden="true">{[...ledger.name][0]?.toUpperCase()}</span>
          <div class="info">
            <strong class="text-body-strong name">{ledger.name}</strong>
            <span class="text-caption fp-muted">
              {ledger.lastOpened
                ? m.ledger_last_opened({ date: formatTimestampDate(ledger.lastOpened) })
                : m.ledger_never_opened()}
            </span>
          </div>
          <IconButton icon={Pencil} label={m.ledger_rename_named({ name: ledger.name })} onclick={() => startRename(ledger)} />
          <IconButton icon={Trash2} label={m.ledger_delete_named({ name: ledger.name })} onclick={() => startDelete(ledger)} />
          <!-- The most recently opened ledger comes first and is the preselected one: it has focus. -->
          <!-- svelte-ignore a11y_autofocus -->
          <Button
            variant={index === 0 ? "primary" : "secondary"}
            aria-label={m.ledger_open_named({ name: ledger.name })}
            autofocus={index === 0}
            onclick={() => open(ledger)}
          >
            {m.ledger_open()}
          </Button>
        </li>
      {/each}
    </ul>
    <div class="actions">
      <Button variant="secondary" icon={Plus} onclick={startCreate}>{m.ledger_new()}</Button>
    </div>
  {/if}
</main>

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

<style>
  .picker {
    box-sizing: border-box;
    width: 100%;
    max-width: 640px;
    height: 100%;
    margin: 0 auto;
    padding: var(--space-12) var(--space-8) var(--space-8);
    overflow: auto;
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }
  h1,
  p {
    margin: 0;
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .row {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-4);
  }
  .info {
    flex: 1;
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
    justify-content: flex-start;
  }
  .center {
    display: flex;
    justify-content: center;
  }
</style>
