// The OFX 1.x SGML reader of the mock build: the same tags and refusals as internal/importers/ofx.

import type { Statement, StatementLine } from "./importTypes";

function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

function parseDate(tag: string, line: number, value: string): string {
  const match = /^(\d{4})(\d{2})(\d{2})/.exec(value);
  const iso = match ? `${match[1]}-${match[2]}-${match[3]}` : "";
  const d = new Date(`${iso}T00:00:00Z`);
  if (!match || Number.isNaN(d.getTime()) || d.toISOString().slice(0, 10) !== iso)
    fail("ofx_invalid_date", { tag, line, value });
  return iso;
}

function parseAmount(tag: string, line: number, value: string): number {
  const match = /^([+-]?)(\d+)(?:[.,](\d{1,2}))?$/.exec(value.trim());
  if (!match) fail("ofx_invalid_amount", { tag, line, value });
  const centavos = Number(match![2]) * 100 + Number((match![3] ?? "").padEnd(2, "0") || 0);
  return match![1] === "-" ? -centavos : centavos;
}

/** Reads an OFX file already known to be one. */
export function parseOfx(text: string): Statement<never> {
  const st: Statement<never> = {
    source: "ofx",
    sourceName: "OFX",
    kind: "bank",
    currency: "",
    periodStart: "",
    periodEnd: "",
    balance: null,
    balanceDate: "",
    externalAccountId: "",
    lines: [],
  };
  let statements = 0;
  let current: (Partial<StatementLine> & { open: boolean }) | null = null;
  let ledgerBal = false;
  const rows = text.split(/\r\n|\r|\n/);
  rows.forEach((row, i) => {
    const lineNo = i + 1;
    for (const m of row.matchAll(/<(\/?)([A-Za-z0-9.]+)>([^<]*)/g)) {
      const closing = m[1] === "/";
      const tag = m[2].toUpperCase();
      const value = m[3].trim();
      if (tag === "STMTRS" || tag === "CCSTMTRS") {
        if (!closing && ++statements > 1) fail("ofx_multiple_statements", { tag, line: lineNo });
        if (!closing) st.kind = tag === "CCSTMTRS" ? "credit_card" : "bank";
      } else if (tag === "STMTTRN") {
        if (closing) {
          if (current) {
            st.lines.push({
              date: current.date ?? "",
              amount: current.amount ?? 0,
              description: current.description ?? "",
              externalId: current.externalId ?? "",
            });
          }
          current = null;
        } else current = { open: true };
      } else if (tag === "LEDGERBAL") ledgerBal = !closing;
      else if (closing || value === "") continue;
      else if (current) {
        if (tag === "DTPOSTED") current.date = parseDate(tag, lineNo, value);
        else if (tag === "TRNAMT") current.amount = parseAmount(tag, lineNo, value);
        else if (tag === "FITID") current.externalId = value;
        else if (tag === "MEMO") current.description = value;
        else if (tag === "NAME" && !current.description) current.description = value;
      } else if (ledgerBal) {
        if (tag === "BALAMT") st.balance = parseAmount(tag, lineNo, value);
        else if (tag === "DTASOF") st.balanceDate = parseDate(tag, lineNo, value);
      } else if (tag === "CURDEF") st.currency = value;
      else if (tag === "ACCTID") st.externalAccountId = value;
      else if (tag === "DTSTART") st.periodStart = parseDate(tag, lineNo, value);
      else if (tag === "DTEND") st.periodEnd = parseDate(tag, lineNo, value);
    }
  });
  if (statements === 0) fail("ofx_no_statement");
  return st;
}
