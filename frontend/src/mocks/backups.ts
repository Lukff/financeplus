// In-memory stand-in for the Go BackupService (M3-S6). The names of the sample backups pick the
// outcome of a restore, the way the real file contents would.

export interface BackupView {
  name: string;
  kind: string;
  at: string;
  size: number;
  encrypted: boolean;
  readable: boolean;
  schemaVersion: number;
  transactions: number;
  latestTransaction: string;
}

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const sample = (name: string, kind: string, at: string, extra: Partial<BackupView> = {}): BackupView => ({
  name,
  kind,
  at,
  size: 184_320,
  encrypted: false,
  readable: true,
  schemaVersion: 10,
  transactions: 42,
  latestTransaction: "2026-10-20",
  ...extra,
});

const initial = (): BackupView[] => [
  sample("20261023T180000.000Z-before-pull.db", "before-pull", "2026-10-23T18:00:00Z"),
  sample("20261022T120000.000Z-discarded-local.db", "discarded-local", "2026-10-22T12:00:00Z", { transactions: 40, latestTransaction: "2026-10-18" }),
  sample("20261021T090000.000Z-discarded-remote.fpl.age", "discarded-remote", "2026-10-21T09:00:00Z", { encrypted: true, size: 2048, schemaVersion: 0, transactions: 0, latestTransaction: "" }),
  sample("20261020T101500.000Z-before-undo.db", "before-undo", "2026-10-20T10:15:00Z", { transactions: 30 }),
  sample("20261019T080000.000Z-before-migration.db", "before-migration", "2026-10-19T08:00:00Z", { schemaVersion: 9, transactions: 25 }),
  sample("20261018T070000.000Z-before-restore.db", "before-restore", "2026-10-18T07:00:00Z", { readable: false, schemaVersion: 0, transactions: 0, latestTransaction: "" }),
  sample("20261017T060000.000Z-before-pull-other.db", "before-pull", "2026-10-17T06:00:00Z"),
  sample("20261016T050000.000Z-before-pull-newer.db", "before-pull", "2026-10-16T05:00:00Z", { schemaVersion: 99 }),
];

export const BACKUP_PASSPHRASE = "frase de teste 123";

/** The mock BackupService; `onRestored` lets the ledger mock show that its data was replaced. */
export function createBackupBackend(onRestored: (name: string) => void) {
  let list = initial();
  return {
    BackupService: {
      List: () => Promise.resolve(structuredClone(list)),
      Restore: (name: string, passphrase: string) => {
        const backup = list.find((b) => b.name === name) ?? fail("backup_not_found");
        if (!backup.readable) fail("backup_unreadable");
        if (name.includes("-other")) fail("backup_other_ledger");
        if (name.includes("-newer")) fail("schema_too_new", { found: 99, supported: 10 });
        if (backup.encrypted && passphrase !== BACKUP_PASSPHRASE) fail("sync_passphrase_wrong");
        list = [sample("20261024T150000.000Z-before-restore.db", "before-restore", new Date().toISOString()), ...list];
        onRestored(`Pessoal (cópia de ${backup.at.slice(0, 10)})`);
        return Promise.resolve({ passwordChanged: name.includes("before-undo") });
      },
    },
  };
}
