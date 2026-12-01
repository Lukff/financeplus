// The generic CSV importer of the mock build: the same mapping, refusals and error codes as
// internal/importers/csvmap, on strings (amounts stay integers: centavos are parsed from digits).

import type { StatementLine } from "./importTypes";

export interface CsvSettings {
  kind: string;
  delimiter: string;
  encoding: string;
  skipStart: number;
  skipEnd: number;
  hasHeader: boolean;
  dateColumn: number;
  dateFormat: string;
  timeColumn: number;
  decimal: string;
  thousands: string;
  descriptionColumns: number[];
  amountMode: string;
  amountColumn: number;
  invert: boolean;
  inColumn: number;
  outColumn: number;
  idColumn: number;
  balanceColumn: number;
}

export class CsvError extends Error {
  constructor(
    readonly code: string,
    readonly params: Record<string, unknown> = {},
  ) {
    super(code);
  }
}

const DATE_FORMATS = ["DD/MM/YYYY", "DD-MM-YYYY", "DD.MM.YYYY", "DD/MM/YY", "YYYY-MM-DD", "YYYY/MM/DD", "MM/DD/YYYY"];
const DELIMITERS = [",", ";", "\t", "|"];

interface Row {
  line: number;
  cells: string[];
}

/** Decodes the file the way the mapping says (the preview shows U+FFFD when UTF-8 is wrong). */
export function decodeCsv(bytes: Uint8Array, encoding: string): string {
  const body = bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf ? bytes.subarray(3) : bytes;
  return new TextDecoder(encoding === "windows-1252" ? "windows-1252" : "utf-8").decode(body);
}

export function isValidUtf8(bytes: Uint8Array): boolean {
  try {
    new TextDecoder("utf-8", { fatal: true }).decode(bytes);
    return true;
  } catch {
    return false;
  }
}

/** Splits text into records: quoted fields may hold the delimiter, doubled quotes and line breaks. */
export function readRows(text: string, delimiter: string): Row[] {
  const rows: Row[] = [];
  let cells: string[] = [];
  let cell = "";
  let quoted = false;
  let line = 1;
  let startLine = 1;
  const endRow = () => {
    cells.push(cell);
    if (cells.some((c) => c.trim() !== "")) rows.push({ line: startLine, cells });
    cells = [];
    cell = "";
  };
  for (let i = 0; i < text.length; i++) {
    const c = text[i];
    if (quoted) {
      if (c === '"' && text[i + 1] === '"') ((cell += '"'), i++);
      else if (c === '"') quoted = false;
      else {
        if (c === "\n") line++;
        cell += c;
      }
    } else if (c === '"' && cell === "") quoted = true;
    else if (c === delimiter) (cells.push(cell), (cell = ""));
    else if (c === "\r" && text[i + 1] === "\n") continue;
    else if (c === "\n" || c === "\r") {
      endRow();
      line++;
      startLine = line;
    } else cell += c;
  }
  if (cell !== "" || cells.length > 0) endRow();
  return rows;
}

export interface Table {
  header: string[];
  rows: Row[];
}

export function readTable(bytes: Uint8Array, s: CsvSettings): Table {
  let rows = readRows(decodeCsv(bytes, s.encoding), s.delimiter);
  rows = rows.slice(Math.min(s.skipStart, rows.length));
  let header: string[] = [];
  if (s.hasHeader && rows.length > 0) [header, rows] = [rows[0].cells, rows.slice(1)];
  rows = rows.slice(0, Math.max(0, rows.length - s.skipEnd));
  return { header, rows };
}

/** The layout key of a file read with the mapping's delimiter, encoding and skips ("" when empty). */
export function layoutKey(bytes: Uint8Array, s: CsvSettings): string {
  const t = readTable(bytes, s);
  const cells = s.hasHeader ? t.header : (t.rows[0]?.cells ?? []);
  if (cells.length === 0) return "";
  if (!s.hasHeader) return `#${cells.length}`;
  return cells.map((c) => c.trim().replace(/\s+/g, " ").toLowerCase()).join("\x1f");
}

const fold = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
const timeLike = /^(?:[01]?\d|2[0-3]):[0-5]\d(?::[0-5]\d)?$/;
const valueLike = /^[-+(]?\s*(?:R\$|US\$|\$)?\s*[\d.,\s]+\)?-?$/;
const dateLike = /^\d{1,4}[/.-]\d{1,2}[/.-]\d{1,4}$/;

const ROLE_WORDS: Record<string, string[]> = {
  date: ["data", "date"],
  time: ["hora", "time"],
  amount: ["valor", "amount", "value", "montante"],
  in: ["credito", "credit", "entrada", "receita"],
  out: ["debito", "debit", "saida", "despesa"],
  desc: ["descri", "title", "historico", "memo", "name", "nome", "estabelecimento", "lancamento", "detalhe"],
  id: ["identificador", "id", "documento", "codigo", "referencia", "reference", "nsu"],
  balance: ["saldo", "balance"],
};

function parseDateWith(format: string, text: string): string | null {
  const parts = text.split(/[/.-]/);
  const order = format.split(/[/.-]/);
  if (parts.length !== 3 || order.length !== 3) return null;
  const sep = format.match(/[/.-]/)![0];
  if (text.split(sep).length !== 3) return null;
  const v: Record<string, string> = {};
  for (let i = 0; i < 3; i++) {
    const want = order[i][0];
    if (
      !/^\d+$/.test(parts[i]) ||
      parts[i].length !== (want === "Y" ? order[i].length : want === "D" || want === "M" ? 2 : 0)
    )
      return null;
    v[want] = parts[i];
  }
  const year = Number(v.Y.length === 2 ? `20${v.Y}` : v.Y);
  const iso = `${String(year).padStart(4, "0")}-${v.M}-${v.D}`;
  const d = new Date(`${iso}T00:00:00Z`);
  return Number.isNaN(d.getTime()) || d.toISOString().slice(0, 10) !== iso ? null : iso;
}

function numberFormatOf(values: string[]): { decimal: string; thousands: string } {
  let comma = false;
  let dot = false;
  let dotDecimalOnly = true;
  for (const raw of values) {
    const v = raw.replace(/R\$|US\$|\$/g, "").trim();
    const ci = v.lastIndexOf(",");
    const di = v.lastIndexOf(".");
    comma ||= ci >= 0;
    dot ||= di >= 0;
    if (di >= 0 && ci < 0) {
      const n = v.length - di - 1;
      if (n < 1 || n > 2) dotDecimalOnly = false;
    }
    if (ci >= 0 && di >= 0) return di > ci ? { decimal: ".", thousands: "," } : { decimal: ",", thousands: "." };
  }
  if (comma && !dot) return { decimal: ",", thousands: "" };
  if (dot && !comma) return dotDecimalOnly ? { decimal: ".", thousands: "" } : { decimal: ",", thousands: "." };
  return { decimal: ",", thousands: "" };
}

/** A guess of the mapping, null when the file does not read as a table of two or more columns. */
export function sniff(bytes: Uint8Array): CsvSettings | null {
  const s: CsvSettings = {
    kind: "bank",
    delimiter: ",",
    encoding: isValidUtf8(bytes) ? "utf-8" : "windows-1252",
    skipStart: 0,
    skipEnd: 0,
    hasHeader: false,
    dateColumn: -1,
    dateFormat: "DD/MM/YYYY",
    timeColumn: -1,
    decimal: ",",
    thousands: "",
    descriptionColumns: [],
    amountMode: "signed",
    amountColumn: -1,
    invert: false,
    inColumn: -1,
    outColumn: -1,
    idColumn: -1,
    balanceColumn: -1,
  };
  const text = decodeCsv(bytes, s.encoding);
  let best: Row[] | null = null;
  let bestModal = 0;
  let bestScore = 0;
  for (const d of DELIMITERS) {
    const all = readRows(text, d);
    const rows = all.slice(0, 40);
    if (rows.length < 2) continue;
    const count = new Map<number, number>();
    for (const r of rows) count.set(r.cells.length, (count.get(r.cells.length) ?? 0) + 1);
    let modal = 0;
    let n = 0;
    for (const [c, k] of count) if (k > n || (k === n && c > modal)) [modal, n] = [c, k];
    const frac = n / rows.length;
    if (modal < 2 || frac < 0.6) continue;
    if (frac + modal / 100 > bestScore) [best, bestModal, bestScore, s.delimiter] = [all, modal, frac + modal / 100, d];
  }
  if (!best) return null;
  let rows: Row[] = best;
  while (rows.length > 0 && rows[0].cells.length !== bestModal) [rows, s.skipStart] = [rows.slice(1), s.skipStart + 1];
  s.hasHeader = rows[0].cells.every((c) => c.trim() === "" || !(valueLike.test(c.trim()) || dateLike.test(c.trim())));
  const cols = rows[0].cells.length;
  const body = rows.slice(s.hasHeader ? 1 : 0);
  if (s.hasHeader) {
    const header = rows[0].cells.map(fold);
    const find = (role: string, taken: number[] = []) => {
      for (let i = 0; i < header.length; i++) {
        if (taken.includes(i)) continue;
        const h = header[i];
        if (
          ROLE_WORDS[role].some((w) =>
            role === "id" ? h === w || h.startsWith(`${w} `) || h.endsWith(` ${w}`) : `${h} `.includes(w),
          )
        )
          return i;
      }
      return -1;
    };
    s.dateColumn = find("date");
    s.timeColumn = find("time", [s.dateColumn]);
    s.balanceColumn = find("balance");
    s.idColumn = find("id", [s.dateColumn, s.balanceColumn]);
    const inC = find("in", [s.balanceColumn]);
    const outC = find("out", [s.balanceColumn]);
    if (inC >= 0 && outC >= 0 && inC !== outC) [s.amountMode, s.inColumn, s.outColumn] = ["split", inC, outC];
    else s.amountColumn = find("amount", [s.balanceColumn]);
    const d = find("desc", [s.dateColumn, s.idColumn, s.balanceColumn, s.amountColumn, s.inColumn, s.outColumn]);
    if (d >= 0) s.descriptionColumns = [d];
  }
  const column = (c: number) => body.map((r) => (r.cells[c] ?? "").trim()).filter((v) => v !== "");
  const dateFormatOf = (vals: string[]) =>
    vals.length === 0 ? "" : (DATE_FORMATS.find((f) => vals.every((v) => parseDateWith(f, v))) ?? "");
  if (s.dateColumn < 0)
    s.dateColumn = Array.from({ length: cols }, (_, c) => c).find((c) => dateFormatOf(column(c))) ?? -1;
  if (s.dateColumn >= 0) s.dateFormat = dateFormatOf(column(s.dateColumn)) || s.dateFormat;
  if (s.timeColumn < 0) {
    s.timeColumn =
      Array.from({ length: cols }, (_, c) => c).find(
        (c) => c !== s.dateColumn && column(c).length > 0 && column(c).every((v) => timeLike.test(v)),
      ) ?? -1;
  }
  const used = [s.dateColumn, s.timeColumn, s.idColumn, s.balanceColumn, s.inColumn, s.outColumn];
  if (s.amountMode === "signed" && s.amountColumn < 0) {
    s.amountColumn =
      Array.from({ length: cols }, (_, c) => c).find(
        (c) => !used.includes(c) && column(c).length > 0 && column(c).every((v) => valueLike.test(v)),
      ) ?? -1;
  }
  const amounts =
    s.amountMode === "signed"
      ? s.amountColumn >= 0
        ? column(s.amountColumn)
        : []
      : [...column(s.inColumn), ...column(s.outColumn)];
  Object.assign(s, numberFormatOf(amounts));
  if (s.descriptionColumns.length === 0) {
    // The text column is the one with the longest values: codes and references are short.
    const avg = (i: number) => column(i).reduce((n, v) => n + [...v].length, 0) / Math.max(column(i).length, 1);
    let best = -1;
    for (let i = 0; i < cols; i++) {
      if ([...used, s.amountColumn].includes(i)) continue;
      if (best < 0 || avg(i) > avg(best)) best = i;
    }
    if (best >= 0) s.descriptionColumns = [best];
  }
  return s;
}

/** The first problem that keeps the mapping from being applied, or null. */
export function validate(s: CsvSettings): CsvError | null {
  const bad = (field: string) => new CsvError("csv_invalid_settings", { field });
  if (s.kind !== "bank" && s.kind !== "credit_card") return bad("kind");
  if (!DELIMITERS.includes(s.delimiter)) return bad("delimiter");
  if (s.encoding !== "utf-8" && s.encoding !== "windows-1252") return bad("encoding");
  if (s.skipStart < 0 || s.skipEnd < 0) return bad("skip");
  if (s.dateColumn < 0) return bad("dateColumn");
  if (!DATE_FORMATS.includes(s.dateFormat)) return bad("dateFormat");
  if (![",", "."].includes(s.decimal) || !["", ".", ",", " "].includes(s.thousands) || s.thousands === s.decimal)
    return bad("numberFormat");
  if (s.descriptionColumns.length < 1 || s.descriptionColumns.length > 2 || s.descriptionColumns.some((c) => c < 0))
    return bad("descriptionColumns");
  if (s.amountMode === "signed") {
    if (s.amountColumn < 0) return bad("amountColumn");
  } else if (s.amountMode === "split") {
    if (s.inColumn < 0 || s.outColumn < 0 || s.inColumn === s.outColumn) return bad("inOutColumns");
  } else return bad("amountMode");
  return null;
}

/** Signed centavos from text without floats; null when it is not an amount in the mapping's format. */
export function parseCsvAmount(text: string, s: Pick<CsvSettings, "decimal" | "thousands">): number | null {
  let t = text.replace(/R\$|US\$|\$|€|£|\u00a0/g, " ").trim();
  let neg = false;
  if (t.startsWith("(") && t.endsWith(")")) [neg, t] = [true, t.slice(1, -1).trim()];
  else if (t.startsWith("-")) [neg, t] = [true, t.slice(1).trim()];
  else if (t.startsWith("+")) t = t.slice(1).trim();
  else if (t.endsWith("-")) [neg, t] = [true, t.slice(0, -1).trim()];
  if (t === "") return null;
  let digits = "";
  for (const c of t) {
    if (c >= "0" && c <= "9") digits += c;
    else if (c === s.decimal) digits += ".";
    else if (s.thousands !== "" && c === s.thousands) continue;
    else return null;
  }
  const m = /^(\d*)(?:\.(\d*))?$/.exec(digits);
  if (!m || (m[1] === "" && !m[2])) return null;
  let frac = m[2] ?? "";
  while (frac.length > 2) {
    if (!frac.endsWith("0")) return null;
    frac = frac.slice(0, -1);
  }
  const value = Number(m[1] || "0") * 100 + Number(frac.padEnd(2, "0"));
  if (!Number.isSafeInteger(value)) return null;
  return neg ? -value : value;
}

export interface CsvLine extends StatementLine {
  line: number;
  time: string;
  balance: number | null;
}

export interface CsvStatement {
  kind: "bank" | "credit_card";
  periodStart: string;
  periodEnd: string;
  balance: number | null;
  balanceDate: string;
  lines: CsvLine[];
}

/** Reads every line with the mapping; throws a CsvError naming the first line that cannot be read. */
export function parseCsv(bytes: Uint8Array, s: CsvSettings): CsvStatement {
  const problem = validate(s);
  if (problem) throw problem;
  const table = readTable(bytes, s);
  const need = Math.max(
    s.dateColumn,
    s.timeColumn,
    s.amountMode === "signed" ? s.amountColumn : -1,
    s.inColumn,
    s.outColumn,
    s.idColumn,
    s.balanceColumn,
    ...s.descriptionColumns,
  );
  const lines: CsvLine[] = [];
  for (const row of table.rows) {
    const cell = (i: number) => (row.cells[i] ?? "").trim();
    if (row.cells.length <= need) throw new CsvError("csv_invalid_line", { line: row.line });
    const date = parseDateWith(s.dateFormat, cell(s.dateColumn));
    if (!date) throw new CsvError("csv_invalid_date", { line: row.line, value: cell(s.dateColumn) });
    let time = "";
    if (s.timeColumn >= 0 && cell(s.timeColumn)) {
      const t = /^([01]?\d|2[0-3]):([0-5]\d)(?::[0-5]\d)?$/.exec(cell(s.timeColumn));
      if (!t) throw new CsvError("csv_invalid_time", { line: row.line, value: cell(s.timeColumn) });
      time = `${t[1].padStart(2, "0")}:${t[2]}`;
    }
    let amount: number;
    if (s.amountMode === "signed") {
      const v = parseCsvAmount(cell(s.amountColumn), s);
      if (v === null)
        throw new CsvError("csv_invalid_amount", { line: row.line, field: "amount", value: cell(s.amountColumn) });
      amount = v;
    } else {
      const [inText, outText] = [cell(s.inColumn), cell(s.outColumn)];
      const inV = inText ? parseCsvAmount(inText, s) : 0;
      const outV = outText ? parseCsvAmount(outText, s) : 0;
      if (inV === null) throw new CsvError("csv_invalid_amount", { line: row.line, field: "in", value: inText });
      if (outV === null) throw new CsvError("csv_invalid_amount", { line: row.line, field: "out", value: outText });
      if (!inText && !outText) throw new CsvError("csv_invalid_amount", { line: row.line, field: "in", value: "" });
      if (inV !== 0 && outV !== 0)
        throw new CsvError("csv_invalid_amount", { line: row.line, field: "in_out", value: `${inText} / ${outText}` });
      amount = Math.abs(inV) - Math.abs(outV);
    }
    if (s.invert) amount = -amount;
    const description = s.descriptionColumns
      .map((c) => (row.cells[c] ?? "").trim().replace(/\s+/g, " "))
      .filter((t) => t !== "")
      .join(" - ");
    let balance: number | null = null;
    if (s.balanceColumn >= 0 && cell(s.balanceColumn)) {
      balance = parseCsvAmount(cell(s.balanceColumn), s);
      if (balance === null) throw new CsvError("csv_invalid_balance", { line: row.line, value: cell(s.balanceColumn) });
    }
    lines.push({
      line: row.line,
      date,
      time,
      amount,
      description,
      externalId: s.idColumn >= 0 ? cell(s.idColumn) : "",
      balance,
    });
  }
  if (lines.length === 0) throw new CsvError("import_no_lines");
  const dates = lines.map((l) => l.date).sort();
  let balance: number | null = null;
  let balanceDate = "";
  if (s.balanceColumn >= 0) {
    const asc = lines.every((l, i) => i === 0 || l.date >= lines[i - 1].date);
    const desc = lines.every((l, i) => i === 0 || l.date <= lines[i - 1].date);
    const last = asc ? lines[lines.length - 1] : desc ? lines[0] : null;
    if (last) [balance, balanceDate] = [last.balance, last.date];
  }
  return {
    kind: s.kind === "credit_card" ? "credit_card" : "bank",
    periodStart: dates[0],
    periodEnd: dates[dates.length - 1],
    balance,
    balanceDate,
    lines,
  };
}
