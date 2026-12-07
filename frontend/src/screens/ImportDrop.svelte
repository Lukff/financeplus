<script lang="ts">
  import { logFailure } from "$lib/logFailure";
  import TriangleAlert from "@lucide/svelte/icons/triangle-alert";
  import Download from "@lucide/svelte/icons/download";
  import { displayName } from "$lib/accounts";
  import { accountState } from "$lib/accounts.svelte";
  import { acceptFiles, hasFiles, leaveWatch } from "$lib/fileDrag";
  import { fileToBase64, importPath, targetAccounts } from "$lib/importing";
  import { onFileDropped } from "$lib/nativeDrop";
  import { m } from "$lib/paraglide/messages";
  import { pendingDrop, type DroppedStatement } from "$lib/pendingDrop.svelte";
  import { router } from "$lib/router.svelte";
  import Button from "$lib/components/Button.svelte";
  import Select from "$lib/components/Select.svelte";

  let phase = $state<"idle" | "over" | "dropped">("idle");
  let dropped = $state.raw<DroppedStatement | null>(null);
  let accountId = $state<number | string>(0);
  let failure = $state<string | null>(null);

  // The statement's kind is not known before it is read: offer every account that can take one.
  const options = $derived.by(() => {
    const { matching, other } = targetAccounts(accountState.list, "bank");
    const cards = targetAccounts(accountState.list, "credit_card").matching;
    return [
      { value: 0, label: m.drop_account_later() },
      ...[...matching, ...cards, ...other.filter((a) => !cards.includes(a))].map((a) => ({
        value: a.id,
        label: displayName(a),
      })),
    ];
  });

  const onImportScreen = () => router.path.split("?")[0] === "/importar";

  const hint = leaveWatch(() => {
    if (phase === "over") phase = "idle";
  });

  function ondragover(event: DragEvent) {
    if (!hasFiles(event) || onImportScreen()) return;
    hint.stayed();
    acceptFiles(event);
    if (phase === "idle") {
      phase = "over";
      accountState.refresh().catch(logFailure);
    }
  }

  function ondragleave(event: DragEvent) {
    // WebKitGTK names no element entered, so every leave goes through the watch.
    if (event.relatedTarget === null) hint.left();
  }

  function ondrop(event: DragEvent) {
    if (!hasFiles(event) || onImportScreen()) return;
    const file = event.dataTransfer?.files[0];
    if (!file) {
      phase = "idle";
      return;
    }
    offer({ name: file.name, read: () => fileToBase64(file) });
  }

  function offer(file: DroppedStatement, problem: string | null = null) {
    dropped = file;
    failure = problem;
    accountId = 0;
    phase = "dropped";
    accountState.refresh().catch(logFailure);
  }

  $effect(() =>
    onFileDropped((drop) => {
      if (onImportScreen()) return;
      offer({ name: drop.name, read: async () => drop.data }, drop.failure);
    }),
  );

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
    <div
      class="fp-card box"
      role={phase === "dropped" ? "dialog" : "presentation"}
      aria-modal={phase === "dropped" ? "true" : undefined}
      aria-label={m.drop_title()}
    >
      <Download class="fp-ico fp-ico--lg" aria-hidden="true" />
      <strong class="text-title-3">{m.drop_title()}</strong>
      {#if phase === "over"}
        <span class="fp-muted">{m.drop_hint()}</span>
      {:else if dropped}
        <span class="fp-muted name" data-testid="drop-file-name">{dropped.name}</span>
        {#if failure}
          <div class="fp-hint fp-hint--error" role="alert">
            <TriangleAlert class="fp-ico" aria-hidden="true" />
            <span>{failure}</span>
          </div>
        {:else}
          <div class="choose">
            <Select label={m.drop_account()} {options} bind:value={accountId} />
          </div>
        {/if}
        <div class="actions">
          <Button variant="ghost" onclick={close}>{m.drop_cancel()}</Button>
          {#if !failure}
            <Button variant="primary" onclick={proceed}>{m.drop_continue()}</Button>
          {/if}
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
