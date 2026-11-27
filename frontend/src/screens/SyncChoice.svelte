<script lang="ts">
  import PageHead from "$lib/components/PageHead.svelte";
  import { SyncService } from "$bindings";
  import type { SyncChoice } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { formatTimestampDateTime } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { isPasswordRemoved } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";
  import SyncRemovedDialog from "./SyncRemovedDialog.svelte";

  let info = $state<SyncChoice | null>(null);
  let which = $state<"mine" | "folder">("mine");
  let open = $state(false);
  let passphrase = $state("");
  let error = $state("");
  // The folder copy lost its encryption on the other computer: the choice waits for the user's answer.
  let removedOpen = $state(false);

  const backToSync = () => router.go("/sincronizacao");

  async function load() {
    try {
      info = await SyncService.Choice();
    } catch (cause) {
      // The situation changed (the other side sent again, or this one was synced): start over.
      toasts.push({ title: errorMessage(cause), tone: "error" });
      backToSync();
    }
  }

  $effect(() => {
    void load();
  });

  function ask(choice: "mine" | "folder") {
    which = choice;
    passphrase = "";
    error = "";
    open = true;
  }

  /** Runs the chosen side; a refusal to drop the password here asks first (see `acceptRemoval`). */
  async function run(acceptRemoved: boolean) {
    if (which === "mine") {
      await SyncService.KeepMine(passphrase, info!.remoteHash);
      toasts.push({ title: m.sync_choice_kept_toast(), tone: "success", timeout: 10000 });
    } else {
      await SyncService.UseFolder(passphrase, info!.remoteHash, acceptRemoved);
      toasts.push({ title: m.sync_choice_used_toast(), tone: "success", timeout: 10000 });
    }
    passphrase = "";
    backToSync(); // leave first: a reload below remounts the screens and this one must be gone
    if (which === "folder") await ledgerState.reload();
  }

  async function confirm(): Promise<boolean> {
    if (!info) return false;
    try {
      await run(false);
      return true;
    } catch (cause) {
      if (which === "folder" && isPasswordRemoved(cause)) {
        removedOpen = true;
        return true; // the password dialog closes; the typed password stays for the answer
      }
      error = errorMessage(cause);
      if (payloadOf(cause)?.code === "sync_remote_changed_again") {
        // Fresh information, so the next decision is made on what is really in the folder.
        open = false;
        toasts.push({ title: error, tone: "error" });
        await load();
        return true;
      }
      return false;
    } finally {
      await syncStatus.refresh();
    }
  }

  async function acceptRemoval() {
    try {
      await run(true);
    } finally {
      await syncStatus.refresh();
    }
  }

  const remembered = $derived(syncStatus.vault?.remembered ?? false);
  const remoteWhen = $derived(info?.remoteModifiedAt ? formatTimestampDateTime(info.remoteModifiedAt) : "");
</script>

<section class="fp-screen">
  <PageHead title={m.sync_choice_title()} />

  {#if info}
    <div class="fp-card fp-stack">
      <p>{m.sync_choice_intro()}</p>
      <p class="strong">{m.sync_choice_no_merge()}</p>
      <dl class="facts">
        <dt>{m.sync_remote_modified_label()}</dt>
        <dd data-testid="choice-remote-modified">{remoteWhen}</dd>
        <dt>{m.sync_choice_local_label()}</dt>
        <dd data-testid="choice-local">
          {#if info.neverSyncedHere}
            {m.sync_choice_never_synced()}
          {:else}
            {m.sync_choice_local_changes({ count: String(info.localChanges) })}
          {/if}
        </dd>
      </dl>
    </div>

    <div class="options">
      <div class="fp-card option">
        <h2 class="text-title-3">{m.sync_keep_mine()}</h2>
        <p class="hint">{m.sync_keep_mine_hint()}</p>
        <div><Button variant="primary" onclick={() => ask("mine")}>{m.sync_keep_mine()}</Button></div>
      </div>
      <div class="fp-card option">
        <h2 class="text-title-3">{m.sync_use_folder()}</h2>
        <p class="hint">{m.sync_use_folder_hint()}</p>
        <div><Button variant="primary" onclick={() => ask("folder")}>{m.sync_use_folder()}</Button></div>
      </div>
    </div>

    <div class="actions">
      <Button variant="quiet" onclick={backToSync}>{m.sync_choice_cancel()}</Button>
    </div>
  {/if}
</section>

<Dialog
  bind:open
  title={which === "mine" ? m.sync_keep_mine_title() : m.sync_use_folder_title()}
  description={which === "mine"
    ? m.sync_keep_mine_confirm({ when: remoteWhen })
    : info?.neverSyncedHere
      ? m.sync_use_folder_confirm_never()
      : m.sync_use_folder_confirm({ count: String(info?.localChanges ?? 0) })}
  confirmLabel={which === "mine" ? m.sync_keep_mine() : m.sync_use_folder()}
  confirmDisabled={passphrase === "" && !remembered}
  onconfirm={confirm}
>
  {#if remembered}
    <p class="fp-hint">{m.sync_choice_using_remembered()}</p>
  {/if}
  <PasswordField
    label={m.sync_passphrase_label()}
    {error}
    bind:value={passphrase}
    oninput={() => (error = "")}
    data-autofocus
  />
</Dialog>

<SyncRemovedDialog bind:open={removedOpen} onaccept={acceptRemoval} />

<style>
  h2,
  p,
  dl,
  dd {
    margin: 0;
  }
  .strong {
    font-weight: 700;
  }
  .hint {
    color: var(--ink-muted);
  }
  .facts {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: var(--space-2) var(--space-4);
  }
  .facts dt {
    color: var(--ink-muted);
  }
  .options {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
    gap: var(--space-4);
    max-width: 640px;
  }
  .option {
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
</style>
