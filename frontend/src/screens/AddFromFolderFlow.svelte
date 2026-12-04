<script lang="ts">
  import { FileService, SyncService } from "$bindings";
  import type { LedgerSummary } from "$bindings";
  import { errorMessage, payloadOf } from "$lib/errors";
  import { ledgerState } from "$lib/ledger.svelte";
  import { keyringText } from "$lib/keyringText";
  import { logFailure } from "$lib/logFailure";
  import { m } from "$lib/paraglide/messages";
  import { toasts } from "$lib/toasts.svelte";
  import Dialog from "$lib/components/Dialog.svelte";
  import PasswordField from "$lib/components/PasswordField.svelte";

  interface Props {
    /** `password` is the ledger password just typed, so the caller can open the livro without asking again. */
    onadded: (ledger: LedgerSummary, password: string) => void;
    onopen: (id: string) => void;
  }

  let { onadded, onopen }: Props = $props();

  let open = $state(false);
  let folder = $state("");
  let passphrase = $state("");
  let error = $state("");
  let vault = $state(true);

  /** For an error that carries no code (so the generic message hides it): what the call actually said. */
  function rawDetail(cause: unknown): string | undefined {
    if (payloadOf(cause)) return undefined;
    return cause instanceof Error ? cause.message : String(cause);
  }

  /**
   * Picks the folder and validates it (and whether its livro is already local) before asking for the
   * password: an empty one only runs those checks.
   */
  export async function start() {
    let picked: string;
    try {
      picked = await FileService.PickFolder(m.sync_add_pick_title(), m.dialog_folder_button());
    } catch (cause) {
      toasts.push({ title: errorMessage(cause), detail: rawDetail(cause), tone: "error" });
      return;
    }
    if (!picked) return;
    await begin(picked);
  }

  export async function begin(picked: string) {
    try {
      // An unencrypted copy needs no password: this call already adds the livro.
      const ledger = await SyncService.AddFromFolder(picked, "");
      await ledgerState.refresh();
      toasts.push({ title: m.sync_add_done({ name: ledger.name }), tone: "success" });
      onadded(ledger, "");
    } catch (cause) {
      const payload = payloadOf(cause);
      if (payload?.code === "sync_passphrase_required") {
        vault = await SyncService.VaultAvailable().catch((error) => {
          logFailure(error);
          return true;
        });
        folder = picked;
        passphrase = error = "";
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
      const ledger = await SyncService.AddFromFolder(folder, passphrase);
      const typed = passphrase;
      passphrase = "";
      await ledgerState.refresh();
      toasts.push({ title: m.sync_add_done({ name: ledger.name }), tone: "success" });
      onadded(ledger, typed);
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
  description={keyringText(vault, m.sync_add_text, m.sync_add_text_no_keyring)}
  confirmLabel={m.sync_add_confirm()}
  confirmDisabled={passphrase === ""}
  onconfirm={add}
>
  <PasswordField
    label={m.sync_passphrase_label()}
    {error}
    bind:value={passphrase}
    oninput={() => (error = "")}
    data-autofocus
  />
</Dialog>
