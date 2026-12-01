import type { ImportForecastCandidate, ImportPlanLine } from "$bindings";
import type { BadgeTone } from "./atoms";
import { formatDate, formatMoney } from "./format";
import { m } from "./paraglide/messages";

/** The status of a review line, in words. */
export function statusLabel(line: Pick<ImportPlanLine, "status">): string {
  switch (line.status) {
    case "duplicate":
      return m.imp_status_duplicate();
    case "possible_duplicate":
      return m.imp_status_possible_duplicate();
    case "transfer_pair":
      return m.imp_status_transfer_pair();
    default:
      return m.imp_status_new();
  }
}

export function badgeTone(line: Pick<ImportPlanLine, "status">): BadgeTone | undefined {
  switch (line.status) {
    case "duplicate":
      return undefined;
    case "possible_duplicate":
      return "warning";
    case "transfer_pair":
      return "info";
    default:
      return "accent";
  }
}

/** A forecast a line could replace, as the picker lists it: name, date, amount and installment. */
export function forecastLabel(c: ImportForecastCandidate, currency: string): string {
  const amount =
    c.amount === null ? m.imp_forecast_unknown_amount() : (c.estimated ? "~" : "") + formatMoney(c.amount, currency);
  const base = m.imp_forecast_label({ name: c.payee || c.description, date: formatDate(c.date), amount });
  return c.installmentNo > 0
    ? `${base} · ${m.imp_forecast_installment({ no: String(c.installmentNo), count: String(c.installmentCount) })}`
    : base;
}
