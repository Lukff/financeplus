<script lang="ts">
  import { FileService, SyncService } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatTimestampDateTime } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { router } from "$lib/router.svelte";
  import { m } from "$lib/paraglide/messages";
  import { chipFor } from "$lib/sync";
  import { syncIcons } from "$lib/syncIcons";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import SyncSendDialog from "./SyncSendDialog.svelte";

  let busy = $state(false);
  let disableOpen = $state(false);
  let sendOpen = $state(false);
  let receiveOpen = $state(false);

  const status = $derived(syncStatus.status);
  const on = $derived(!!status && status.state !== "off");
  const chip = $derived(chipFor(status?.state));
  const Icon = $derived(chip ? syncIcons[chip.icon] : undefined);
  // Nothing to send when both sides agree, and nowhere to send to when the folder is not usable.
  const canSend = $derived(!!status && !["in_sync", "folder_unavailable", "folder_other_ledger"].includes(status.state));
  const canReceive = $derived(!!status && ["remote_changed", "both_changed", "local_changes", "remote_missing"].includes(status.state));
  // The frase-senha is typed twice when there is no file of this livro in the folder to check it against.
  const creating = $derived(status?.state === "not_sent" || status?.state === "remote_missing");

  $effect(() => {
    void syncStatus.refresh();
  });

  async function chooseFolder() {
    if (busy) return;
    busy = true;
    try {
      const folder = await FileService.PickFolder(m.sync_pick_title());
      if (!folder) return; // cancelled
      await SyncService.Configure(folder);
      toasts.push({ title: m.sync_configured_toast(), tone: "success" });
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    } finally {
      busy = false;
      await syncStatus.refresh();
    }
  }

  async function setAskOnClose(ask: boolean) {
    try {
      await SyncService.SetAskOnClose(ask);
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    } finally {
      await syncStatus.refresh();
    }
  }

  async function disable(): Promise<boolean> {
    try {
      await SyncService.Disable();
      toasts.push({ title: m.sync_disabled_toast(), tone: "success" });
      return true;
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
      return false;
    } finally {
      await syncStatus.refresh();
    }
  }
</script>

<section class="screen">
  <h1 class="text-title-1">{m.sync_title()}</h1>

  <div class="fp-card block">
    <p>{m.sync_intro()}</p>
  </div>

  {#if !on || !status}
    <div class="fp-card block" data-testid="sync-off">
      <div class="head">
        <h2 class="text-title-3">{m.sync_off_title()}</h2>
        <p class="hint">{m.sync_off_hint()}</p>
      </div>
      <div class="actions">
        <Button variant="primary" disabled={busy} onclick={chooseFolder}>{m.sync_choose_folder()}</Button>
      </div>
    </div>
  {:else}
    <div class="fp-card block" data-testid="sync-on">
      <div class="head">
        <h2 class="text-title-3">{m.sync_state_title()}</h2>
        {#if chip && Icon}
          <p>
            <span class={chip.badge} data-testid="sync-state"><Icon class="fp-ico" aria-hidden="true" />{chip.label()}</span>
          </p>
          <p class="hint">{chip.hint()}</p>
        {/if}
      </div>

      <dl class="facts">
        <dt>{m.sync_folder_label()}</dt>
        <dd class="path" data-testid="sync-folder">{status.folder}</dd>
        <dt>{m.sync_last_sync_label()}</dt>
        <dd data-testid="sync-last">{status.lastSyncAt ? formatTimestampDateTime(status.lastSyncAt) : m.sync_never()}</dd>
        {#if status.localChanges > 0}
          <dt>{m.sync_local_changes_label()}</dt>
          <dd class="fp-tnum" data-testid="sync-local-changes">{status.localChanges}</dd>
        {/if}
        {#if status.remoteModifiedAt}
          <dt>{m.sync_remote_modified_label()}</dt>
          <dd data-testid="sync-remote-modified">{formatTimestampDateTime(status.remoteModifiedAt)}</dd>
        {/if}
      </dl>
      {#if status.remoteModifiedAt}
        <p class="hint">{m.sync_remote_modified_hint()}</p>
      {/if}

      <div class="actions">
        <Button variant="primary" disabled={busy || !canSend} onclick={() => (status?.state === "both_changed" ? router.go("/sincronizacao/escolher") : (sendOpen = true))}>{m.sync_send()}</Button>
        <Button variant="primary" disabled={busy || !canReceive} onclick={() => (status?.state === "both_changed" ? router.go("/sincronizacao/escolher") : (receiveOpen = true))}>{m.sync_receive()}</Button>
        <Button variant="secondary" disabled={busy} onclick={chooseFolder}>{m.sync_change_folder()}</Button>
      </div>
    </div>

    <div class="fp-card block">
      <label class="row">
        <input type="checkbox" class="fp-switch" checked={status.askOnClose} onchange={(e) => setAskOnClose(e.currentTarget.checked)} />
        <span class="head">
          <strong>{m.sync_ask_on_close()}</strong>
          <span class="hint">{m.sync_ask_on_close_hint()}</span>
        </span>
      </label>
    </div>

    <div class="actions">
      <Button variant="danger" onclick={() => (disableOpen = true)}>{m.sync_disable()}</Button>
    </div>
  {/if}
</section>

<SyncSendDialog bind:open={receiveOpen} mode="receive" creating={false} missing={false} />
<SyncSendDialog bind:open={sendOpen} {creating} missing={status?.state === "remote_missing"} />

<Dialog
  bind:open={disableOpen}
  tone="danger"
  title={m.sync_disable_title({ name: ledgerState.current?.name ?? "" })}
  description={m.sync_disable_text()}
  confirmLabel={m.sync_disable_confirm()}
  onconfirm={disable}
/>

<style>
  .screen {
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
  }
  h1,
  h2,
  p,
  dl,
  dd {
    margin: 0;
  }
  .block {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    max-width: 560px;
  }
  .hint {
    color: var(--ink-muted);
  }
  .head {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .actions {
    display: flex;
    gap: var(--space-2);
  }
  .facts {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: var(--space-2) var(--space-4);
  }
  .facts dt {
    color: var(--ink-muted);
  }
  .path {
    overflow-wrap: anywhere;
  }
  .row {
    display: flex;
    align-items: flex-start;
    gap: var(--space-3);
    cursor: pointer;
  }
  .row .fp-switch {
    margin-top: 2px;
  }
</style>
