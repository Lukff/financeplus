// The file arrives as base64 (matching Go []byte) and is re-parsed on every call.

import { discountMerchant, parseInstallmentMarker, sameMerchant } from "../lib/installments";
import {
  chosenLinks,
  daysBetween,
  POSSIBLE_DUPLICATE_DAYS,
  transferMatcher,
  type TransferSide,
  storedTransferProposer,
  type TransferProposal,
} from "./importTransfers";
import { cleanDescription, matchKey, resolveAlias } from "./payeeCleaning";
import type { createPayeeBackend } from "./payees";
import type { createRuleBackend, RuleResult } from "./rules";
import { createSuggester, type HistoryEntry, type Suggestion } from "./suggestions";
import type { Statement as RawStatement, StatementLine } from "./importTypes";

type Statement = RawStatement<CardInvoice>;

/** A rejected call as Wails delivers it: an Error whose `cause` is the {code, params} payload. */
function fail(code: string, params?: Record<string, unknown>): never {
  throw Object.assign(new Error(code), { name: "RuntimeError", cause: { code, params } });
}

const ok = <T>(value: T): Promise<T> => Promise.resolve(structuredClone(value));

const OFX = { source: "ofx", sourceName: "OFX" };
const MERCADO_PAGO = { source: "mercadopago", sourceName: "Mercado Pago" };
const MERCADO_PAGO_CARD = { source: "mercadopago-card", sourceName: "Mercado Pago" };

interface CardInvoice {
  closingDate: string;
  nextClosingDate: string;
  dueDate: string;
  total: number;
  previousTotal: number;
  paymentsAndCredits: number;
  purchases: number;
  fees: number;
  interest: number;
  lateFees: number;
  limitTotal: number | null;
  limitUsed: number | null;
  limitAvailable: number | null;
  cards: { last4: string; total: number | null; lineCount: number }[];
  summaryOnlyCharges: { kind: "fees" | "interest" | "late_fees"; amount: number }[];
}

// ---------- reading ----------

function decode(bytes: Uint8Array): string {
  let start = 0;
  if (bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf) start = 3;
  const body = bytes.subarray(start);
  try {
    return new TextDecoder("utf-8", { fatal: true }).decode(body);
  } catch {
    return new TextDecoder("windows-1252").decode(body);
  }
}

function toBytes(data: string | null): Uint8Array {
  const binary = atob(data ?? "");
  return Uint8Array.from(binary, (c) => c.charCodeAt(0));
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

const MP_SUMMARY = "INITIAL_BALANCE;CREDITS;DEBITS;FINAL_BALANCE";
const MP_MOVEMENTS = "RELEASE_DATE;TRANSACTION_TYPE;REFERENCE_ID;TRANSACTION_NET_AMOUNT;PARTIAL_BALANCE";

/** The Mercado Pago amount: decimal comma, optional dot thousands, optional sign (centavos). */
function mpAmount(line: number, field: string, value: string): number {
  const m = /^([+-]?)(\d{1,3}(?:\.\d{3})+|\d+)(?:,(\d{1,2}))?$/.exec(value.trim());
  if (!m || m[2].replace(/\./g, "").length > 15) fail("mercadopago_invalid_amount", { line, field, value });
  const centavos = Number(m![2].replace(/\./g, "")) * 100 + Number((m![3] ?? "").padEnd(2, "0") || 0);
  return m![1] === "-" ? -centavos : centavos;
}

function mpIntegrity(check: string, line: number, expected: number, found: number): never {
  return fail("mercadopago_integrity", { check, line, expected, found });
}

function parseMercadoPago(text: string): Statement {
  const rows = text
    .replace(/^\uFEFF/, "")
    .split("\n")
    .map((r) => r.replace(/\r+$/, ""));
  const row = (i: number) => rows[i] ?? "";
  if (row(0).trim() !== MP_SUMMARY) fail("mercadopago_invalid_header", { line: 1 });
  const summary = row(1).split(";");
  if (summary.length !== 4) fail("mercadopago_invalid_line", { line: 2 });
  const [initial, credits, debits, final] = ["INITIAL_BALANCE", "CREDITS", "DEBITS", "FINAL_BALANCE"].map((f, i) =>
    mpAmount(2, f, summary[i]),
  );
  if (row(2).trim() !== "") fail("mercadopago_invalid_line", { line: 3 });
  if (row(3).trim() !== MP_MOVEMENTS) fail("mercadopago_invalid_header", { line: 4 });

  const lines: StatementLine[] = [];
  let total = 0;
  let balance = initial;
  for (let i = 4; i < rows.length; i++) {
    if (rows[i].trim() === "") continue;
    const lineNo = i + 1;
    const f = rows[i].split(";");
    if (f.length < 5) fail("mercadopago_invalid_line", { line: lineNo });
    const n = f.length;
    const dm = /^(\d{2})-(\d{2})-(\d{4})$/.exec(f[0].trim());
    const iso = dm ? `${dm[3]}-${dm[2]}-${dm[1]}` : "";
    const d = new Date(`${iso}T00:00:00Z`);
    if (!dm || Number.isNaN(d.getTime()) || d.toISOString().slice(0, 10) !== iso)
      fail("mercadopago_invalid_date", { line: lineNo, value: f[0] });
    const amount = mpAmount(lineNo, "TRANSACTION_NET_AMOUNT", f[n - 2]);
    const partial = mpAmount(lineNo, "PARTIAL_BALANCE", f[n - 1]);
    if (partial !== balance + amount) mpIntegrity("balance_chain", lineNo, balance + amount, partial);
    balance = partial;
    total += amount;
    lines.push({ date: iso, amount, description: f.slice(1, n - 3).join(";"), externalId: f[n - 3].trim() });
  }
  if (initial + total !== final) mpIntegrity("initial_final", 2, final, initial + total);
  if (credits + debits !== total) mpIntegrity("credits_debits", 2, total, credits + debits);
  if (lines.length === 0) fail("import_no_lines");
  const dates = lines.map((l) => l.date).sort();
  return {
    ...MERCADO_PAGO,
    kind: "bank",
    currency: "BRL",
    periodStart: dates[0],
    periodEnd: dates[dates.length - 1],
    balance: final,
    balanceDate: lines[lines.length - 1].date,
    externalAccountId: "",
    lines,
  };
}

/**
 * Recognises the synthetic card invoice fixture by its content stream text (no PDF parser in
 * browser), enforcing file-level errors and the summary-vs-lines total integrity check.
 */
const CARD_FIXTURE_TOTAL = 182750;

function parseMercadoPagoCard(bytes: Uint8Array): Statement {
  // Octal escapes of PDF strings (a backslash and 347 is "ç") are decoded; the fixture is written in WinAnsi.
  const text = new TextDecoder("windows-1252")
    .decode(bytes)
    .replace(/\\([0-7]{3})/g, (_, o: string) => String.fromCharCode(parseInt(o, 8)));
  if (text.includes("/Encrypt")) fail("mercadopago_card_unreadable", { reason: "encrypted" });
  if (!text.includes("%%EOF")) fail("mercadopago_card_unreadable", { reason: "corrupt" });
  if (!text.includes("BT")) fail("mercadopago_card_no_text");
  if (!text.includes("Resumo da fatura") || !text.includes("Movimentações na fatura"))
    fail("mercadopago_card_layout", { missing: "markers" });
  const printed = /Total R\$ (\d{1,3}(?:\.\d{3})*,\d{2})/.exec(text.slice(text.indexOf("Resumo da fatura")));
  if (!printed) fail("mercadopago_card_layout", { missing: "total" });
  const total = Number(printed![1].replace(/\./g, "").replace(",", ""));
  if (total !== CARD_FIXTURE_TOTAL)
    fail("mercadopago_card_integrity", { check: "summary", expected: total, found: CARD_FIXTURE_TOTAL });

  const move = (date: string, amount: number, description: string): StatementLine => ({
    date,
    amount,
    description,
    externalId: "",
  });
  return {
    ...MERCADO_PAGO_CARD,
    kind: "credit_card",
    currency: "BRL",
    periodStart: "2026-02-28",
    periodEnd: "2026-03-27",
    balance: -CARD_FIXTURE_TOTAL,
    balanceDate: "2026-03-27",
    externalAccountId: "4821",
    lines: [
      move("2026-03-15", 65000, "Pagamento da fatura de fevereiro/2026"),
      move("2026-02-28", -15230, "Mercado Exemplo Ltda"),
      move("2026-03-02", -20000, "Posto Ficticio Avenida"),
      move("2026-03-05", -8990, "Loja Teste Eletro Parcela 2 de 6"),
      move("2026-03-09", -1850, "Cafeteria Modelo"),
      move("2026-03-09", -1850, "Cafeteria Modelo"),
      move("2026-03-12", -7400, "Livraria Inventada"),
      move("2026-03-14", 7400, "Estorno Livraria Inventada"),
      move("2026-03-20", -3990, "Streaming Exemplo"),
      move("2026-03-21", -140, "IOF de compra internacional"),
      move("2026-03-03", -125000, "Assinatura Nuvem Fictícia"),
      move("2026-03-18", -6375, "Farmácia Exemplo"),
      move("2026-03-22", 1000, "Devolução Farmácia Exemplo"),
    ],
    cardInvoice: {
      closingDate: "2026-03-27",
      nextClosingDate: "2026-04-27",
      dueDate: "2026-04-06",
      total: CARD_FIXTURE_TOTAL,
      previousTotal: 65000,
      paymentsAndCredits: 73400,
      purchases: 190685,
      fees: 140,
      interest: 325,
      lateFees: 0,
      limitTotal: 500000,
      limitUsed: 182750,
      limitAvailable: 317250,
      cards: [
        { last4: "4821", total: 52050, lineCount: 9 },
        { last4: "7305", total: 130375, lineCount: 3 },
      ],
      summaryOnlyCharges: [{ kind: "interest", amount: 325 }],
    },
  };
}

/** Parses supported OFX 1.x SGML, Mercado Pago CSV, or card invoice PDF; rejects unknown formats. */
function parseStatement(data: string | null): Statement {
  const bytes = toBytes(data);
  if (String.fromCharCode(...bytes.subarray(0, 5)) === "%PDF-") return parseMercadoPagoCard(bytes);
  const text = decode(bytes);
  if (
    text
      .replace(/^\uFEFF/, "")
      .trimStart()
      .startsWith(MP_SUMMARY)
  )
    return parseMercadoPago(text);
  if (!/^\s*(OFXHEADER:|<\?xml|<\?OFX|<OFX>)/i.test(text) || !/<OFX>/i.test(text)) fail("import_unknown_format");

  const st: Statement = {
    ...OFX,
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

// ---------- pipeline ----------

type Status = "new" | "duplicate" | "possible_duplicate" | "transfer_pair";
type Action = "create" | "skip" | "link";

const allowed: Record<Status, Action[]> = {
  new: ["create", "skip"],
  duplicate: ["skip"],
  possible_duplicate: ["skip", "create"],
  transfer_pair: ["create", "link", "skip"],
};

interface PlannedLine {
  index: number;
  date: string;
  time: string;
  amount: number;
  mainAmount: number | null;
  rateDate: string;
  description: string;
  externalId: string;
  status: Status;
  defaultAction: string;
  allowedActions: Action[];
  matchTransactionId: number;
  matchAccountId: number;
  transferSides: TransferSide[];
  fingerprint: string;
  payee: PayeeProposal;
  rules: RuleProposal;
  suggestion: Suggestion;
  transfer: TransferProposal | null;
  cleanedName: string;
  forecast: ForecastProposal | null;
  installmentOffer: { no: number; count: number; base: string } | null;
  discount: { plans: { planId: number; description: string; payee: string; count: number }[] } | null;
}

interface ForecastCandidate {
  transactionId: number;
  date: string;
  description: string;
  payee: string;
  amount: number | null;
  estimated: boolean;
  scheduleId: number;
  installmentNo: number;
  installmentCount: number;
}

interface ForecastProposal {
  best: ForecastCandidate;
  alternatives: ForecastCandidate[];
  confidence: "high" | "low";
  anticipated: boolean;
}

interface RuleProposal {
  tagIds: number[];
  tagRuleIds: number[];
  rules: { id: number; name: string }[];
}

interface PayeeProposal {
  source: "" | "rule" | "alias" | "existing" | "new";
  payeeId: number;
  name: string;
  aliasId: number;
  ruleId: number;
  ruleName: string;
  aliasPattern: string;
  maskedDocument: string;
  bank: string;
}

interface BalanceCheck {
  date: string;
  statementBalance: number;
  ledgerBalance: number;
  difference: number;
}

interface StoredLine {
  batchId: number;
  accountId: number;
  lineNo: number;
  date: string;
  amount: number;
  description: string;
  externalId: string;
  fingerprint: string;
  outcome: "created" | "duplicate" | "skipped";
  transactionId: number;
  /** The payee the import gave the transaction (0 when none); the undo does not count it as an edit. */
  assignedPayeeId: number;
  assignedTagIds: number[];
  /** Counterpart chosen in review (0 = none), turning the line into a transfer. */
  assignedCounterpartId: number;
  suggestion?: Pick<Suggestion, "tagId" | "source" | "confidence">;
  /** Original split account before transfer link (restored on undo). */
  link?: LinkRecord;
}

/** Schedule forecast an imported line could replace (mock omits installment forecast matching). */
export interface HostForecast {
  id: number;
  date: string;
  description: string;
  payeeId: number;
  payeeName: string;
  /** Raw amount on the account (debit positive); null when undefined. */
  amount: number | null;
  /** +1 when the account is the debit side, -1 when credit. */
  expectedSign: number;
  estimated: boolean;
  scheduleId: number;
}

interface StoredBatch {
  id: number;
  source: string;
  sourceName: string;
  accountId: number;
  fileSha256: string;
  fileName: string;
  createdAt: string;
  periodStart: string;
  periodEnd: string;
  created: number;
  duplicate: number;
  skipped: number;
  /** Empty while the batch is active. */
  undoneAt: string;
  /** Replaced forecasts by transaction id; invoking restores the forecast. */
  promotions?: Map<number, () => void>;
  createdPlans?: number[];
}

export interface LinkRecord {
  splitId: number;
  previousAccountId: number;
  previousTagIds: number[];
  previousPayeeId: number;
}

export interface HostTransaction {
  date: string;
  time: string;
  description: string;
  notes: string;
  payeeId: number;
  importBatchId: number;
  /** Plan id and installment number (0 for the plan's discount). */
  planId: number;
  planNo: number;
  splits: { id: number; accountId: number; accountType: string; raw: number; reconciled: boolean; tagIds: number[] }[];
}

interface LedgerImports {
  batches: StoredBatch[];
  lines: StoredLine[];
  /** "source|external id" -> account id. */
  remembered: Map<string, number>;
}

export interface ImportHost {
  payees: Pick<ReturnType<typeof createPayeeBackend>, "book" | "resolve" | "remember" | "onMerge">;
  rules: Pick<ReturnType<typeof createRuleBackend>, "evaluate" | "match" | "ruleName">;
  account(
    id: number,
  ): { id: number; type: string; subtype: string; placeholder: boolean; closed: boolean; hidden: boolean } | undefined;
  /** Raw balance (debits positive) over transactions dated <= `date`. */
  balanceOn(accountId: number, date: string): number;
  /** Account id, date, and raw net amount for entries touching the account. */
  entriesOf(accountId: number): { id: number; date: string; amount: number }[];
  /** The real account on the other side when the transaction can become a transfer to `accountId`, else 0. */
  transferSide(txId: number, accountId: number, amount: number): number;
  /** Posts against Income/Expenses, or `counterpartId` (transfer: no payee/tags); returns id. */
  post(
    batchId: number,
    accountId: number,
    line: {
      date: string;
      amount: number;
      description: string;
      payeeId: number;
      tagIds: number[];
      counterpartId?: number;
    },
  ): number;
  /** Moves the Income/Expenses split to `accountId` (transfer) and clears the payee; returns how it was. */
  link(batchId: number, txId: number, accountId: number, amount: number): LinkRecord;
  transaction(txId: number): HostTransaction | undefined;
  /** Deletes a transaction while leaving its tags and payee in the ledger. */
  remove(txId: number): void;
  /** Restores a linked split to its previous account and tags, and the payee while there is none. */
  unlink(txId: number, link: LinkRecord): void;
  rootId(type: "income" | "expense"): number;
  accountName(id: number): string;
  checkTags(tagIds: number[]): void;
  /** Tagged Income/Expenses splits, oldest first. */
  history(): HistoryEntry[];
  forecasts(accountId: number): HostForecast[];
  cardPlans(
    cardId: number,
  ): { id: number; description: string; payeeName: string; count: number; billedOn: string[] }[];
  startPlan(txId: number): number;
  postDiscount(
    batchId: number,
    planId: number,
    line: { date: string; time: string; amount: number; description: string },
  ): { id: number; payeeId: number; tagIds: number[] };
  planRemovable(planId: number, deleted: Set<number>): boolean;
  dropPlan(planId: number): boolean;
  /** Promotes a forecast into a real tx for an imported line; returns an undo callback. */
  promote(
    batchId: number,
    accountId: number,
    txId: number,
    line: { date: string; amount: number; description: string; payeeId: number; tagIds: number[] },
  ): () => void;
}

const hash = async (bytes: Uint8Array): Promise<string> => {
  const digest = await crypto.subtle.digest("SHA-256", bytes as BufferSource);
  return [...new Uint8Array(digest)].map((b) => b.toString(16).padStart(2, "0")).join("");
};

const normalize = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/\s+/g, " ").trim();

interface PayeeDecision {
  index: number;
  payeeId: number;
  payeeName: string;
  remember: boolean;
}

const foldName = (s: string) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().replace(/\s+/g, " ").trim();

interface ReqBase {
  data: string | null;
  fileName: string;
  accountId: number;
  confirmKind: boolean;
}

export function createImportBackend(ledgerId: () => string | null, host: ImportHost) {
  const stores = new Map<string, LedgerImports>();
  let batchSeq = 1;
  // Merging payees makes the lines that assigned or removed the old one say the surviving one.
  host.payees.onMerge((from, into) => {
    for (const s of stores.values())
      for (const l of s.lines) {
        if (l.assignedPayeeId === from) l.assignedPayeeId = into;
        if (l.link?.previousPayeeId === from) l.link.previousPayeeId = into;
      }
  });

  function store(): LedgerImports {
    const id = ledgerId();
    if (!id) fail("no_ledger_open");
    let s = stores.get(id);
    if (!s) stores.set(id, (s = { batches: [], lines: [], remembered: new Map() }));
    return s;
  }

  function checkTarget(st: Statement, req: ReqBase): boolean {
    const a = host.account(req.accountId);
    if (!a) fail("import_account_not_found", { account_id: req.accountId });
    if (a!.type !== "asset" && a!.type !== "liability")
      fail("import_account_not_real", { account_id: a!.id, type: a!.type });
    if (a!.placeholder) fail("import_account_placeholder", { account_id: a!.id });
    if (a!.closed) fail("import_account_closed", { account_id: a!.id });
    const matches =
      st.kind === "bank"
        ? a!.type === "asset" && (a!.subtype === "bank" || a!.subtype === "savings")
        : a!.type === "liability" && a!.subtype === "credit_card";
    if (matches) return false;
    if (!req.confirmKind) {
      fail("import_account_kind_mismatch", {
        account_id: a!.id,
        statement_kind: st.kind,
        account_type: a!.type,
        account_subtype: a!.subtype,
      });
    }
    return true;
  }

  function classify(accountId: number, st: Statement): PlannedLine[] {
    const { lines: stored } = store();
    const active = new Set(
      store()
        .batches.filter((b) => !b.undoneAt)
        .map((b) => b.id),
    );
    const created = stored.filter((l) => l.accountId === accountId && l.outcome === "created" && active.has(l.batchId));
    const seenFp = new Map<string, number>();
    const out: PlannedLine[] = st.lines.map((l, index) => {
      const key = `${l.date}|${l.amount}|${normalize(l.description)}`;
      const occ = seenFp.get(key) ?? 0;
      seenFp.set(key, occ + 1);
      return {
        index,
        date: l.date,
        time: "",
        amount: l.amount,
        mainAmount: null as number | null,
        rateDate: "",
        description: l.description,
        externalId: l.externalId,
        status: "new",
        defaultAction: "",
        allowedActions: [],
        matchTransactionId: 0,
        matchAccountId: 0,
        transferSides: [],
        fingerprint: `${accountId}|${key}|${occ}`,
        payee: {
          source: "",
          payeeId: 0,
          name: "",
          aliasId: 0,
          ruleId: 0,
          ruleName: "",
          aliasPattern: "",
          maskedDocument: "",
          bank: "",
        },
        rules: { tagIds: [], tagRuleIds: [], rules: [] },
        suggestion: { tagId: 0, source: "", confidence: "", ruleId: 0, ruleName: "", support: 0, total: 0 },
        transfer: null,
        cleanedName: "",
        forecast: null,
        installmentOffer: null,
        discount: null,
      };
    });

    // Exact duplicates: (FITID, date, amount) counted by occurrence, or the fingerprint without a FITID.
    const seenFit = new Map<string, number>();
    for (const l of out) {
      if (l.externalId) {
        const k = `${l.externalId}|${l.date}|${l.amount}`;
        const occ = seenFit.get(k) ?? 0;
        seenFit.set(k, occ + 1);
        const prev = created.filter((c) => c.externalId === l.externalId && c.date === l.date && c.amount === l.amount);
        if (occ < prev.length) [l.status, l.matchTransactionId] = ["duplicate", prev[occ].transactionId];
      } else {
        const prev = created.find((c) => c.fingerprint === l.fingerprint);
        if (prev) [l.status, l.matchTransactionId] = ["duplicate", prev.transactionId];
      }
    }

    // Transfer pairs with a common FITID come first, whatever the dates and descriptions.
    const elsewhere = stored.filter(
      (c) => c.accountId !== accountId && c.outcome === "created" && active.has(c.batchId) && c.transactionId !== 0,
    );
    const transfers = transferMatcher(out, elsewhere, accountId, host);
    transfers.pairBySharedId();

    // Possible duplicates of manual entries: same amount, date within three days. They come before
    // the pairs by date, whose default would create a second record of such an entry.
    const importedHere = new Set(created.map((c) => c.transactionId));
    const manual = host.entriesOf(accountId).filter((e) => !importedHere.has(e.id));
    for (const l of out) {
      if (l.status !== "new") continue;
      let best = 0;
      let bestDiff = POSSIBLE_DUPLICATE_DAYS + 1;
      for (const e of manual) {
        if (e.amount !== l.amount || transfers.claimed.has(e.id)) continue;
        const diff = daysBetween(l.date, e.date);
        if (diff <= POSSIBLE_DUPLICATE_DAYS && (diff < bestDiff || (diff === bestDiff && e.id < best)))
          [best, bestDiff] = [e.id, diff];
      }
      if (best) {
        transfers.claimed.add(best);
        [l.status, l.matchTransactionId] = ["possible_duplicate", best];
      }
    }

    transfers.pairByDateAndOffer();

    const book = host.payees.book();
    const cat = categorizer();
    for (const l of out) {
      l.allowedActions = [...allowed[l.status]];
      if (l.transferSides.length > 0 && !l.allowedActions.includes("link")) l.allowedActions.push("link");
      l.defaultAction = l.status === "duplicate" ? "" : allowed[l.status][0];
      l.payee = propose(book, l.description);
      l.cleanedName = cleanDescription(l.description).name;
      const res = cat.evaluate(accountId, l.description, l.amount, l.payee.payeeId);
      l.rules = ruleProposal(res);
      const rulePayee = res.payeeId ? book.payees.find((p) => p.id === res.payeeId) : undefined;
      if (rulePayee) {
        l.payee = {
          ...l.payee,
          source: "rule",
          payeeId: rulePayee.id,
          name: rulePayee.name,
          aliasId: 0,
          ruleId: res.payeeRuleId,
          ruleName: host.rules.ruleName(res.payeeRuleId),
        };
      }
      l.suggestion = cat.suggest(res, l.description, l.payee.payeeId);
    }
    return out;
  }

  /** The rules and the history as importers.Plan loads them (bookkeeping.LoadCategorizer). */
  function categorizer() {
    // The history is compared by cleaned names, like the lines (categorize.SuggestionText).
    const text = (description: string) => cleanDescription(description).name || description;
    const suggester = createSuggester(host.history().map((h) => ({ ...h, description: text(h.description) })));
    return {
      evaluate: (accountId: number, description: string, amount: number, payeeId: number) => {
        const cleaned = cleanDescription(description).name;
        return host.rules.evaluate({ description, texts: cleaned ? [cleaned] : [], payeeId, amount, accountId });
      },
      suggest: (res: RuleResult, description: string, payeeId: number): Suggestion => {
        const s = suggester.suggest(res, { description: text(description), payeeId });
        return { ...s, ruleName: s.ruleId ? host.rules.ruleName(s.ruleId) : "" };
      },
    };
  }

  /** importers.transferProposer over the lines stored for the account. */
  function proposer(accountId: number) {
    const s = store();
    const active = new Set(s.batches.filter((b) => !b.undoneAt).map((b) => b.id));
    const created = s.lines.filter(
      (l) => l.accountId === accountId && l.outcome === "created" && active.has(l.batchId),
    );
    return storedTransferProposer(created, accountId, host);
  }

  function proposeTransfers(accountId: number, lines: PlannedLine[]) {
    const propose = proposer(accountId);
    for (const l of lines)
      l.transfer = l.status === "new" && !l.forecast ? propose(l.description, l.amount, l.payee.payeeId) : null;
  }

  function ruleProposal(res: RuleResult): RuleProposal {
    return {
      tagIds: [...res.tagIds],
      tagRuleIds: [...res.tagRuleIds],
      rules: res.ruleIds.map((id) => ({ id, name: host.rules.ruleName(id) })),
    };
  }

  /** The payee proposed for a raw description: an alias first, else the cleaned name (existing or new), else none. */
  function propose(book: ReturnType<ImportHost["payees"]["book"]>, description: string): PayeeProposal {
    const cleaned = cleanDescription(description);
    const nameKey = cleaned.name ? matchKey(cleaned.name) : "";
    const out: PayeeProposal = {
      source: "",
      payeeId: 0,
      name: "",
      aliasId: 0,
      ruleId: 0,
      ruleName: "",
      aliasPattern: nameKey,
      maskedDocument: cleaned.maskedDocument,
      bank: cleaned.bank,
    };
    const alias = resolveAlias(book.aliases, matchKey(description), nameKey);
    const aliased = alias && book.payees.find((p) => p.id === alias.payeeId);
    if (alias && aliased)
      return { ...out, source: "alias", payeeId: aliased.id, name: aliased.name, aliasId: alias.id };
    if (!cleaned.name) return out;
    const same = book.payees.find((p) => foldName(p.name) === foldName(cleaned.name));
    if (same) return { ...out, source: "existing", payeeId: same.id, name: same.name };
    return { ...out, source: "new", name: cleaned.name };
  }

  function counts(lines: PlannedLine[]) {
    const n = (s: Status) => lines.filter((l) => l.status === s).length;
    return {
      new: n("new"),
      duplicate: n("duplicate"),
      possibleDuplicate: n("possible_duplicate"),
      transferPair: n("transfer_pair"),
    };
  }

  function statementInfo(st: Statement) {
    return {
      source: st.source,
      sourceName: st.sourceName,
      accountKind: st.kind,
      currency: st.currency,
      periodStart: st.periodStart,
      periodEnd: st.periodEnd,
      balance: st.balance,
      balanceDate: st.balanceDate,
      externalAccountId: st.externalAccountId,
      lineCount: st.lines.length,
      cardInvoice: st.cardInvoice ?? null,
    };
  }

  const period = (st: Statement) => {
    const dates = st.lines.map((l) => l.date).sort();
    return { start: st.periodStart || dates[0] || "", end: st.periodEnd || dates[dates.length - 1] || "" };
  };

  function balanceOf(
    st: Statement,
    accountId: number,
    date: string,
    projected: PlannedLine[] | null,
  ): BalanceCheck | null {
    if (st.balance === null) return null;
    let ledger = host.balanceOn(accountId, date);
    if (projected) {
      for (const l of projected)
        if ((l.defaultAction === "create" || l.defaultAction === "link") && l.date <= date) ledger += l.amount;
    }
    return { date, statementBalance: st.balance, ledgerBalance: ledger, difference: st.balance - ledger };
  }

  const FORECAST_WINDOW_DAYS = 7;
  const FORECAST_TOLERANCE_PCT = 10;
  const dayGap = (a: string, b: string) => Math.abs(Math.round((Date.parse(a) - Date.parse(b)) / 86_400_000));
  const shiftIso = (d: string, n: number) => new Date(Date.parse(d) + n * 86_400_000).toISOString().slice(0, 10);

  const candidateDto = (c: HostForecast): ForecastCandidate => ({
    transactionId: c.id,
    date: c.date,
    description: c.description,
    payee: c.payeeName,
    amount: c.amount === null ? null : Math.abs(c.amount),
    estimated: c.estimated,
    scheduleId: c.scheduleId,
    installmentNo: 0,
    installmentCount: 0,
  });

  /** Port of importers.matchForecasts for the schedule forecasts: nothing is merged, only proposed. */
  function matchForecasts(accountId: number, lines: PlannedLine[]) {
    const cands = host.forecasts(accountId);
    const claimed = new Set<number>();
    for (const l of lines) {
      l.forecast = null;
      if (l.status !== "new" && l.status !== "possible_duplicate") continue;
      if (l.status === "possible_duplicate") continue; // only a marker-backed installment overrides it, which the mock does not model
      const sign = l.amount < 0 ? -1 : 1;
      const fits: { c: HostForecast; score: number; gap: number; high: boolean }[] = [];
      for (const c of cands) {
        if (c.expectedSign !== sign) continue;
        const gap = dayGap(l.date, c.date);
        if (gap > FORECAST_WINDOW_DAYS) continue;
        let score = 0;
        if (c.amount === null) {
          // not defined yet: any amount fits
        } else if (Math.abs(c.amount) === Math.abs(l.amount)) score += 2;
        else if (
          c.estimated &&
          Math.abs(Math.abs(c.amount) - Math.abs(l.amount)) * 100 <= Math.abs(c.amount) * FORECAST_TOLERANCE_PCT
        )
          score += 1;
        else continue;
        const payeeOk = l.payee.payeeId !== 0 && l.payee.payeeId === c.payeeId;
        if (payeeOk) score += 2;
        if (gap <= 2) score += 1;
        fits.push({ c, score, gap, high: payeeOk });
      }
      fits.sort((a, b) => b.score - a.score || a.gap - b.gap || a.c.id - b.c.id);
      const best = fits.find((f) => !claimed.has(f.c.id));
      if (!best) continue;
      claimed.add(best.c.id);
      const alternatives = fits.filter((f) => f !== best && !claimed.has(f.c.id) && f.score === best.score).slice(0, 4);
      l.forecast = {
        best: candidateDto(best.c),
        alternatives: alternatives.map((f) => candidateDto(f.c)),
        confidence: best.high && alternatives.length === 0 ? "high" : "low",
        anticipated: false,
      };
    }
    return cands;
  }

  /** Ledger evidence only; mock does not match installment forecasts. */
  function offerInstallments(accountId: number, lines: PlannedLine[]) {
    const out = lines;
    for (const l of out) [l.installmentOffer, l.discount] = [null, null];
    if (host.account(accountId)?.subtype !== "credit_card") return;
    const plans = host.cardPlans(accountId);
    for (const l of out) {
      if (l.status !== "new") continue;
      if (l.amount < 0 && !l.forecast) {
        const m = parseInstallmentMarker(l.description);
        if (m) l.installmentOffer = { no: m.no, count: m.count, base: m.base };
        continue;
      }
      const merchant = discountMerchant(l.description);
      if (merchant === null || l.amount <= 0) continue;
      const fit = plans.filter((p) => sameMerchant(merchant, p.description) && p.billedOn.includes(l.date));
      if (fit.length)
        l.discount = {
          plans: fit.map((p) => ({ planId: p.id, description: p.description, payee: p.payeeName, count: p.count })),
        };
    }
  }

  /** The proposed forecasts of a plan (best and alternatives), by transaction id. */
  const proposedIds = (l: {
    forecast?: { best: { transactionId: number }; alternatives: { transactionId: number }[] } | null;
  }) =>
    new Set(l.forecast ? [l.forecast.best.transactionId, ...l.forecast.alternatives.map((a) => a.transactionId)] : []);

  function plan(req: ReqBase, st: Statement, sha: string) {
    const mismatch = checkTarget(st, req);
    if (st.lines.length === 0) fail("import_no_lines");
    if (st.currency && st.currency !== "BRL")
      fail("import_unsupported_currency", { currency: st.currency, expected: "BRL" });
    const lines = classify(req.accountId, st);
    const cands = matchForecasts(req.accountId, lines);
    offerInstallments(req.accountId, lines);
    proposeTransfers(req.accountId, lines);
    const { start, end } = period(st);
    const proposed = new Set(lines.flatMap((l) => [...proposedIds(l as never)]));
    const overdueLimit = shiftIso(end, -FORECAST_WINDOW_DAYS);
    const overdueForecasts = cands.filter((c) => c.date < overdueLimit && !proposed.has(c.id)).map(candidateDto);
    const sameFile = store()
      .batches.filter((b) => b.accountId === req.accountId && b.fileSha256 === sha && !b.undoneAt)
      .pop();
    return {
      fileName: req.fileName,
      fileSha256: sha,
      accountId: req.accountId,
      accountCurrency: st.currency || "BRL",
      mainCurrency: "BRL",
      statement: statementInfo(st),
      kindMismatch: mismatch,
      periodStart: start,
      periodEnd: end,
      lines: lines.map(({ fingerprint: _fp, ...l }) => l),
      _lines: lines,
      counts: counts(lines),
      overdueForecasts,
      balance: balanceOf(st, req.accountId, st.balanceDate || end, lines),
      sameFileBatchId: sameFile?.id ?? 0,
    };
  }

  const ImportService = {
    // Ordered by ID.
    Sources: async () =>
      ok([
        { id: "mercadopago", name: "Mercado Pago", extensions: ["csv"], accountKinds: ["bank"] },
        { id: "mercadopago-card", name: "Mercado Pago", extensions: ["pdf"], accountKinds: ["credit_card"] },
        { id: "ofx", name: "OFX", extensions: ["ofx", "qfx"], accountKinds: ["bank", "credit_card"] },
      ]),

    Read: async (data: string | null, fileName: string) => {
      const st = parseStatement(data);
      const sha = await hash(toBytes(data));
      const remembered = st.externalAccountId
        ? (store().remembered.get(`${st.source}|${st.externalAccountId}`) ?? 0)
        : 0;
      const a = remembered ? host.account(remembered) : undefined;
      return structuredClone({
        fileName,
        fileSha256: sha,
        statement: statementInfo(st),
        suggestedAccountId: a && !a.closed && !a.placeholder ? remembered : 0,
      });
    },

    Plan: async (req: ReqBase) => {
      const st = parseStatement(req.data);
      const { _lines, ...out } = plan(req, st, await hash(toBytes(req.data)));
      return ok(out);
    },

    Commit: async (
      req: ReqBase & {
        decisions: { index: number; action: string }[] | null;
        payees?: PayeeDecision[] | null;
        tags?: { index: number; tagIds: number[] | null }[] | null;
        counterparts?: { index: number; accountId: number }[] | null;
        forecasts?: { index: number; transactionId: number }[] | null;
        newPlans?: number[] | null;
        discounts?: { index: number; planId: number }[] | null;
        links?: { index: number; transactionId: number }[] | null;
      },
    ) => {
      const st = parseStatement(req.data);
      const sha = await hash(toBytes(req.data));
      const planned = plan(req, st, sha)._lines;
      const actions = planned.map((l) => l.defaultAction as Action);
      const decisions = [...(req.decisions ?? [])].sort((a, b) => a.index - b.index);
      for (const d of decisions) {
        const line = planned[d.index];
        if (!line) fail("import_invalid_decision", { line: d.index + 1, status: "", action: d.action });
        if (!line.allowedActions.includes(d.action as Action)) {
          fail("import_invalid_decision", { line: d.index + 1, status: line.status, action: d.action });
        }
        actions[d.index] = d.action as Action;
      }
      const choices = new Map<number, PayeeDecision>();
      for (const c of req.payees ?? []) {
        if (c.index < 0 || c.index >= planned.length)
          fail("import_invalid_decision", { line: c.index + 1, status: "", action: "payee" });
        choices.set(c.index, c);
      }
      const cat = categorizer();
      const tagChoices = new Map<number, number[]>();
      for (const c of req.tags ?? []) {
        if (c.index < 0 || c.index >= planned.length)
          fail("import_invalid_decision", { line: c.index + 1, status: "", action: "tags" });
        const ids = [...new Set(c.tagIds ?? [])];
        host.checkTags(ids);
        tagChoices.set(c.index, ids);
      }
      const counterparts = new Map<number, number>();
      for (const c of req.counterparts ?? []) {
        if (c.index < 0 || c.index >= planned.length)
          fail("import_invalid_decision", { line: c.index + 1, status: "", action: "counterpart" });
        if (c.accountId) counterparts.set(c.index, c.accountId);
      }
      const forecastChoices = new Map<number, number>();
      const usedForecasts = new Set<number>();
      for (const c of req.forecasts ?? []) {
        if (c.index < 0 || c.index >= planned.length)
          fail("import_invalid_decision", { line: c.index + 1, status: "", action: "forecast" });
        if (usedForecasts.has(c.transactionId))
          fail("import_forecast_not_a_match", { line: c.index + 1, transaction_id: c.transactionId });
        usedForecasts.add(c.transactionId);
        forecastChoices.set(c.index, c.transactionId);
      }
      const newPlans = new Set<number>();
      for (const i of req.newPlans ?? []) {
        if (i < 0 || i >= planned.length) fail("import_invalid_decision", { line: i + 1, status: "", action: "plan" });
        newPlans.add(i);
      }
      const discountChoices = new Map<number, number>();
      for (const c of req.discounts ?? []) {
        if (c.index < 0 || c.index >= planned.length)
          fail("import_invalid_decision", { line: c.index + 1, status: "", action: "discount" });
        discountChoices.set(c.index, c.planId);
      }
      // Chosen plans and discounts must be offered for the line (checked for the lines that are created, before writing).
      type Offered = { installmentOffer?: unknown; discount?: { plans: { planId: number }[] } | null };
      planned.forEach((l, i) => {
        if (l.status === "duplicate" || actions[i] !== "create") return;
        if (newPlans.has(i) && !(l as unknown as Offered).installmentOffer)
          fail("import_plan_not_offered", { line: i + 1 });
        const pid = discountChoices.get(i);
        if (pid && !((l as unknown as Offered).discount?.plans ?? []).some((p) => p.planId === pid))
          fail("import_discount_not_a_match", { line: i + 1, plan_id: pid });
      });
      // Like bookkeeping.CheckCounterpart and the pipeline: only lines that are created are checked, all before writing.
      planned.forEach((l, i) => {
        const cp = counterparts.get(i);
        if (!cp || l.status === "duplicate" || actions[i] !== "create") return;
        const line = i + 1;
        const choice = choices.get(i);
        if ((choice && (choice.payeeId || choice.payeeName.trim())) || (tagChoices.get(i) ?? []).length > 0) {
          fail("import_counterpart_with_payee_or_tags", { line, account_id: cp });
        }
        if (cp === req.accountId) fail("import_counterpart_same_account", { line, account_id: cp });
        const a = host.account(cp);
        if (!a) fail("import_counterpart_not_found", { line, account_id: cp });
        if (a!.type !== "asset" && a!.type !== "liability")
          fail("import_counterpart_not_real", { line, account_id: cp, type: a!.type });
        if (a!.placeholder) fail("import_counterpart_placeholder", { line, account_id: cp });
        if (a!.closed) fail("import_counterpart_closed", { line, account_id: cp });
      });

      const linkChoices = new Map<number, number>();
      for (const c of req.links ?? []) {
        if (c.index < 0 || c.index >= planned.length)
          fail("import_invalid_decision", { line: c.index + 1, status: "", action: "link" });
        linkChoices.set(c.index, c.transactionId);
      }
      const linkTargets = chosenLinks(planned, actions, linkChoices, fail);

      const s = store();
      const { start, end } = period(st);
      const batch: StoredBatch = {
        id: batchSeq++,
        source: st.source,
        sourceName: st.sourceName,
        accountId: req.accountId,
        fileSha256: sha,
        fileName: req.fileName,
        createdAt: new Date().toISOString().replace(/\.\d{3}Z$/, "Z"),
        periodStart: start,
        periodEnd: end,
        created: 0,
        duplicate: 0,
        skipped: 0,
        undoneAt: "",
      };
      s.batches.push(batch);
      const result = {
        batchId: batch.id,
        created: 0,
        linked: 0,
        duplicate: 0,
        skipped: 0,
        transactionIds: [] as number[],
      };
      planned.forEach((l, i) => {
        const row: StoredLine = {
          batchId: batch.id,
          accountId: req.accountId,
          lineNo: i + 1,
          date: l.date,
          amount: l.amount,
          description: l.description,
          externalId: l.externalId,
          fingerprint: l.fingerprint,
          outcome: "skipped",
          transactionId: 0,
          assignedPayeeId: 0,
          assignedTagIds: [],
          assignedCounterpartId: 0,
        };
        if (l.status === "duplicate") {
          result.duplicate++;
          [row.outcome, row.transactionId] = ["duplicate", l.matchTransactionId];
        } else if (actions[i] === "skip") {
          result.skipped++;
          if (l.status === "possible_duplicate") row.transactionId = l.matchTransactionId;
        } else if (actions[i] === "link") {
          const target = linkTargets.get(i)!;
          row.link = host.link(batch.id, target, req.accountId, l.amount);
          result.linked++;
          [row.outcome, row.transactionId] = ["created", target];
        } else if (discountChoices.has(i)) {
          // A credit that is the discount of an installment plan, one of those proposed for the line.
          const pid = discountChoices.get(i)!;
          const d = host.postDiscount(batch.id, pid, {
            date: l.date,
            time: "",
            amount: l.amount,
            description: l.description,
          });
          row.assignedPayeeId = d.payeeId;
          row.assignedTagIds = d.tagIds;
          result.created++;
          result.transactionIds.push(d.id);
          [row.outcome, row.transactionId] = ["created", d.id];
        } else if (forecastChoices.has(i)) {
          // The line replaces a forecast: the forecast becomes the real transaction.
          const fid = forecastChoices.get(i)!;
          if (!proposedIds(l as never).has(fid))
            fail("import_forecast_not_a_match", { line: i + 1, transaction_id: fid });
          const choice = choices.get(i);
          const payeeId = choice
            ? (host.payees.resolve({ payeeId: choice.payeeId || null, payeeName: choice.payeeName }) ?? 0)
            : 0;
          if (payeeId && choice!.remember && l.payee.aliasPattern)
            host.payees.remember(batch.id, l.payee.aliasPattern, payeeId);
          row.assignedPayeeId = payeeId;
          row.assignedTagIds = tagChoices.get(i) ?? [];
          const undo = host.promote(batch.id, req.accountId, fid, {
            date: l.date,
            amount: l.amount,
            description: l.description,
            payeeId,
            tagIds: row.assignedTagIds,
          });
          (batch.promotions ??= new Map()).set(fid, undo);
          result.created++;
          result.transactionIds.push(fid);
          [row.outcome, row.transactionId] = ["created", fid];
        } else if (counterparts.has(i)) {
          // A transfer between the user's own accounts: no payee, no tags, no suggestion.
          row.assignedCounterpartId = counterparts.get(i)!;
          const id = host.post(batch.id, req.accountId, {
            date: l.date,
            amount: l.amount,
            description: l.description,
            payeeId: 0,
            tagIds: [],
            counterpartId: row.assignedCounterpartId,
          });
          result.created++;
          result.transactionIds.push(id);
          [row.outcome, row.transactionId] = ["created", id];
        } else {
          const choice = choices.get(i);
          const payeeId = choice
            ? (host.payees.resolve({ payeeId: choice.payeeId || null, payeeName: choice.payeeName }) ?? 0)
            : 0;
          if (payeeId && choice!.remember && l.payee.aliasPattern)
            host.payees.remember(batch.id, l.payee.aliasPattern, payeeId);
          row.assignedPayeeId = payeeId;
          row.assignedTagIds = tagChoices.get(i) ?? [];
          // Recorded for the payee the line really gets (the review may have changed it).
          const s = cat.suggest(cat.evaluate(req.accountId, l.description, l.amount, payeeId), l.description, payeeId);
          row.suggestion = { tagId: s.tagId, source: s.source, confidence: s.confidence };
          const id = host.post(batch.id, req.accountId, {
            date: l.date,
            amount: l.amount,
            description: l.description,
            payeeId,
            tagIds: row.assignedTagIds,
          });
          if (newPlans.has(i)) {
            (batch.createdPlans ??= []).push(host.startPlan(id));
          }
          result.created++;
          result.transactionIds.push(id);
          [row.outcome, row.transactionId] = ["created", id];
        }
        s.lines.push(row);
      });
      [batch.created, batch.duplicate, batch.skipped] = [result.created, result.duplicate, result.skipped];
      if (st.externalAccountId) s.remembered.set(`${st.source}|${st.externalAccountId}`, req.accountId);
      const balanceDate = st.balanceDate || period(st).end;
      return ok({ ...result, balance: balanceOf(st, req.accountId, balanceDate, null) });
    },

    SuggestLine: (req: { accountId: number; description: string; amount: number; payeeId: number }) => {
      store();
      const cat = categorizer();
      const res = cat.evaluate(req.accountId, req.description, req.amount, req.payeeId);
      return ok({ rules: ruleProposal(res), suggestion: cat.suggest(res, req.description, req.payeeId) });
    },

    SuggestLines: (req: {
      accountId: number;
      lines: { index: number; description: string; amount: number; payeeId: number }[];
    }) => {
      store();
      const cat = categorizer();
      const book = host.payees.book();
      const propose = proposer(req.accountId);
      return ok(
        (req.lines ?? []).map((l) => {
          const res = cat.evaluate(req.accountId, l.description, l.amount, l.payeeId);
          const rulePayee = res.payeeId ? book.payees.find((p) => p.id === res.payeeId) : undefined;
          const payee = rulePayee
            ? {
                source: "rule",
                payeeId: rulePayee.id,
                name: rulePayee.name,
                aliasId: 0,
                ruleId: res.payeeRuleId,
                ruleName: host.rules.ruleName(res.payeeRuleId),
                aliasPattern: "",
                maskedDocument: "",
                bank: "",
              }
            : {
                source: "",
                payeeId: 0,
                name: "",
                aliasId: 0,
                ruleId: 0,
                ruleName: "",
                aliasPattern: "",
                maskedDocument: "",
                bank: "",
              };
          return {
            index: l.index,
            rules: ruleProposal(res),
            suggestion: cat.suggest(res, l.description, l.payeeId),
            payee,
            transfer: propose(l.description, l.amount, l.payeeId),
          };
        }),
      );
    },

    History: () => ok([...store().batches].reverse().map(summary)),

    Batch: (id: number) => {
      const b = batch(id);
      const lines = store()
        .lines.filter((l) => l.batchId === id)
        .map((l) => ({
          lineNo: l.lineNo,
          date: l.date,
          time: "",
          amount: l.amount,
          description: l.description,
          outcome: l.outcome,
          transactionId: l.transactionId,
          linked:
            !!l.link ||
            (l.outcome === "created" &&
              l.transactionId !== 0 &&
              host.transaction(l.transactionId)?.importBatchId !== id),
        }));
      return ok({ batch: summary(b), lines });
    },

    UndoPreview: (id: number) => {
      const p = planUndo(id);
      const demote = p.created.filter((x) => p.batch.promotions?.has(x)).length;
      const deleted = new Set(p.created);
      const plansRemoved = (p.batch.createdPlans ?? []).filter((pid) => host.planRemovable(pid, deleted)).length;
      return ok({
        batchId: id,
        delete: p.created.length - demote,
        demote,
        plansRemoved,
        unlink: p.revert.length,
        reconciled: p.reconciled,
        edited: p.edited,
        retagged: p.retagged,
        transferred: p.transferred,
        linkChanged: p.linkChanged,
        laterBatchIds: p.later,
        blocked: p.reconciled > 0 || p.later.length > 0,
        needsConfirmation: needsConfirmation(p),
      });
    },

    Undo: (req: { batchId: number; confirm: boolean }) => {
      const p = planUndo(req.batchId);
      if (p.later.length) fail("import_undo_linked_later", { batch_id: p.later[0], count: p.later.length });
      if (p.reconciled) fail("import_undo_reconciled", { count: p.reconciled });
      if (needsConfirmation(p) && !req.confirm) {
        fail("import_undo_needs_confirmation", {
          edited: p.edited,
          retagged: p.retagged,
          transferred: p.transferred,
          link_changed: p.linkChanged,
        });
      }
      // Real backend snapshots to disk via VACUUM INTO; the mock has no files.
      let demoted = 0;
      for (const id of p.created) {
        const undo = p.batch.promotions?.get(id);
        if (undo) {
          undo();
          demoted++;
        } else host.remove(id);
      }
      let plansRemoved = 0;
      for (const pid of p.batch.createdPlans ?? []) if (host.dropPlan(pid)) plansRemoved++;
      const s = store();
      for (const r of p.revert) host.unlink(r.txId, r.link);
      // The batch's lines drop their links; others pointing to a deleted transaction too (ON DELETE SET NULL).
      for (const l of s.lines) {
        if (l.batchId === req.batchId || (l.transactionId && !host.transaction(l.transactionId))) l.transactionId = 0;
      }
      p.batch.undoneAt = new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
      return ok({
        deleted: p.created.length - demoted,
        demoted,
        plansRemoved,
        unlinked: p.revert.length,
        leftAsIs: p.linkChanged,
      });
    },
  };

  function batch(id: number): StoredBatch {
    return store().batches.find((b) => b.id === id) ?? fail("import_batch_not_found", { batch_id: id });
  }

  function summary(b: StoredBatch) {
    return {
      id: b.id,
      createdAt: b.createdAt,
      source: b.source,
      sourceName: b.sourceName,
      fileName: b.fileName,
      accountId: b.accountId,
      accountName: host.accountName(b.accountId),
      periodStart: b.periodStart,
      periodEnd: b.periodEnd,
      created: b.created,
      linked: store().lines.filter((l) => l.batchId === b.id && l.link).length,
      duplicate: b.duplicate,
      skipped: b.skipped,
      undone: !!b.undoneAt,
      undoneAt: b.undoneAt,
    };
  }

  type UndoPlan = ReturnType<typeof planUndo>;
  const needsConfirmation = (p: UndoPlan) => p.edited + p.retagged + p.transferred + p.linkChanged > 0;

  function planUndo(id: number) {
    const b = batch(id);
    if (b.undoneAt) fail("import_batch_already_undone", { batch_id: id });
    const s = store();
    const active = new Set(s.batches.filter((x) => !x.undoneAt).map((x) => x.id));
    const lines = s.lines.filter((l) => l.batchId === id);
    const created = lines
      .filter(
        (l) => l.outcome === "created" && l.transactionId && host.transaction(l.transactionId)?.importBatchId === id,
      )
      .map((l) => l.transactionId);
    const later = [
      ...new Set(
        s.lines
          .filter(
            (l) =>
              l.batchId !== id && active.has(l.batchId) && l.outcome === "created" && created.includes(l.transactionId),
          )
          .map((l) => l.batchId),
      ),
    ].sort((x, y) => x - y);
    const p = {
      batch: b,
      created,
      later,
      reconciled: 0,
      edited: 0,
      retagged: 0,
      transferred: 0,
      linkChanged: 0,
      revert: [] as { txId: number; link: LinkRecord }[],
    };
    for (const l of lines) {
      if (l.outcome !== "created" || !l.transactionId) continue;
      const t = host.transaction(l.transactionId);
      if (!t) continue;
      if (t.importBatchId === id) {
        const real = (x: { accountType: string }) => x.accountType === "asset" || x.accountType === "liability";
        // The other account the import itself chose is not a later transfer.
        const cp = l.assignedCounterpartId;
        if (t.splits.some((x) => x.reconciled)) p.reconciled++;
        if (t.splits.some((x) => x.accountId !== b.accountId && real(x) && x.accountId !== cp)) p.transferred++;
        const tagsNow = [...new Set(t.splits.flatMap((x) => x.tagIds))].sort((x, y) => x - y);
        const given = [...l.assignedTagIds].sort((x, y) => x - y);
        if (tagsNow.length !== given.length || tagsNow.some((x, i) => x !== given[i])) p.retagged++;
        const root = host.rootId(l.amount > 0 ? "income" : "expense");
        // A discount recorded for a plan has the plan's own Expenses account, not the root.
        const own = t.planId !== 0 && t.planNo === 0;
        const edited =
          t.date !== l.date ||
          t.time !== "" ||
          t.description !== l.description ||
          t.payeeId !== l.assignedPayeeId ||
          t.notes !== "" ||
          t.splits.length !== 2 ||
          t.splits.some((x) =>
            x.accountId === b.accountId
              ? x.raw !== l.amount
              : cp && x.accountId === cp
                ? x.raw !== -l.amount
                : !real(x) && (cp !== 0 || (!own && x.accountId !== root)),
          );
        if (edited) p.edited++;
        continue;
      }
      // A transfer link: put the moved split back unless it changed since.
      const moved = t.splits.find(
        (x) => x.accountId === b.accountId && x.raw === l.amount && (!l.link || x.id === l.link.splitId),
      );
      if (!moved || t.splits.length !== 2) {
        p.linkChanged++;
        continue;
      }
      if (moved.reconciled) {
        p.reconciled++;
        continue;
      }
      const back = l.link?.previousAccountId || host.rootId(l.amount < 0 ? "income" : "expense");
      p.revert.push({
        txId: l.transactionId,
        link: {
          splitId: moved.id,
          previousAccountId: back,
          previousTagIds: l.link?.previousTagIds ?? [],
          previousPayeeId: l.link?.previousPayeeId ?? 0,
        },
      });
    }
    return p;
  }

  /** The suggestion the import recorded for the line that created the transaction (import_lines.suggested_tag_id), if any. */
  function recorded(txId: number): Pick<Suggestion, "tagId" | "source" | "confidence"> | undefined {
    if (!ledgerId()) return undefined;
    return store().lines.find(
      (l) => l.outcome === "created" && l.transactionId === txId && l.suggestion && l.suggestion.tagId > 0,
    )?.suggestion;
  }

  /** The rules and the history run over an existing transaction, as the to-review list does for the ones without a recorded suggestion. */
  function suggestFor(line: { accountId: number; description: string; amount: number; payeeId: number }): Suggestion {
    const cat = categorizer();
    return cat.suggest(
      cat.evaluate(line.accountId, line.description, line.amount, line.payeeId),
      line.description,
      line.payeeId,
    );
  }

  return { ImportService, recorded, suggestFor };
}
