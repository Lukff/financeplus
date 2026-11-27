<script lang="ts">
  import PageHead from "$lib/components/PageHead.svelte";
  import { FileService, SyncService } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatTimestampDateTime } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { router } from "$lib/router.svelte";
  import { m } from "$lib/paraglide/messages";
  import { chipFor } from "$lib/sync";
  import { syncIcons } from "$lib/syncIcons";
  import { isPasswordRemoved, runReceive, runSend } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import Button from "$lib/components/Button.svelte";
  import Switch from "$lib/components/Switch.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import AddFromFolderFlow from "./AddFromFolderFlow.svelte";
  import SyncChangeDialog from "./SyncChangeDialog.svelte";
  import SyncRemovedDialog from "./SyncRemovedDialog.svelte";
  import SyncRemoveDialog from "./SyncRemoveDialog.svelte";
  import SyncSetDialog from "./SyncSetDialog.svelte";
  import SyncSendDialog from "./SyncSendDialog.svelte";

  let busy = $state(false);
  let disableOpen = $state(false);
  let sendOpen = $state(false);
  let receiveOpen = $state(false);
  let changeOpen = $state(false);
  let setOpen = $state(false);
  let removeOpen = $state(false);
  let removedOpen = $state(false);
  // A folder that holds a livro this computer does not have (say, one that was deleted): offer to bring it in.
  let offerFolder = $state("");
  let offerOpen = $state(false);
  let addFlow = $state<AddFromFolderFlow>();
  // The kept password was refused: the dialog asks again and says it may have been changed.
  let reask = $state(false);

  const status = $derived(syncStatus.status);
  const on = $derived(!!status && status.state !== "off");
  const chip = $derived(chipFor(status?.state));
  const Icon = $derived(chip ? syncIcons[chip.icon] : undefined);
  const canSend = $derived(
    !!status && !["in_sync", "folder_unavailable", "folder_other_ledger", "folder_both_forms"].includes(status.state),
  );
  const canReceive = $derived(
    !!status && ["remote_changed", "both_changed", "local_changes", "remote_missing"].includes(status.state),
  );
  // No file in the folder yet: sending creates it (and, without a ledger password, asks for a new one).
  const creating = $derived(status?.state === "not_sent" || status?.state === "remote_missing");

  const remembered = $derived(syncStatus.vault?.remembered ?? false);
  const canChange = $derived(status?.state === "in_sync" || status?.state === "local_changes");
  // The folder copy is not encrypted: there is no password to remember or change, only to define.
  const plain = $derived(status?.plain ?? false);
  const hasPassword = $derived(ledgerState.current?.hasPassword ?? false);

  $effect(() => {
    void syncStatus.refresh();
  });

  // "Enviar agora" (ledger menu) and Enviar / Receber (command bar) land here: once the status is
  // known, act as the button does.
  $effect(() => {
    const kind = syncStatus.requested;
    if (kind && status) {
      syncStatus.requested = null;
      if (kind === "send" ? canSend : canReceive) void act(kind);
    }
  });

  async function act(kind: "send" | "receive") {
    if (status?.state === "both_changed") {
      router.go("/sincronizacao/escolher");
      return;
    }
    const open = () => (kind === "send" ? (sendOpen = true) : (receiveOpen = true));
    reask = false;
    // A vanished file is confirmed in the dialog; otherwise the kept password is enough.
    // An unencrypted copy needs no password at all.
    if ((!remembered && !status?.plain) || (kind === "send" && status?.state === "remote_missing")) {
      open();
      return;
    }
    busy = true;
    try {
      if (kind === "send") await runSend("", false);
      else await runReceive("");
    } catch (error) {
      const code = payloadOf(error)?.code;
      if (kind === "receive" && isPasswordRemoved(error)) {
        removedOpen = true;
      } else if (code === "sync_passphrase_wrong" || code === "sync_passphrase_required") {
        reask = code === "sync_passphrase_wrong";
        open();
      } else {
        toasts.push({ title: errorMessage(error), tone: "error" });
      }
    } finally {
      busy = false;
    }
  }

  async function chooseFolder() {
    if (busy) return;
    busy = true;
    try {
      const folder = await FileService.PickFolder(m.sync_pick_title());
      if (!folder) return;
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

<section class="fp-screen">
  <PageHead title={m.sync_title()} help={m.sync_intro()} />

  {#if !on || !status}
    <div class="fp-card fp-stack" data-testid="sync-off">
      <div class="head">
        <h2 class="text-title-3">{m.sync_off_title()}</h2>
        <p class="hint">{m.sync_off_hint()}</p>
      </div>
      <div class="fp-row">
        <Button variant="primary" disabled={busy} onclick={chooseFolder}>{m.sync_choose_folder()}</Button>
      </div>
    </div>
  {:else}
    <div class="fp-card fp-stack" data-testid="sync-on">
      <div class="head">
        <h2 class="text-title-3">{m.sync_state_title()}</h2>
        {#if chip && Icon}
          <p>
            <span class={chip.badge} data-testid="sync-state"
              ><Icon class="fp-ico" aria-hidden="true" />{chip.label()}</span
            >
          </p>
          <p class="hint">{chip.hint()}</p>
        {/if}
      </div>

      <dl class="facts">
        <dt>{m.sync_folder_label()}</dt>
        <dd class="path" data-testid="sync-folder">{status.folder}</dd>
        <dt>{m.sync_last_sync_label()}</dt>
        <dd data-testid="sync-last">
          {status.lastSyncAt ? formatTimestampDateTime(status.lastSyncAt) : m.sync_never()}
        </dd>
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

      <div class="fp-row">
        <Button variant="primary" disabled={busy || !canSend} onclick={() => act("send")}>{m.sync_send()}</Button>
        <Button variant="primary" disabled={busy || !canReceive} onclick={() => act("receive")}
          >{m.sync_receive()}</Button
        >
        <Button variant="secondary" disabled={busy} onclick={chooseFolder}>{m.sync_change_folder()}</Button>
      </div>
    </div>

    <div class="fp-card fp-stack" data-testid="sync-passphrase-card">
      <div class="head">
        <h2 class="text-title-3">{m.sync_passphrase_card_title()}</h2>
        {#if plain}
          <p>
            <Badge tone="warning" data-testid="sync-plain-badge">{m.sync_state_plain()}</Badge>
          </p>
          <p class="hint">{m.sync_plain_hint()}</p>
        {:else}
          <p class="hint">
            {syncStatus.vault && !syncStatus.vault.available
              ? m.sync_passphrase_no_keyring()
              : remembered
                ? m.sync_passphrase_remembered()
                : m.sync_passphrase_not_remembered()}
          </p>
          <p class="hint">{m.sync_passphrase_loss()}</p>
        {/if}
      </div>
      <div class="fp-row">
        {#if plain}
          <Button variant="secondary" disabled={busy || !canChange} onclick={() => (setOpen = true)}
            >{m.sync_set()}</Button
          >
        {:else}
          <Button variant="secondary" disabled={busy || !canChange} onclick={() => (changeOpen = true)}
            >{m.sync_change()}</Button
          >
          {#if hasPassword}
            <Button variant="secondary" disabled={busy || !canChange} onclick={() => (removeOpen = true)}
              >{m.sync_remove()}</Button
            >
          {/if}
        {/if}
      </div>
    </div>

    <div class="fp-card fp-stack">
      <Switch
        label={m.sync_ask_on_close()}
        description={m.sync_ask_on_close_hint()}
        checked={status.askOnClose}
        onchange={setAskOnClose}
      />
    </div>

    <div class="fp-row">
      <Button variant="danger" onclick={() => (disableOpen = true)}>{m.sync_disable()}</Button>
    </div>
  {/if}
</section>

<SyncSendDialog bind:open={receiveOpen} mode="receive" creating={false} missing={false} {reask} />
<SyncSendDialog bind:open={sendOpen} {creating} missing={status?.state === "remote_missing"} {reask} />
<SyncChangeDialog bind:open={changeOpen} />
<SyncSetDialog bind:open={setOpen} />
<SyncRemoveDialog bind:open={removeOpen} />
<SyncRemovedDialog bind:open={removedOpen} onaccept={() => runReceive("", true)} />
<AddFromFolderFlow
  bind:this={addFlow}
  onadded={(ledger) =>
    toasts.push({ title: m.sync_offer_added({ name: ledger.name }), tone: "success", timeout: 10000 })}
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
  h2,
  p,
  dl,
  dd {
    margin: 0;
  }
  .hint {
    color: var(--ink-muted);
  }
  .head {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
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
</style>
