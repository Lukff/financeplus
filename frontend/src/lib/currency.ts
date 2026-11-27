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
