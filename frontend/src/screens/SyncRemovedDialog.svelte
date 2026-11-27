<script lang="ts">
  import { untrack } from "svelte";
  import { errorMessage } from "$lib/errors";
  import { m } from "$lib/paraglide/messages";
  import Dialog from "$lib/components/Dialog.svelte";

  interface Props {
    open: boolean;
    /** Repeats the receive with the removal accepted; a failure is shown here and keeps the dialog open. */
    onaccept: () => Promise<void>;
  }

  let { open = $bindable(), onaccept }: Props = $props();

  let error = $state("");

  $effect(() => {
    if (!open) return;
    untrack(() => (error = ""));
  });

  async function accept(): Promise<boolean> {
    try {
      await onaccept();
      return true;
    } catch (cause) {
      error = errorMessage(cause);
      return false;
    }
  }
</script>

<!-- The cancel button comes first in the footer, so "Recusar" has the initial focus. -->
<Dialog
  bind:open
  title={m.sync_removed_title()}
  description={m.sync_removed_text()}
  cancelLabel={m.sync_removed_refuse()}
  confirmLabel={m.sync_removed_accept()}
  onconfirm={accept}
>
  {#if error}
    <p class="fp-hint fp-hint--error" role="alert" data-testid="sync-removed-error">{error}</p>
  {/if}
</Dialog>
