// In-memory stand-in for the Go SyncService (M3-S1). The folder is a made-up path: its name picks
// the validation outcome the real service would reach on disk, and a test hook sets the rest.
//
//   /sync/meu              holds this ledger's file (accepted; state both_changed)
//   /sync/inexistente      missing or unreadable      /sync/somente-leitura   not writable
//   /dados/sync            inside the data folder     /sync/outro-livro       used by "Família"
//   /sync/arquivo-de-outro holds another ledger's file /sync/varios            holds several
//   anything else under /sync is empty and writable

export interface SyncStatusView {
  state: string;
  folder: string;
  remoteModifiedAt: string;
  localChanges: number;
  lastSyncAt: string;
  askOnClose: boolean;
}

/** What a test can set through `window.__mockSync.set(...)`. */
interface Hook {
  /** The folder file: absent, the same bytes as last synced, different bytes, or another ledger's. */
  remote?: "none" | "same" | "different" | "other-ledger";
  /** The folder disappeared (or became unreadable). */
  folderGone?: boolean;
  /** Changes made here since the last sync. */
  localChanges?: number;
  /** The ledger was synced on this computer before. */
  syncedHere?: boolean;
  remoteModifiedAt?: string;
  lastSyncAt?: string;
  /** What is wrong with the folder file when received: "" (nothing), incomplete, schema_too_new, mismatch or corrupt. */
  remoteFault?: "" | "incomplete" | "schema_too_new" | "mismatch" | "corrupt";
  /** The ledger name inside the folder file, so a receive visibly changes the screen. */
  remoteName?: string;
  /** The open password differs inside the folder file. */
  remotePasswordChanged?: boolean;
  /** Bump to simulate the folder file changing while the choice screen is open. */
  remoteVersion?: number;
  /** This computer has a password vault (default true). */
  keyring?: boolean;
  /** The frase-senha this computer remembers ("" = none). */
  remembered?: string;
}

interface Config extends Required<Hook> {
  folder: string;
  askOnClose: boolean;
  /** The frase-senha of the file in the folder; empty until a send set it (or the hook made the file appear). */
  passphrase: string;
}

const configs = new Map<string, Config>();

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

function validate(folder: string): { remote: Config["remote"] } {
  const f = folder.trim();
  if (!f || f === "/sync/inexistente") fail("sync_folder_unavailable");
  if (f.startsWith("/dados")) fail("sync_folder_inside_data");
  if (f === "/sync/outro-livro") fail("sync_folder_used_by_ledger", { ledger_name: "Família" });
  if (f === "/sync/arquivo-de-outro") fail("sync_folder_other_ledger", { ledger_id: "mock-other", registered_here: true });
  if (f === "/sync/livro-excluido") fail("sync_folder_other_ledger", { ledger_id: "mock-gone", registered_here: false });
  if (f === "/sync/varios") fail("sync_folder_several_ledgers");
  if (f === "/sync/somente-leitura") fail("sync_folder_not_writable");
  return { remote: f === "/sync/meu" ? "different" : "none" };
}

function status(c: Config | undefined): SyncStatusView {
  if (!c) return { state: "off", folder: "", remoteModifiedAt: "", localChanges: 0, lastSyncAt: "", askOnClose: true };
  const base = {
    folder: c.folder,
    remoteModifiedAt: c.remote === "none" || c.folderGone ? "" : c.remoteModifiedAt,
    localChanges: c.syncedHere ? c.localChanges : 0,
    lastSyncAt: c.lastSyncAt,
    askOnClose: c.askOnClose,
  };
  const localChanged = !c.syncedHere || c.localChanges > 0;
  let state: string;
  if (c.folderGone) state = "folder_unavailable";
  else if (c.remote === "other-ledger") state = "folder_other_ledger";
  else if (c.remote === "none") state = c.syncedHere ? "remote_missing" : "not_sent";
  else {
    const remoteChanged = !c.syncedHere || c.remote === "different";
    state = remoteChanged ? (localChanged ? "both_changed" : "remote_changed") : localChanged ? "local_changes" : "in_sync";
  }
  return { state, ...base };
}

/** The mock SyncService over the open ledger (`currentId` says which one that is). */
export function createSyncBackend(
  currentId: () => string | null,
  onReceived: (name: string) => void = () => {},
  addLedger: (name: string) => { id: string; name: string; lastOpened: string; locked: boolean } = () => ({ id: "x", name: "x", lastOpened: "", locked: false }),
) {
  const open = (): string => currentId() ?? fail("no_ledger_open");

  // Tests set the remote and local state of the open ledger through this hook.
  (globalThis as { __mockSync?: unknown }).__mockSync = {
    set: (hook: Hook) => {
      const c = configs.get(currentId() ?? "");
      if (c) Object.assign(c, hook);
    },
  };

  return {
    SyncService: {
      Settings: () => {
        const c = configs.get(open());
        return ok(c ? { folder: c.folder, askOnClose: c.askOnClose, lastSyncAt: c.lastSyncAt } : null);
      },
      Configure: (folder: string) => {
        const id = open();
        const { remote } = validate(folder);
        const prev = configs.get(id);
        const same = prev?.folder === folder.trim();
        configs.set(
          id,
          same
            ? { ...prev!, folder: folder.trim() }
            : {
                folder: folder.trim(),
                askOnClose: prev?.askOnClose ?? true,
                remote,
                folderGone: false,
                localChanges: 0,
                syncedHere: false,
                remoteModifiedAt: "2026-10-22T14:30:00Z",
                lastSyncAt: "",
                passphrase: "",
                remoteFault: "",
                remoteName: "",
                remotePasswordChanged: false,
                remoteVersion: 1,
                keyring: true,
                remembered: "",
              },
        );
        return ok(status(configs.get(id)));
      },
      Disable: () => {
        configs.delete(open());
        return ok(undefined);
      },
      SetAskOnClose: (ask: boolean) => {
        const c = configs.get(open()) ?? fail("sync_not_configured");
        c.askOnClose = ask;
        return ok(undefined);
      },
      Status: () => ok(status(configs.get(open()))),
      ShouldAskOnClose: () => {
        const id = currentId();
        const c = id ? configs.get(id) : undefined;
        return ok(!!c && c.askOnClose && (!c.syncedHere || c.localChanges > 0));
      },
      VaultAvailable: () => ok(true),
      // The folder name picks what the real folder would hold.
      AddFromFolder: (folder: string, passphrase: string, remember = false) => {
        void remember;
        switch (folder) {
          case "/nuvem/vazia":
            fail("sync_remote_missing");
            break;
          case "/nuvem/varios":
            fail("sync_folder_several_ledgers");
            break;
          case "/nuvem/dentro-dos-dados":
            fail("sync_folder_inside_data");
            break;
          case "/nuvem/ja-aqui":
            fail("sync_ledger_already_here", { ledger_name: "Família", ledger_id: "mock-2" });
            break;
          case "/sync/livro-excluido":
          case "/nuvem/livro":
          case "/nuvem/incompleto":
          case "/nuvem/versao-nova":
            break;
          default:
            fail("sync_remote_missing");
        }
        if (!passphrase) fail("sync_passphrase_required");
        if (passphrase !== "frase de teste 123") fail("sync_passphrase_wrong");
        if (folder === "/nuvem/incompleto") fail("sync_remote_incomplete");
        if (folder === "/nuvem/versao-nova") fail("sync_schema_too_new", { found: 99, supported: 10 });
        return ok(addLedger("Livro da pasta"));
      },
      Passphrase: () => {
        const c = configs.get(open());
        return ok({ available: c?.keyring ?? true, remembered: !!c?.remembered && c.keyring });
      },
      Forget: () => {
        const c = configs.get(open());
        if (c) c.remembered = "";
        return ok(undefined);
      },
      ChangePassphrase: (current: string, next: string, remember: boolean) => {
        const c = configs.get(open()) ?? fail("sync_not_configured");
        const state = status(c).state;
        if (state === "remote_changed") fail("sync_remote_changed");
        if (state === "both_changed") fail("sync_both_changed");
        if (state !== "in_sync" && state !== "local_changes") fail("sync_remote_missing");
        const length = [...next].length;
        if (length < 8) fail("sync_passphrase_too_short", { min: 8, max: 256 });
        if (length > 256) fail("sync_passphrase_too_long", { min: 8, max: 256 });
        const given = current || c.remembered || fail("sync_passphrase_required");
        if (c.passphrase && given !== c.passphrase) fail("sync_passphrase_wrong");
        Object.assign(c, { passphrase: next, localChanges: 0, syncedHere: true, remote: "same", lastSyncAt: new Date().toISOString() });
        if (c.keyring && (remember || c.remembered)) c.remembered = next;
        return ok(status(c));
      },
      Receive: (passphrase: string, remember = false) => {
        const c = configs.get(open()) ?? fail("sync_not_configured");
        const state = status(c).state;
        if (state === "folder_unavailable") fail("sync_folder_unavailable");
        if (state === "folder_other_ledger") fail("sync_folder_other_ledger");
        if (state === "not_sent" || state === "remote_missing") fail("sync_remote_missing");
        if (state === "local_changes") fail("sync_local_changes");
        if (state === "both_changed") fail("sync_both_changed");
        if (state === "in_sync") return ok({ outcome: "in_sync", passwordChanged: false, status: status(c) });
        const typed = passphrase !== "";
        if (!typed) {
          if (!c.remembered || !c.keyring) fail("sync_passphrase_required");
          passphrase = c.remembered;
        }
        if (c.remoteFault === "incomplete") fail("sync_remote_incomplete");
        if (c.passphrase && passphrase !== c.passphrase) fail("sync_passphrase_wrong");
        if (c.remoteFault === "schema_too_new") fail("sync_schema_too_new", { found: 99, supported: 10 });
        if (c.remoteFault === "mismatch") fail("sync_ledger_mismatch");
        if (c.remoteFault === "corrupt") fail("sync_remote_corrupt", { count: 2 });
        if (typed && c.keyring && (remember || c.remembered)) c.remembered = passphrase;
        const passwordChanged = c.remotePasswordChanged;
        Object.assign(c, { syncedHere: true, localChanges: 0, remote: "same", lastSyncAt: new Date().toISOString() });
        if (c.remoteName) onReceived(c.remoteName);
        return ok({ outcome: "received", passwordChanged, status: status(c) });
      },
      Choice: () => {
        const c = configs.get(open()) ?? fail("sync_not_configured");
        if (status(c).state !== "both_changed") fail("sync_remote_changed_again");
        return ok({
          remoteModifiedAt: c.remoteModifiedAt,
          localChanges: c.syncedHere ? c.localChanges : 0,
          neverSyncedHere: !c.syncedHere,
          remoteHash: `v${c.remoteVersion}`,
        });
      },
      KeepMine: (passphrase: string, remoteHash: string) => {
        const c = configs.get(open()) ?? fail("sync_not_configured");
        if (status(c).state !== "both_changed" || remoteHash !== `v${c.remoteVersion}`) fail("sync_remote_changed_again");
        if (c.passphrase && passphrase !== c.passphrase) fail("sync_passphrase_wrong");
        Object.assign(c, { passphrase, remote: "same", syncedHere: true, localChanges: 0, lastSyncAt: new Date().toISOString() });
        return ok({ outcome: "sent", status: status(c) });
      },
      UseFolder: (passphrase: string, remoteHash: string) => {
        const c = configs.get(open()) ?? fail("sync_not_configured");
        if (status(c).state !== "both_changed" || remoteHash !== `v${c.remoteVersion}`) fail("sync_remote_changed_again");
        if (c.passphrase && passphrase !== c.passphrase) fail("sync_passphrase_wrong");
        const passwordChanged = c.remotePasswordChanged;
        Object.assign(c, { syncedHere: true, localChanges: 0, remote: "same", lastSyncAt: new Date().toISOString() });
        if (c.remoteName) onReceived(c.remoteName);
        return ok({ outcome: "received", passwordChanged, status: status(c) });
      },
      Send: (passphrase: string, confirmMissing: boolean, remember = false) => {
        const c = configs.get(open()) ?? fail("sync_not_configured");
        const state = status(c).state;
        if (state === "folder_unavailable") fail("sync_folder_unavailable");
        if (state === "folder_other_ledger") fail("sync_folder_other_ledger");
        if (state === "remote_changed") fail("sync_remote_changed");
        if (state === "both_changed") fail("sync_both_changed");
        if (state === "in_sync") return ok({ outcome: "in_sync", status: status(c) });
        if (state === "remote_missing" && !confirmMissing) fail("sync_remote_missing");
        const typed = passphrase !== "";
        if (!typed && state !== "not_sent" && state !== "remote_missing") {
          if (!c.remembered || !c.keyring) fail("sync_passphrase_required");
          passphrase = c.remembered;
        }
        if (state === "not_sent" || state === "remote_missing") {
          const length = [...passphrase].length;
          if (length < 8) fail("sync_passphrase_too_short", { min: 8, max: 256 });
          if (length > 256) fail("sync_passphrase_too_long", { min: 8, max: 256 });
        } else if (c.passphrase && passphrase !== c.passphrase) {
          fail("sync_passphrase_wrong");
        }
        if (typed && c.keyring && (remember || c.remembered)) c.remembered = passphrase;
        Object.assign(c, {
          passphrase,
          remote: "same",
          syncedHere: true,
          localChanges: 0,
          lastSyncAt: new Date().toISOString(),
          remoteModifiedAt: new Date().toISOString(),
        });
        return ok({ outcome: "sent", status: status(c) });
      },
    },
  };
}
