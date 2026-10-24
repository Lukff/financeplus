<script lang="ts">
  import { FileService, SyncService } from "$bindings";
  import type { LedgerSummary } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

  interface Props {
    /** Called with the livro that was added (the picker opens it, asking its open password if it has one). */
    onadded: (ledger: LedgerSummary) => void;
    /** Called with the id of a livro that is already here, when the user chooses to open it. */
    onopen: (id: string) => void;
  }

  let { onadded, onopen }: Props = $props();

  let open = $state(false);
  let folder = $state("");
  let passphrase = $state("");
  let error = $state("");
  let remember = $state(false);
  let available = $state(false);

  /** For an error that carries no code (so the generic message hides it): what the call actually said. */
  function rawDetail(cause: unknown): string | undefined {
    if (payloadOf(cause)) return undefined;
    return cause instanceof Error ? cause.message : String(cause);
  }

  /**
   * Picks the folder and checks it (and whether its livro is already here) before asking for the
   * frase-senha: an empty passphrase only runs those checks.
   */
  export async function start() {
    let picked: string;
    try {
      picked = await FileService.PickFolder(m.sync_add_pick_title());
    } catch (cause) {
      toasts.push({ title: errorMessage(cause), detail: rawDetail(cause), tone: "error" });
      return;
    }
    if (!picked) return; // cancelled
    await begin(picked);
  }

  /** Same as start() for a folder that is already chosen (for example one the sync screen turned down). */
  export async function begin(picked: string) {
    try {
      await SyncService.AddFromFolder(picked, "", false);
    } catch (cause) {
      const payload = payloadOf(cause);
      if (payload?.code === "sync_passphrase_required") {
        folder = picked;
        passphrase = error = "";
        remember = false;
        available = await SyncService.VaultAvailable().catch(() => false);
        open = true;
        return;
      }
      const id = payload?.code === "sync_ledger_already_here" ? String(payload.params?.ledger_id ?? "") : "";
      toasts.push({
        // "No file of this livro" means something else here than when sending.
        title: payload?.code === "sync_remote_missing" ? m.sync_add_no_ledger() : errorMessage(cause),
        detail: rawDetail(cause),
        tone: "error",
        action: id ? { label: m.sync_add_open_existing(), run: () => onopen(id) } : undefined,
      });
    }
  }

  async function add(): Promise<boolean> {
    try {
      const ledger = await SyncService.AddFromFolder(folder, passphrase, remember && available);
      passphrase = "";
      await ledgerState.refresh();
      toasts.push({ title: m.sync_add_done({ name: ledger.name }), tone: "success" });
      onadded(ledger);
      return true;
    } catch (cause) {
      error = errorMessage(cause);
      return false;
    }
  }
</script>

<Dialog
  bind:open
  title={m.sync_add_title()}
  description={m.sync_add_text()}
  confirmLabel={m.sync_add_confirm()}
  confirmDisabled={passphrase === ""}
  onconfirm={add}
>
  <PasswordField label={m.sync_passphrase_label()} {error} bind:value={passphrase} oninput={() => (error = "")} data-autofocus />
  <label class="fp-check">
    <input type="checkbox" bind:checked={remember} disabled={!available} />
    {m.sync_remember()}
  </label>
  {#if !available}
    <p class="fp-hint" data-testid="sync-no-vault">{m.sync_no_vault()}</p>
  {/if}
</Dialog>
