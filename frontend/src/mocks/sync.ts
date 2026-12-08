// Validation outcomes depend on the mocked folder path:
//
//   /sync/meu              holds this ledger's file (accepted; state both_changed)
//   /sync/inexistente      missing or unreadable      /sync/somente-leitura   not writable
//   /dados/sync            inside the data folder     /sync/outro-perfil       used by "Família"
//   /sync/arquivo-de-outro holds another ledger's file /sync/varios            holds several
//   anything else under /sync is empty and writable

export interface SyncStatusView {
  state: string;
  folder: string;
  remoteModifiedAt: string;
  localChanges: number;
  lastSyncAt: string;
  askOnClose: boolean;
  /** The copy in the folder is not encrypted. */
  plain: boolean;
}

/** What a test can set through `window.__mockSync.set(...)`. */
interface Hook {
  /** The folder file: absent, the same bytes as last synced, different bytes, or another ledger's. */
  remote?: "none" | "same" | "different" | "other-ledger";
  /**
   * The folder file is not encrypted. With `remote: "different"` and a password on this ledger it is
   * what the other computer leaves after removing the password.
   */
  plain?: boolean;
  /** The folder holds both the encrypted and the plain form of the file. */
  bothForms?: boolean;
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
  /** Bump to simulate the folder file changing while the choice screen is open. */
  remoteVersion?: number;
  /** This computer has a password vault (default true). */
  keyring?: boolean;
  /** The ledger password this computer keeps in its keyring, which also opens the folder file ("" = none). */
  remembered?: string;
}

interface Config extends Required<Hook> {
  folder: string;
  askOnClose: boolean;
  /** The password the file in the folder is encrypted with; empty until a send set it (or the hook made the file appear). */
  passphrase: string;
}

const configs = new Map<string, Config>();

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

/** Whether the ledger has already been synced on this computer (its password then changes only here). */
export const hasSynced = (id: string | null): boolean => !!configs.get(id ?? "")?.syncedHere;

function validate(folder: string): { remote: Config["remote"] } {
  const f = folder.trim();
  if (!f || f === "/sync/inexistente") fail("sync_folder_unavailable");
  if (f.startsWith("/dados")) fail("sync_folder_inside_data");
  if (f === "/sync/outro-perfil") fail("sync_folder_used_by_ledger", { ledger_name: "Família" });
  if (f === "/sync/arquivo-de-outro")
    fail("sync_folder_other_ledger", { ledger_id: "mock-other", registered_here: true });
  if (f === "/sync/perfil-excluido")
    fail("sync_folder_other_ledger", { ledger_id: "mock-gone", registered_here: false });
  if (f === "/sync/varios") fail("sync_folder_several_ledgers");
  if (f === "/sync/somente-leitura") fail("sync_folder_not_writable");
  return { remote: f === "/sync/meu" ? "different" : "none" };
}

function status(c: Config | undefined): SyncStatusView {
  if (!c)
    return {
      state: "off",
      folder: "",
      remoteModifiedAt: "",
      localChanges: 0,
      lastSyncAt: "",
      askOnClose: true,
      plain: false,
    };
  const base = {
    folder: c.folder,
    remoteModifiedAt: c.remote === "none" || c.folderGone ? "" : c.remoteModifiedAt,
    localChanges: c.syncedHere ? c.localChanges : 0,
    lastSyncAt: c.lastSyncAt,
    askOnClose: c.askOnClose,
    plain: c.plain && c.remote !== "none" && c.remote !== "other-ledger" && !c.folderGone,
  };
  const localChanged = !c.syncedHere || c.localChanges > 0;
  let state: string;
  if (c.folderGone) state = "folder_unavailable";
  else if (c.bothForms && c.remote !== "none") state = "folder_both_forms";
  else if (c.remote === "other-ledger") state = "folder_other_ledger";
  else if (c.remote === "none") state = c.syncedHere ? "remote_missing" : "not_sent";
  else {
    const remoteChanged = !c.syncedHere || c.remote === "different";
    state = remoteChanged
      ? localChanged
        ? "both_changed"
        : "remote_changed"
      : localChanged
        ? "local_changes"
        : "in_sync";
  }
  return { state, ...base };
}

/** The ledger password registry of the picker: the sync file shares it. */
export interface LedgerPasswords {
  get(id: string): string;
  set(id: string, password: string): void;
  /** The ledger loses its password (and stops asking for it). */
  clear(id: string): void;
}

export function createSyncBackend(
  currentId: () => string | null,
  onReceived: (name: string) => void = () => {},
  addLedger: (name: string) => {
    id: string;
    name: string;
    currency: string;
    color: string;
    icon: string;
    lastOpened: string;
    locked: boolean;
    hasPassword: boolean;
    passwordLost: boolean;
  } = () => ({
    id: "x",
    name: "x",
    currency: "BRL",
    color: "",
    icon: "",
    lastOpened: "",
    locked: false,
    hasPassword: false,
    passwordLost: false,
  }),
  passwords: LedgerPasswords = { get: () => "", set: () => {}, clear: () => {} },
) {
  const open = (): string => currentId() ?? fail("no_ledger_open");
  const kept = (id: string, c: Config): string => (c.keyring ? c.remembered || passwords.get(id) : "");
  /** The typed password, or the kept one when nothing was typed. */
  const resolve = (id: string, c: Config, typed: string): string =>
    typed || kept(id, c) || fail("sync_passphrase_required");
  /** The ledger stops having a password: the keyring entry goes too. */
  const drop = (id: string, c: Config) => {
    c.remembered = "";
    passwords.clear(id);
  };
  /** The states where the folder copy can be rewritten (same checks as changing the password). */
  const rewritable = (c: Config) => {
    const state = status(c).state;
    if (state === "remote_changed") fail("sync_remote_changed");
    if (state === "both_changed") fail("sync_both_changed");
    if (state === "folder_both_forms") fail("sync_folder_both_forms");
    if (state !== "in_sync" && state !== "local_changes") fail("sync_remote_missing");
  };
  /** A password that worked becomes the ledger password. */
  const keep = (id: string, c: Config, password: string) => {
    if (!c.keyring) return;
    c.remembered = password;
    passwords.set(id, password);
  };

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
                remoteVersion: 1,
                keyring: !(globalThis as { __mockNoKeyring?: boolean }).__mockNoKeyring,
                remembered: "",
                plain: false,
                bothForms: false,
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
      // E2E: globalThis.__mockNoKeyring simulates a computer without an OS keyring.
      VaultAvailable: () => ok(!(globalThis as { __mockNoKeyring?: boolean }).__mockNoKeyring),
      AddFromFolder: (folder: string, passphrase: string) => {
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
          case "/sync/perfil-excluido":
          case "/nuvem/sem-senha":
          case "/nuvem/perfil":
          case "/nuvem/incompleto":
          case "/nuvem/versao-nova":
            break;
          default:
            fail("sync_remote_missing");
        }
        // An unencrypted copy (/nuvem/sem-senha) adds without any password.
        const plain = folder === "/nuvem/sem-senha";
        if (!plain && !passphrase) fail("sync_passphrase_required");
        if (!plain && passphrase !== "frase de teste 123") fail("sync_passphrase_wrong");
        if (folder === "/nuvem/incompleto") fail("sync_remote_incomplete");
        if (folder === "/nuvem/versao-nova") fail("sync_schema_too_new", { found: 99, supported: 10 });
        const added = addLedger("Perfil da pasta");
        if (!plain && !(globalThis as { __mockNoKeyring?: boolean }).__mockNoKeyring)
          passwords.set(added.id, passphrase);
        return ok(added);
      },
      Passphrase: () => {
        const c = configs.get(open());
        if ((globalThis as { __mockNoKeyring?: boolean }).__mockNoKeyring)
          return ok({ available: false, remembered: false });
        return ok({ available: c?.keyring ?? true, remembered: !!c && !!kept(open(), c) });
      },
      ChangePassphrase: (current: string, next: string) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        rewritable(c);
        if (c.plain) fail("ledger_password_not_set");
        const length = [...next].length;
        if (length < 8) fail("sync_passphrase_too_short", { min: 8, max: 256 });
        if (length > 256) fail("sync_passphrase_too_long", { min: 8, max: 256 });
        if (!current) fail("sync_passphrase_required");
        if (c.passphrase && current !== c.passphrase) fail("sync_passphrase_wrong");
        Object.assign(c, {
          passphrase: next,
          localChanges: 0,
          syncedHere: true,
          remote: "same",
          lastSyncAt: new Date().toISOString(),
        });
        keep(id, c, next);
        return ok(status(c));
      },
      SetPassphrase: (next: string) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        rewritable(c);
        if (!c.plain || kept(id, c)) fail("ledger_password_already_set");
        const length = [...next].length;
        if (length < 8) fail("sync_passphrase_too_short", { min: 8, max: 256 });
        if (length > 256) fail("sync_passphrase_too_long", { min: 8, max: 256 });
        Object.assign(c, {
          plain: false,
          passphrase: next,
          localChanges: 0,
          syncedHere: true,
          remote: "same",
          lastSyncAt: new Date().toISOString(),
        });
        keep(id, c, next);
        return ok(status(c));
      },
      RemovePassphrase: (current: string) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        rewritable(c);
        if (!current) fail("sync_passphrase_required");
        if (c.plain || !kept(id, c)) fail("ledger_password_not_set");
        if (current !== (c.passphrase || kept(id, c))) fail("sync_passphrase_wrong");
        drop(id, c);
        Object.assign(c, {
          plain: true,
          passphrase: "",
          localChanges: 0,
          syncedHere: true,
          remote: "same",
          lastSyncAt: new Date().toISOString(),
        });
        return ok(status(c));
      },
      SendUnencrypted: (confirmMissing: boolean) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        const state = status(c).state;
        if (state === "folder_unavailable") fail("sync_folder_unavailable");
        if (state === "folder_other_ledger") fail("sync_folder_other_ledger");
        if (state === "folder_both_forms") fail("sync_folder_both_forms");
        if (state === "remote_changed") fail("sync_remote_changed");
        if (state === "both_changed") fail("sync_both_changed");
        if (state === "in_sync") return ok({ outcome: "in_sync", status: status(c) });
        if (state === "remote_missing" && !confirmMissing) fail("sync_remote_missing");
        if (kept(id, c)) fail("ledger_password_already_set");
        Object.assign(c, {
          plain: true,
          passphrase: "",
          remote: "same",
          syncedHere: true,
          localChanges: 0,
          lastSyncAt: new Date().toISOString(),
          remoteModifiedAt: new Date().toISOString(),
        });
        return ok({ outcome: "sent", status: status(c) });
      },
      Receive: (passphrase: string, acceptRemoved: boolean) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        const state = status(c).state;
        if (state === "folder_unavailable") fail("sync_folder_unavailable");
        if (state === "folder_other_ledger") fail("sync_folder_other_ledger");
        if (state === "folder_both_forms") fail("sync_folder_both_forms");
        if (state === "not_sent" || state === "remote_missing") fail("sync_remote_missing");
        if (state === "local_changes") fail("sync_local_changes");
        if (state === "both_changed") fail("sync_both_changed");
        if (state === "in_sync") return ok({ outcome: "in_sync", status: status(c) });
        if (c.plain) {
          // Nothing to decrypt; a password kept here goes only when the user accepts the removal.
          if (c.remoteFault === "incomplete") fail("sync_remote_incomplete");
          if (kept(id, c) && !acceptRemoved) fail("sync_password_removed");
          if (kept(id, c)) drop(id, c);
          Object.assign(c, {
            passphrase: "",
            syncedHere: true,
            localChanges: 0,
            remote: "same",
            lastSyncAt: new Date().toISOString(),
          });
          if (c.remoteName) onReceived(c.remoteName);
          return ok({ outcome: "received", status: status(c) });
        }
        passphrase = resolve(id, c, passphrase);
        if (c.remoteFault === "incomplete") fail("sync_remote_incomplete");
        if (c.passphrase && passphrase !== c.passphrase) fail("sync_passphrase_wrong");
        if (c.remoteFault === "schema_too_new") fail("sync_schema_too_new", { found: 99, supported: 10 });
        if (c.remoteFault === "mismatch") fail("sync_ledger_mismatch");
        if (c.remoteFault === "corrupt") fail("sync_remote_corrupt", { count: 2 });
        keep(id, c, passphrase);
        Object.assign(c, { syncedHere: true, localChanges: 0, remote: "same", lastSyncAt: new Date().toISOString() });
        if (c.remoteName) onReceived(c.remoteName);
        return ok({ outcome: "received", status: status(c) });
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
      KeepMine: (typed: string, remoteHash: string) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        if (status(c).state !== "both_changed" || remoteHash !== `v${c.remoteVersion}`)
          fail("sync_remote_changed_again");
        const passphrase = resolve(id, c, typed);
        if (c.passphrase && passphrase !== c.passphrase) fail("sync_passphrase_wrong");
        keep(id, c, passphrase);
        Object.assign(c, {
          plain: false,
          passphrase,
          remote: "same",
          syncedHere: true,
          localChanges: 0,
          lastSyncAt: new Date().toISOString(),
        });
        return ok({ outcome: "sent", status: status(c) });
      },
      UseFolder: (typed: string, remoteHash: string, acceptRemoved: boolean) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        if (status(c).state !== "both_changed" || remoteHash !== `v${c.remoteVersion}`)
          fail("sync_remote_changed_again");
        if (c.plain) {
          if (kept(id, c) && !acceptRemoved) fail("sync_password_removed");
          if (kept(id, c)) drop(id, c);
          Object.assign(c, {
            passphrase: "",
            syncedHere: true,
            localChanges: 0,
            remote: "same",
            lastSyncAt: new Date().toISOString(),
          });
          if (c.remoteName) onReceived(c.remoteName);
          return ok({ outcome: "received", status: status(c) });
        }
        const passphrase = resolve(id, c, typed);
        if (c.passphrase && passphrase !== c.passphrase) fail("sync_passphrase_wrong");
        keep(id, c, passphrase);
        Object.assign(c, { syncedHere: true, localChanges: 0, remote: "same", lastSyncAt: new Date().toISOString() });
        if (c.remoteName) onReceived(c.remoteName);
        return ok({ outcome: "received", status: status(c) });
      },
      Send: (passphrase: string, confirmMissing: boolean) => {
        const id = open();
        const c = configs.get(id) ?? fail("sync_not_configured");
        const state = status(c).state;
        if (state === "folder_unavailable") fail("sync_folder_unavailable");
        if (state === "folder_other_ledger") fail("sync_folder_other_ledger");
        if (state === "folder_both_forms") fail("sync_folder_both_forms");
        if (state === "remote_changed") fail("sync_remote_changed");
        if (state === "both_changed") fail("sync_both_changed");
        if (state === "in_sync") return ok({ outcome: "in_sync", status: status(c) });
        if (state === "remote_missing" && !confirmMissing) fail("sync_remote_missing");
        if (state === "local_changes" && c.plain) {
          // An unencrypted copy stays so: no password is needed.
          Object.assign(c, {
            remote: "same",
            localChanges: 0,
            lastSyncAt: new Date().toISOString(),
            remoteModifiedAt: new Date().toISOString(),
          });
          return ok({ outcome: "sent", status: status(c) });
        }
        passphrase = resolve(id, c, passphrase);
        if (state === "not_sent" || state === "remote_missing") {
          const length = [...passphrase].length;
          if (length < 8) fail("sync_passphrase_too_short", { min: 8, max: 256 });
          if (length > 256) fail("sync_passphrase_too_long", { min: 8, max: 256 });
        } else if (c.passphrase && passphrase !== c.passphrase) {
          fail("sync_passphrase_wrong");
        }
        keep(id, c, passphrase);
        Object.assign(c, {
          plain: false,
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
