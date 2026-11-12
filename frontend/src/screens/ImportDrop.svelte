<script lang="ts">
  import Download from "@lucide/svelte/icons/download";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { importPath, targetAccounts } from "$lib/importing";
  import { m } from "$lib/paraglide/messages";
  import { pendingDrop } from "$lib/pendingDrop.svelte";
  import { router } from "$lib/router.svelte";
  import Button from "$lib/components/Button.svelte";
  import Select from "$lib/components/Select.svelte";

  // Door 4 (UX1-S15): a statement dropped anywhere on the window asks which account it belongs to
  // and opens the importer with it. The importer's own drop zone keeps handling drops on its screen.
  let phase = $state<"idle" | "over" | "dropped">("idle");
  let dropped = $state.raw<File | null>(null);
  let accountId = $state<number | string>(0);

  // The statement's kind is not known before it is read: offer every account that can take one.
  const options = $derived.by(() => {
    const { matching, other } = targetAccounts(accountState.list, "bank");
    const cards = targetAccounts(accountState.list, "credit_card").matching;
    return [
      { value: 0, label: m.drop_account_later() },
      ...[...matching, ...cards, ...other.filter((a) => !cards.includes(a))].map((a) => ({ value: a.id, label: displayName(a) })),
    ];
  });

  const onImportScreen = () => router.path.split("?")[0] === "/importar";
  const hasFiles = (event: DragEvent) => !!event.dataTransfer && [...event.dataTransfer.types].includes("Files");

  function ondragover(event: DragEvent) {
    if (!hasFiles(event) || onImportScreen()) return;
    if (phase === "idle") {
      phase = "over";
      accountState.refresh().catch(() => {});
    }
  }

  function ondragleave(event: DragEvent) {
    // Only leaving the window itself (no element entered) closes the hint.
    if (event.relatedTarget === null && phase === "over") phase = "idle";
  }

  function ondrop(event: DragEvent) {
    if (!hasFiles(event) || onImportScreen()) return;
    const file = event.dataTransfer?.files[0];
    if (!file) {
      phase = "idle";
      return;
    }
    dropped = file;
    accountId = 0;
    phase = "dropped";
    accountState.refresh().catch(() => {});
  }

  function close() {
    phase = "idle";
    dropped = null;
  }

  function proceed() {
    if (!dropped) return;
    pendingDrop.file = dropped;
    pendingDrop.accountId = Number(accountId);
    close();
    router.go(importPath(pendingDrop.accountId));
  }

  function onkeydown(event: KeyboardEvent) {
    if (phase !== "idle" && event.key === "Escape") {
      event.preventDefault();
      close();
    }
  }
</script>

<svelte:window {ondragover} {ondragleave} {ondrop} {onkeydown} />

{#if phase !== "idle"}
  <div class="scrim" data-testid="drop-overlay">
    <div class="fp-card box" role={phase === "dropped" ? "dialog" : "presentation"} aria-modal={phase === "dropped" ? "true" : undefined} aria-label={m.drop_title()}>
      <Download class="fp-ico fp-ico--lg" aria-hidden="true" />
      <strong class="text-title-3">{m.drop_title()}</strong>
      {#if phase === "over"}
        <span class="fp-muted">{m.drop_hint()}</span>
      {:else if dropped}
        <span class="fp-muted name" data-testid="drop-file-name">{dropped.name}</span>
        <div class="choose">
          <Select label={m.drop_account()} {options} bind:value={accountId} />
        </div>
        <div class="actions">
          <Button variant="ghost" onclick={close}>{m.drop_cancel()}</Button>
          <Button variant="primary" onclick={proceed}>{m.drop_continue()}</Button>
        </div>
      {/if}
    </div>
  </div>
{/if}

<style>
  .scrim {
    position: fixed;
    inset: 0;
    z-index: 50;
    display: grid;
    place-items: center;
    padding: var(--space-6);
    background: color-mix(in srgb, var(--bg) 78%, transparent);
  }
  .box {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-3);
    min-width: min(420px, 100%);
    padding: var(--space-8);
    border: 2px dashed var(--accent);
    text-align: center;
  }
  .name {
    overflow-wrap: anywhere;
  }
  .choose {
    width: 100%;
    text-align: left;
  }
  .actions {
    display: flex;
    gap: var(--space-2);
    justify-content: flex-end;
    width: 100%;
  }
</style>
