<script lang="ts">
  import { untrack } from "svelte";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { closeGuard } from "$lib/closeGuard.svelte";
  import { MAX_PASSWORD_LENGTH, MIN_PASSWORD_LENGTH } from "$lib/ledgerPassword";
  import { m } from "$lib/paraglide/messages";
  import { router } from "$lib/router.svelte";
  import { runSend } from "$lib/syncActions";
  import { syncStatus } from "$lib/sync.svelte";
  import Button from "$lib/components/Button.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

  let passphrase = $state("");
  let repeat = $state("");
  let error = $state("");
  let failed = $state(false);
  let busy = $state(false);
  let reask = $state(false);
  let open = $state(false);

  const syncState = $derived(syncStatus.status?.state);
  const remembered = $derived(syncStatus.vault?.remembered ?? false);
  // The first send of a livro without a password asks for a new one, typed twice.
  const creating = $derived((syncState === "not_sent" || syncState === "remote_missing") && !remembered);
  // (Nothing is asked when both sides changed: the choice screen takes over.)
  const plainCopy = $derived(syncStatus.status?.plain ?? false);
  const needsPassphrase = $derived(syncState !== "both_changed" && ((!remembered && !plainCopy) || reask));

  // The store owns "is the question open"; this mirrors it so the Dialog can bind to it.
  $effect(() => {
    open = closeGuard.open;
  });
  $effect(() => {
    if (!open) return;
    untrack(() => {
      passphrase = repeat = error = "";
      failed = reask = busy = false;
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
      await runSend(needsPassphrase ? passphrase : "", syncState === "remote_missing");
      await closeGuard.finish();
    } catch (cause) {
      const code = payloadOf(cause)?.code;
      if (!needsPassphrase && (code === "sync_passphrase_wrong" || code === "sync_passphrase_required")) {
        reask = code === "sync_passphrase_wrong"; // ask for the current one, then try again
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

<Dialog
  bind:open
  title={m.sync_close_title()}
  description={m.sync_close_text()}
  hideActions
  dismissible={!busy}
  oncancel={() => closeGuard.cancel()}
>
  {#if reask}
    <p class="fp-hint" data-testid="sync-reask">{m.sync_passphrase_reask()}</p>
  {/if}
  {#if needsPassphrase && creating && !syncStatus.hasVault}
    <p class="fp-hint">{m.sync_no_keyring_note()}</p>
  {/if}
  {#if needsPassphrase}
    <PasswordField
      label={m.sync_passphrase_label()}
      hint={creating
        ? m.sync_passphrase_hint({ min: String(MIN_PASSWORD_LENGTH), max: String(MAX_PASSWORD_LENGTH) })
        : undefined}
      error={creating ? undefined : error}
      bind:value={passphrase}
      oninput={() => (error = "")}
      data-autofocus
    />
    {#if creating}
      <PasswordField label={m.sync_passphrase_repeat()} {error} bind:value={repeat} oninput={() => (error = "")} />
    {/if}
  {:else if error}
    <p class="fp-hint fp-hint--error" role="alert">{error}</p>
  {/if}
  <div class="fp-dialog-actions">
    <Button variant="quiet" disabled={busy} onclick={() => closeGuard.cancel()}>{m.sync_choice_cancel()}</Button>
    <Button variant="secondary" disabled={busy} onclick={closeAnyway}
      >{failed ? m.sync_close_anyway() : m.sync_close_without_sending()}</Button
    >
    <Button variant="primary" disabled={busy || (needsPassphrase && passphrase === "")} onclick={send}
      >{m.sync_send()}</Button
    >
  </div>
</Dialog>
