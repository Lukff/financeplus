<script lang="ts">
  import Archive from "@lucide/svelte/icons/archive";
  import EmptyState from "$lib/components/EmptyState.svelte";
  import { BackupService } from "$bindings";
  import type { BackupView } from "$bindings";
  import { errorMessage } from "$lib/errors";
  import { formatBytes, formatDate, formatTimestampDateTime } from "$lib/format";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { syncStatus } from "$lib/sync.svelte";
  import { toasts } from "$lib/toasts.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";
  import Badge from "$lib/components/Badge.svelte";
  import TextLink from "$lib/components/TextLink.svelte";

  let backups = $state<BackupView[] | null>(null);
  let target = $state<BackupView | null>(null);
  let open = $state(false);
  let passphrase = $state("");
  let error = $state("");
  // The card shows the newest copy; every copy (the list grows with each sync and import undo) opens in a dialog.
  let allOpen = $state(false);

  const kindLabels: Record<string, () => string> = {
    "before-undo": () => m.backup_kind_before_undo(),
    "before-pull": () => m.backup_kind_before_pull(),
    "discarded-local": () => m.backup_kind_discarded_local(),
    "discarded-remote": () => m.backup_kind_discarded_remote(),
    "before-restore": () => m.backup_kind_before_restore(),
    "before-migration": () => m.backup_kind_before_migration(),
  };
  const kindLabel = (kind: string) => kindLabels[kind]?.() ?? kind;

  async function load() {
    try {
      backups = (await BackupService.List()) ?? [];
    } catch (cause) {
      backups = [];
      toasts.push({ title: errorMessage(cause), tone: "error" });
    }
  }

  $effect(() => {
    void load();
  });

  function ask(backup: BackupView) {
    target = backup;
    allOpen = false; // the restore question replaces the list
    passphrase = "";
    error = "";
    open = true;
  }

  async function restore(): Promise<boolean> {
    if (!target) return false;
    try {
      await BackupService.Restore(target!.name, passphrase);
      passphrase = "";
      toasts.push({ title: m.backup_restored_toast(), tone: "success", timeout: 10000 });
      await ledgerState.reload();
      return true;
    } catch (cause) {
      error = errorMessage(cause);
      return false;
    } finally {
      await syncStatus.refresh();
      await load();
    }
  }
</script>

{#snippet row(backup: BackupView)}
  <li class="item" data-testid="backup-item">
    <div class="info">
      <strong>{kindLabel(backup.kind)}</strong>
      <span class="hint">{formatTimestampDateTime(backup.at)} · {formatBytes(backup.size)}</span>
      {#if !backup.readable}
        <Badge tone="negative">{m.backup_unreadable()}</Badge>
      {:else if backup.encrypted}
        <span class="hint">{m.backup_encrypted()}</span>
      {:else if backup.transactions > 0}
        <span class="hint"
          >{m.backup_details({
            count: String(backup.transactions),
            date: formatDate(backup.latestTransaction),
          })}</span
        >
      {:else}
        <span class="hint">{m.backup_details_none()}</span>
      {/if}
    </div>
    {#if backup.readable}
      <Button variant="secondary" size="sm" onclick={() => ask(backup)}>{m.backup_restore()}</Button>
    {/if}
  </li>
{/snippet}

<div class="fp-card fp-stack" data-testid="backups">
  <div class="head">
    <h2 class="text-title-3">{m.backup_title()}</h2>
    <p class="hint">{m.backup_hint()}</p>
  </div>

  {#if backups === null}
    <!-- Intentionally blank while loading to avoid flashing the empty state. -->
  {:else if backups.length === 0}
    <div data-testid="backups-empty"><EmptyState compact tone="neutral" icon={Archive} title={m.backup_empty()} /></div>
  {:else}
    <ul class="list">
      {@render row(backups[0])}
    </ul>
    {#if backups.length > 1}
      <div><TextLink onclick={() => (allOpen = true)}>{m.backup_all_link({ count: backups.length })}</TextLink></div>
    {/if}
  {/if}
</div>

<Dialog bind:open={allOpen} wide hideActions title={m.backup_title()}>
  <ul class="list" data-testid="backups-all">
    {#each backups ?? [] as backup (backup.name)}
      {@render row(backup)}
    {/each}
  </ul>
</Dialog>

<Dialog
  bind:open
  title={m.backup_restore_title()}
  description={target
    ? m.backup_restore_text({ kind: kindLabel(target.kind), when: formatTimestampDateTime(target.at) })
    : ""}
  confirmLabel={m.backup_restore()}
  confirmDisabled={!!target?.encrypted && passphrase === "" && !syncStatus.vault?.remembered}
  onconfirm={restore}
>
  {#if target?.encrypted}
    <PasswordField
      label={m.sync_passphrase_label()}
      hint={m.backup_encrypted_hint()}
      {error}
      bind:value={passphrase}
      oninput={() => (error = "")}
      data-autofocus
    />
  {:else if error}
    <p class="fp-hint fp-hint--error" role="alert">{error}</p>
  {/if}
</Dialog>

<style>
  h2,
  p {
    margin: 0;
  }
  .head {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }
  .hint {
    color: var(--ink-muted);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-3);
  }
  .item {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: var(--space-3);
  }
  .info {
    display: flex;
    flex-direction: column;
    gap: 2px;
    min-width: 0;
  }
</style>
