// A port of the Go rules that turn a raw statement description into a payee proposal:
// description cleaning (internal/importers/cleaning.go), the alias match key
// (bookkeeping.MatchKey) and the deterministic alias resolution (internal/importers/payees.go).
// Only the mock bindings use it; the real app gets the proposals from Go.

export interface Cleaned {
  kind: string;
  name: string;
  maskedDocument: string;
  bank: string;
}

interface Rule {
  kind: string;
  pattern: RegExp;
  noPayee: boolean;
}

const DOC = "[\\d.\\-/•*]+";
const rule = (kind: string, pattern: string, noPayee = false): Rule => ({ kind, pattern: new RegExp(`^${pattern}$`, "i"), noPayee });

const rules: Rule[] = [
  rule("pix_out", `Transfer[êe]ncia enviada pelo Pix - (?<name>.+?) - (?<doc>${DOC}) - (?<bank>.+?)(?: Ag[êe]ncia:.*)?`),
  rule("pix_in", `Transfer[êe]ncia recebida pelo Pix - (?<name>.+?) - (?<doc>${DOC}) - (?<bank>.+?)(?: Ag[êe]ncia:.*)?`),
  rule("pix_out", "Transfer[êe]ncia enviada pelo Pix - (?<name>.+)"),
  rule("pix_in", "Transfer[êe]ncia recebida pelo Pix - (?<name>.+)"),
  rule("refund", "(?:Estorno|Devolu[çc][ãa]o) (?:de )?Pix (?:enviado|recebido) (?<name>.+)"),
  rule("pix_out", "Pix enviado (?<name>.+)"),
  rule("pix_in", "Pix recebido (?<name>.+)"),
  rule("yield", "Rendimentos", true),
  rule("debit_purchase", "Compra no d[ée]bito - (?<name>.+)"),
  rule("boleto", "Pagamento de boleto efetuado - (?<name>.+)"),
  rule("iof_refund", "IOF de volta de (?<name>.+)"),
  rule("iof", 'IOF de "(?<name>.+)"'),
  rule("refund", 'Estorno de "(?<name>.+?)"(?: \\(.*\\))?'),
  rule("internal", "(?:Cr[ée]dito em conta|Resgate RDB|Aplica[çc][ãa]o RDB|Pagamento de fatura|Pagamento recebido)", true),
  rule("internal", "Pagamento d[ae] fatura.*", true),
  // Mercado Pago card invoice (PDF): refunds name the merchant after the word; a bare IOF line and the
  // card's own charges name no merchant.
  rule("refund", "(?:Estorno|Devolu[çc][ãa]o|Reembolso) (?:de |da |do )?(?<name>.+)"),
  rule("iof", "IOF(?: .*)?", true),
  rule("charge", "(?:Juros|Multa|Encargos?|Tarifa|Anuidade)(?: .*)?", true),
];

const INSTALLMENT = /\s*-\s*parcela\s+\d+\s*\/\s*\d+\s*$/i;
// The suffix removed from a payee name: also " Parcela X de Y" of the card invoice (the alias match key keeps INSTALLMENT).
const NAME_INSTALLMENT = /\s*(?:-\s*parcela\s+\d+\s*\/\s*\d+|-?\s*parcela\s+\d+\s+de\s+\d+)\s*$/i;
const SMALL_WORDS = new Set(["da", "das", "de", "do", "dos", "e"]);
const MAX_NAME = 120;

const collapse = (s: string) => s.trim().split(/\s+/).filter(Boolean).join(" ");

/** The comparison form of a description or pattern: collapsed, lowercase, without an installment suffix. */
export function matchKey(s: string): string {
  return collapse(s).toLowerCase().replace(INSTALLMENT, "").trim();
}

function titleCase(s: string): string {
  let first = true;
  return s.replace(/\p{L}+/gu, (word) => {
    const lower = word.toLowerCase();
    const keep = !first && SMALL_WORDS.has(lower);
    first = false;
    return keep ? lower : lower.charAt(0).toUpperCase() + lower.slice(1);
  });
}

function presentName(raw: string): string {
  let s = collapse(raw).replace(NAME_INSTALLMENT, "").trim();
  if (s && s === s.toUpperCase() && s !== s.toLowerCase()) s = titleCase(s);
  const chars = [...s];
  return chars.length > MAX_NAME ? chars.slice(0, MAX_NAME).join("").trim() : s;
}

export function cleanDescription(raw: string): Cleaned {
  const text = collapse(raw);
  for (const r of rules) {
    const m = r.pattern.exec(text);
    if (!m) continue;
    if (r.noPayee) return { kind: r.kind, name: "", maskedDocument: "", bank: "" };
    const doc = (m.groups?.doc ?? "").trim();
    return {
      kind: r.kind,
      name: presentName(m.groups?.name ?? ""),
      maskedDocument: /[•*]/.test(doc) ? doc : "",
      bank: (m.groups?.bank ?? "").trim(),
    };
  }
  return { kind: "merchant", name: presentName(text), maskedDocument: "", bank: "" };
}

export interface MockAlias {
  id: number;
  pattern: string;
  matchType: "equals" | "starts_with" | "contains";
  payeeId: number;
  createdFromBatchId: number;
}

const RANK = { equals: 3, starts_with: 2, contains: 1 } as const;

function aliasMatches(a: MockAlias, key: string): boolean {
  if (a.matchType === "equals") return key === a.pattern;
  if (a.matchType === "starts_with") return key.startsWith(a.pattern);
  return key.includes(a.pattern);
}

/** Most specific match type first, then the longer pattern, then the older alias. */
export function resolveAlias(aliases: readonly MockAlias[], ...keys: string[]): MockAlias | undefined {
  const matched = aliases.filter((a) => keys.some((k) => k !== "" && aliasMatches(a, k)));
  matched.sort((a, b) => RANK[b.matchType] - RANK[a.matchType] || b.pattern.length - a.pattern.length || a.id - b.id);
  return matched[0];
}
