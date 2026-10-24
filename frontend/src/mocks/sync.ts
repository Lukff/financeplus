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
}

interface Config extends Required<Hook> {
  folder: string;
  askOnClose: boolean;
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
  if (f === "/sync/arquivo-de-outro") fail("sync_folder_other_ledger");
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
export function createSyncBackend(currentId: () => string | null) {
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
    },
  };
}
