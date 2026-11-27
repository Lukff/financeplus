import { getLocale } from "./paraglide/runtime";

export const UI_CURRENCIES = ["BRL", "USD"] as const;

export const ALLOWED_FOREIGN_KINDS = new Set(["checking", "savings", "cash", "investment", "receivable", "loan"]);

const DECIMALS: Record<string, number> = {
  JPY: 0,
  CLP: 0,
  KRW: 0,
  BHD: 3,
  KWD: 3,
  OMR: 3,
};

const SYMBOLS: Record<string, string> = {
  BRL: "R$",
  USD: "$",
  EUR: "€",
  GBP: "£",
  JPY: "¥",
};

export function currencyDecimals(code: string): number {
  return DECIMALS[code] ?? 2;
}

export function currencySymbol(code: string): string {
  return SYMBOLS[code] ?? code;
}

let activeCurrency = "BRL";

export function getActiveCurrency(): string {
  return activeCurrency;
}

export function setActiveCurrency(code: string): void {
  activeCurrency = code || "BRL";
}

/** Converts qtyMinor using rational rate num/den with half-away-from-zero rounding. */
export function convertByRate(qtyMinor: number, num: number, den: number): number {
  if (qtyMinor === 0 || num <= 0 || den <= 0) return 0;
  const sign = qtyMinor < 0 ? -1n : 1n;
  const q = BigInt(Math.abs(Math.trunc(qtyMinor)));
  const n = BigInt(Math.trunc(num));
  const d = BigInt(Math.trunc(den));
  return Number(sign * ((q * n + d / 2n) / d));
}

/** Formats the implied exchange rate as e.g. "1 USD = R$ 5,50". */
export function formatImpliedRate(
  mainMinor: number,
  foreignMinor: number,
  mainCur: string,
  foreignCur: string,
): string {
  if (mainMinor <= 0 || foreignMinor <= 0) return "";
  const rate = mainMinor / 10 ** currencyDecimals(mainCur) / (foreignMinor / 10 ** currencyDecimals(foreignCur));
  const locale = getLocale() === "en" ? "en" : "pt-BR";
  const formatted = new Intl.NumberFormat(locale, { minimumFractionDigits: 2, maximumFractionDigits: 4 }).format(rate);
  return `1 ${foreignCur} = ${currencySymbol(mainCur)} ${formatted}`;
}

/** Computes main-currency Amount and leg quantities for EntryInput/RegisterService.Update. */
export function resolveEntrySubmitAmounts(p: {
  kind: "expense" | "income" | "transfer";
  amountKnown: boolean;
  value: number;
  mainAmount: number | null;
  fromCur: string;
  toCur: string;
  mainCur: string;
  isForeign: boolean;
  isCrossTransfer: boolean;
  isSameForeignTransfer: boolean;
}): { amount: number; fromQuantity: number; toQuantity: number } {
  if (!p.amountKnown) return { amount: 0, fromQuantity: 0, toQuantity: 0 };
  const amount = p.isCrossTransfer
    ? p.fromCur === p.mainCur
      ? p.value
      : (p.mainAmount ?? 0)
    : p.isForeign
      ? (p.mainAmount ?? 0)
      : p.value;
  const fromQuantity =
    (p.isCrossTransfer && p.fromCur !== p.mainCur) || (p.isForeign && p.kind !== "income") ? p.value : 0;
  const toQuantity =
    p.isCrossTransfer && p.toCur !== p.mainCur
      ? (p.mainAmount ?? 0)
      : p.isForeign && (p.kind === "income" || p.isSameForeignTransfer)
        ? p.value
        : 0;
  return { amount, fromQuantity, toQuantity };
}

/** Formats the implied rate for QuickEntryDialog (handles both single-foreign and cross-currency transfers). */
export function resolveEntryImpliedRate(
  amount: number | null,
  mainAmount: number | null,
  fromCur: string,
  toCur: string,
  mainCur: string,
  entryCurrency: string,
  isForeign: boolean,
  isCrossTransfer: boolean,
  isTwoForeignTransfer: boolean,
): string {
  if (!amount || !mainAmount) return "";
  if (isCrossTransfer && !isTwoForeignTransfer) {
    const foreignCur = fromCur === mainCur ? toCur : fromCur;
    const mainVal = fromCur === mainCur ? amount : mainAmount;
    const foreignVal = fromCur === mainCur ? mainAmount : amount;
    return formatImpliedRate(mainVal, foreignVal, mainCur, foreignCur);
  }
  if (isForeign) return formatImpliedRate(mainAmount, amount, mainCur, entryCurrency);
  return "";
}
