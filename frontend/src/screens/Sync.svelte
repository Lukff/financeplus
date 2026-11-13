<script lang="ts">
  import { FileService, SyncService } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatTimestampDateTime } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { router } from "$lib/router.svelte";
  import { m } from "$lib/paraglide/messages";
  import { chipFor } from "$lib/sync";
  import { syncIcons } from "$lib/syncIcons";
  import { runReceive, runSend } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import AddFromFolderFlow from "./AddFromFolderFlow.svelte";
  import SyncChangeDialog from "./SyncChangeDialog.svelte";
  import SyncSendDialog from "./SyncSendDialog.svelte";

  let busy = $state(false);
  let disableOpen = $state(false);
  let sendOpen = $state(false);
  let receiveOpen = $state(false);
  let changeOpen = $state(false);
  // A folder that holds a livro this computer does not have (say, one that was deleted): offer to bring it in.
  let offerFolder = $state("");
  let offerOpen = $state(false);
  let addFlow = $state<AddFromFolderFlow>();
  // The remembered frase-senha was refused: the dialog asks again and says it may have been changed.
  let reask = $state(false);

  const status = $derived(syncStatus.status);
  const on = $derived(!!status && status.state !== "off");
  const chip = $derived(chipFor(status?.state));
  const Icon = $derived(chip ? syncIcons[chip.icon] : undefined);
  // Nothing to send when both sides agree, and nowhere to send to when the folder is not usable.
  const canSend = $derived(!!status && !["in_sync", "folder_unavailable", "folder_other_ledger"].includes(status.state));
  const canReceive = $derived(!!status && ["remote_changed", "both_changed", "local_changes", "remote_missing"].includes(status.state));
  // The frase-senha is typed twice when there is no file of this livro in the folder to check it against.
  const creating = $derived(status?.state === "not_sent" || status?.state === "remote_missing");

  const remembered = $derived(syncStatus.vault?.remembered ?? false);
  const canChange = $derived(status?.state === "in_sync" || status?.state === "local_changes");

  $effect(() => {
    void syncStatus.refresh();
  });

  // "Enviar agora" in the ledger menu lands here: once the status is known, send as the button does.
  $effect(() => {
    if (syncStatus.sendRequested && status) {
      syncStatus.sendRequested = false;
      if (canSend) void act("send");
    }
  });

  /**
   * Send or receive: straight away when this computer remembers the frase-senha, otherwise (or when the
   * remembered one fails) through the dialog. The choice screen takes over when both sides changed.
   */
  async function act(kind: "send" | "receive") {
    if (status?.state === "both_changed") {
      router.go("/sincronizacao/escolher");
      return;
    }
    const open = () => (kind === "send" ? (sendOpen = true) : (receiveOpen = true));
    reask = false;
    if (!remembered || (kind === "send" && creating)) {
      open();
      return;
    }
    busy = true;
    try {
      if (kind === "send") await runSend("", false, false);
      else await runReceive("", false);
    } catch (error) {
      const code = payloadOf(error)?.code;
      if (code === "sync_passphrase_wrong" || code === "sync_passphrase_required") {
        reask = code === "sync_passphrase_wrong";
        open();
      } else {
        toasts.push({ title: errorMessage(error), tone: "error" });
      }
    } finally {
      busy = false;
    }
  }

  async function forget() {
    try {
      await SyncService.Forget();
      toasts.push({ title: m.sync_forgot_toast(), tone: "success" });
    } catch (error) {
      toasts.push({ title: errorMessage(error), tone: "error" });
    } finally {
      await syncStatus.refresh();
    }
  }

  async function chooseFolder() {
    if (busy) return;
    busy = true;
    try {
      const folder = await FileService.PickFolder(m.sync_pick_title());
      if (!folder) return; // cancelled
      try {
        await SyncService.Configure(folder);
      } catch (error) {
        const p = payloadOf(error);
        if (p?.code === "sync_folder_other_ledger" && p.params?.registered_here === false) {
          offerFolder = folder;
          offerOpen = true;
          return;
        }
        throw error;
      }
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
  <h1 class="text-title-2 fp-page-title">{m.sync_title()}</h1>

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
        <Button variant="primary" disabled={busy || !canSend} onclick={() => act("send")}>{m.sync_send()}</Button>
        <Button variant="primary" disabled={busy || !canReceive} onclick={() => act("receive")}>{m.sync_receive()}</Button>
        <Button variant="secondary" disabled={busy} onclick={chooseFolder}>{m.sync_change_folder()}</Button>
      </div>
    </div>

    <div class="fp-card block" data-testid="sync-passphrase-card">
      <div class="head">
        <h2 class="text-title-3">{m.sync_passphrase_card_title()}</h2>
        <p class="hint">{remembered ? m.sync_passphrase_remembered() : m.sync_passphrase_not_remembered()}</p>
        <p class="hint">{m.sync_passphrase_loss()}</p>
      </div>
      <div class="actions">
        <Button variant="secondary" disabled={busy || !canChange} onclick={() => (changeOpen = true)}>{m.sync_change()}</Button>
        {#if remembered}
          <Button variant="quiet" disabled={busy} onclick={forget}>{m.sync_forget()}</Button>
        {/if}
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

<SyncSendDialog bind:open={receiveOpen} mode="receive" creating={false} missing={false} {reask} />
<SyncSendDialog bind:open={sendOpen} {creating} missing={status?.state === "remote_missing"} {reask} />
<SyncChangeDialog bind:open={changeOpen} />
<AddFromFolderFlow
  bind:this={addFlow}
  onadded={(ledger) => toasts.push({ title: m.sync_offer_added({ name: ledger.name }), tone: "success", timeout: 10000 })}
  onopen={() => {}}
/>
<Dialog
  bind:open={offerOpen}
  title={m.sync_offer_title()}
  description={m.sync_offer_text()}
  confirmLabel={m.sync_offer_confirm()}
  onconfirm={() => void addFlow?.begin(offerFolder)}
/>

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
