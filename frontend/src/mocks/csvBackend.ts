// The CSV side of the mock import service: reading with a mapping, the preview and the saved
// profiles. The pipeline (plan, commit, undo) stays in imports.ts and treats a mapped CSV like any
// other statement.

import {
  CsvError,
  layoutKey,
  parseCsv,
  readTable,
  sniff,
  validate as validateCsv,
  type CsvSettings,
} from "./csvImport";
import type { Statement } from "./importTypes";

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

export interface StoredProfile {
  id: number;
  name: string;
  settings: CsvSettings;
  layoutKey: string;
  lastAccountId: number;
}

/** Reads a generic CSV with the mapping the user confirmed. */
export function parseMappedCsv(bytes: Uint8Array, s: CsvSettings, profileId: number): Statement<never> {
  try {
    const c = parseCsv(bytes, s);
    return {
      source: "csv",
      sourceName: "CSV",
      kind: c.kind,
      currency: "",
      periodStart: c.periodStart,
      periodEnd: c.periodEnd,
      balance: c.balance,
      balanceDate: c.balanceDate,
      externalAccountId: "",
      profileId,
      lines: c.lines.map((l) => ({
        date: l.date,
        amount: l.amount,
        description: l.description,
        externalId: l.externalId,
      })),
    };
  } catch (e) {
    if (e instanceof CsvError) fail(e.code, e.params);
    throw e;
  }
}

interface Deps<S, I> {
  profiles(): StoredProfile[];
  setProfiles(list: StoredProfile[]): void;
  batches(): { profileId: number }[];
  account(id: number): { id: number; closed: boolean; placeholder: boolean } | undefined;
  statementInfo(st: S): I;
  parseStatement(data: string | null, settings: CsvSettings | null, profileId: number): S;
  hash(data: string | null): Promise<string>;
  toBytes(data: string | null): Uint8Array;
}

export function createCsvBackend<S, I>(d: Deps<S, I>) {
  let profileSeq = 1;

  const profileDto = (p: StoredProfile) => ({
    id: p.id,
    name: p.name,
    settings: structuredClone(p.settings),
    lastAccountId: p.lastAccountId,
  });

  const usable = (id: number) => {
    const a = id ? d.account(id) : undefined;
    return a && !a.closed && !a.placeholder ? a.id : 0;
  };

  function checkProfile(id: number) {
    if (id && !d.profiles().some((p) => p.id === id)) fail("import_profile_not_found", { id });
  }

  /** What Read answers for a CSV no dedicated source recognizes: the matching profile, else a guess. */
  function needsMapping(data: string | null, fileName: string, sha: string) {
    const bytes = d.toBytes(data);
    const profiles = d.profiles();
    const matched = profiles.find((p) => p.layoutKey !== "" && layoutKey(bytes, p.settings) === p.layoutKey);
    const settings = matched?.settings ?? sniff(bytes);
    if (!settings) fail("csv_needs_mapping");
    return {
      fileName,
      fileSha256: sha,
      statement: {
        source: "csv",
        sourceName: "CSV",
        accountKind: settings!.kind,
        currency: "",
        periodStart: "",
        periodEnd: "",
        balance: null,
        balanceDate: "",
        externalAccountId: "",
        lineCount: 0,
        cardInvoice: null,
      },
      suggestedAccountId: usable(matched?.lastAccountId ?? 0),
      needsMapping: true,
      mapping: { settings, profileId: matched?.id ?? 0, profiles: profiles.map(profileDto) },
    };
  }

  const service = {
    ReadMapped: async (req: { data: string | null; fileName: string; settings: CsvSettings; profileId: number }) => {
      checkProfile(req.profileId);
      const st = d.parseStatement(req.data, req.settings, req.profileId);
      const profile = d.profiles().find((p) => p.id === req.profileId);
      return structuredClone({
        fileName: req.fileName,
        fileSha256: await d.hash(req.data),
        statement: d.statementInfo(st),
        suggestedAccountId: usable(profile?.lastAccountId ?? 0),
        needsMapping: false,
        mapping: null,
      });
    },

    CSVPreview: async (req: { data: string | null; settings: CsvSettings }) => {
      const bytes = d.toBytes(req.data);
      const read = {
        ...req.settings,
        delimiter: [",", ";", "\t", "|"].includes(req.settings.delimiter) ? req.settings.delimiter : ",",
        encoding: req.settings.encoding === "windows-1252" ? "windows-1252" : "utf-8",
        skipStart: Math.max(0, req.settings.skipStart),
        skipEnd: Math.max(0, req.settings.skipEnd),
      };
      const table = readTable(bytes, read);
      const out = {
        header: table.header,
        rows: table.rows.slice(0, 12).map((r) => r.cells),
        columns: Math.max(table.header.length, ...table.rows.map((r) => r.cells.length), 0),
        total: table.rows.length,
        lines: [] as {
          line: number;
          date: string;
          time: string;
          amount: number;
          description: string;
          externalId: string;
        }[],
        problem: null as { code: string; params: Record<string, unknown> } | null,
      };
      try {
        const c = parseCsv(bytes, req.settings);
        out.lines = c.lines.slice(0, 12).map((l) => ({
          line: l.line,
          date: l.date,
          time: l.time,
          amount: l.amount,
          description: l.description,
          externalId: l.externalId,
        }));
      } catch (e) {
        if (!(e instanceof CsvError)) throw e;
        out.problem = { code: e.code, params: e.params };
      }
      return ok(out);
    },

    Profiles: async () => ok(d.profiles().map(profileDto)),

    SaveProfile: async (req: { id: number; name: string; settings: CsvSettings; data: string | null }) => {
      const bad = validateCsv(req.settings);
      if (bad) fail(bad.code, bad.params);
      const name = req.name.trim();
      if (!name) fail("import_profile_name_empty");
      const list = d.profiles();
      if (list.some((p) => p.id !== req.id && p.name.toLowerCase() === name.toLowerCase()))
        fail("import_profile_name_taken");
      const key = layoutKey(d.toBytes(req.data), req.settings);
      let p = list.find((x) => x.id === req.id);
      if (req.id && !p) fail("import_profile_not_found", { id: req.id });
      if (p) Object.assign(p, { name, settings: structuredClone(req.settings), layoutKey: key });
      else
        list.push(
          (p = { id: profileSeq++, name, settings: structuredClone(req.settings), layoutKey: key, lastAccountId: 0 }),
        );
      return ok(profileDto(p!));
    },

    RenameProfile: async (id: number, name: string) => {
      const list = d.profiles();
      const p = list.find((x) => x.id === id);
      if (!p) fail("import_profile_not_found", { id });
      if (!name.trim()) fail("import_profile_name_empty");
      if (list.some((x) => x.id !== id && x.name.toLowerCase() === name.trim().toLowerCase()))
        fail("import_profile_name_taken");
      p!.name = name.trim();
      return ok(undefined);
    },

    DeleteProfile: async (id: number) => {
      d.setProfiles(d.profiles().filter((p) => p.id !== id));
      for (const b of d.batches()) if (b.profileId === id) b.profileId = 0;
      return ok(undefined);
    },
  };

  return { needsMapping, service };
}
