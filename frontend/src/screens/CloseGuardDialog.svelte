<script lang="ts">
  import { untrack } from "svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { closeGuard } from "$lib/closeGuard.svelte";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { runSend } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

  let passphrase = $state("");
  let repeat = $state("");
  let remember = $state(false);
  let error = $state("");
  let failed = $state(false);
  let busy = $state(false);
  let reask = $state(false);
  let open = $state(false);

  const syncState = $derived(syncStatus.status?.state);
  const available = $derived(syncStatus.vault?.available ?? false);
  const remembered = $derived(syncStatus.vault?.remembered ?? false);
  // Typed twice when there is no file in the folder to check it against; asked at all unless remembered.
  const creating = $derived(syncState === "not_sent" || syncState === "remote_missing");
  // (Nothing is asked when both sides changed: the choice screen takes over.)
  const needsPassphrase = $derived(syncState !== "both_changed" && (!remembered || creating || reask));

  // The store owns "is the question open"; this mirrors it so the Dialog can bind to it.
  $effect(() => {
    open = closeGuard.open;
  });
  $effect(() => {
    if (!open) return;
    untrack(() => {
      passphrase = repeat = error = "";
      failed = reask = busy = false;
      remember = false;
    });
    void syncStatus.refresh();
  });
  $effect(() => {
    if (closeGuard.open && !open) closeGuard.cancel(); // Esc or the scrim
  });

  async function send() {
    if (syncState === "both_changed") {
      // The choice screen takes over; cancelling there cancels the close.
      closeGuard.cancel();
      router.go("/sincronizacao/escolher");
      return;
    }
    if (needsPassphrase && creating && passphrase !== repeat) {
      error = m.sync_passphrase_mismatch();
      return;
    }
    busy = true;
    try {
      await runSend(needsPassphrase ? passphrase : "", syncState === "remote_missing", remember && available);
      await closeGuard.finish();
    } catch (cause) {
      const code = payloadOf(cause)?.code;
      if (!needsPassphrase && (code === "sync_passphrase_wrong" || code === "sync_passphrase_required")) {
        reask = code === "sync_passphrase_wrong"; // ask for the current one, then try again
        remember = available;
        error = reask ? "" : errorMessage(cause);
      } else {
        error = errorMessage(cause);
        failed = true;
      }
    } finally {
      busy = false;
    }
  }

  const closeAnyway = () => closeGuard.finish();
</script>

<Dialog bind:open title={m.sync_close_title()} description={m.sync_close_text()} hideActions dismissible={!busy}>
  {#if reask}
    <p class="fp-hint" data-testid="sync-reask">{m.sync_passphrase_reask()}</p>
  {/if}
  {#if needsPassphrase}
    <PasswordField
      label={m.sync_passphrase_label()}
      hint={creating ? m.sync_passphrase_hint({ min: "8", max: "256" }) : undefined}
      error={creating ? undefined : error}
      bind:value={passphrase}
      oninput={() => (error = "")}
      data-autofocus
    />
    {#if creating}
      <PasswordField label={m.sync_passphrase_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
    {/if}
    <label class="fp-check">
      <input type="checkbox" bind:checked={remember} disabled={!available} />
      {m.sync_remember()}
    </label>
  {:else if error}
    <p class="fp-hint fp-hint--error" role="alert">{error}</p>
  {/if}
  <div class="buttons">
    <Button variant="primary" disabled={busy || (needsPassphrase && passphrase === "")} onclick={send}>{m.sync_send()}</Button>
    <Button variant="secondary" disabled={busy} onclick={closeAnyway}>{failed ? m.sync_close_anyway() : m.sync_close_without_sending()}</Button>
    <Button variant="quiet" disabled={busy} onclick={() => closeGuard.cancel()}>{m.sync_choice_cancel()}</Button>
  </div>
</Dialog>

<style>
  .buttons {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
    justify-content: flex-end;
  }
</style>
