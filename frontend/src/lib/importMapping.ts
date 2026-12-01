import type { ImportCSVPreview, ImportCSVProblem, ImportCSVSettings } from "$bindings";
import { errorMessage } from "./errors";
import { m } from "./paraglide/messages";

/** The date formats the mapping offers, in the order of the Go core (`csvmap.DateFormats`). */
export const DATE_FORMATS = [
  "DD/MM/YYYY",
  "DD-MM-YYYY",
  "DD.MM.YYYY",
  "DD/MM/YY",
  "YYYY-MM-DD",
  "YYYY/MM/DD",
  "MM/DD/YYYY",
];

export const DELIMITERS: { value: string; label: () => string }[] = [
  { value: ",", label: () => m.impmap_delim_comma() },
  { value: ";", label: () => m.impmap_delim_semicolon() },
  { value: "\t", label: () => m.impmap_delim_tab() },
  { value: "|", label: () => m.impmap_delim_pipe() },
];

/** The description columns of a mapping: the first, and the second when one is chosen (-1 is none). */
export function withDescriptions(s: ImportCSVSettings, first: number, second: number): ImportCSVSettings {
  const columns = [first, second].filter((c) => c >= 0);
  return { ...s, descriptionColumns: columns };
}

/** One option per column of the file, named by its header when the first row is one. */
export function columnOptions(
  preview: Pick<ImportCSVPreview, "columns" | "header"> | null,
  hasHeader: boolean,
): { value: number; label: string }[] {
  const count = preview?.columns ?? 0;
  return Array.from({ length: count }, (_, i) => {
    const name = hasHeader ? (preview?.header?.[i] ?? "").trim() : "";
    return {
      value: i,
      label: name ? m.impmap_column_named({ n: String(i + 1), name }) : m.impmap_column({ n: String(i + 1) }),
    };
  });
}

/** The header cells of the raw preview: the file's own, or "Coluna N" when it has none. */
export function previewHead(
  preview: Pick<ImportCSVPreview, "columns" | "header"> | null,
  hasHeader: boolean,
): string[] {
  const count = preview?.columns ?? 0;
  return Array.from({ length: count }, (_, i) => {
    const name = hasHeader ? (preview?.header?.[i] ?? "").trim() : "";
    return name || m.impmap_column({ n: String(i + 1) });
  });
}

const FIELD_TEXT: Record<string, () => string> = {
  dateColumn: () => m.impmap_field_date(),
  dateFormat: () => m.impmap_field_date_format(),
  descriptionColumns: () => m.impmap_field_description(),
  amountColumn: () => m.impmap_field_amount(),
  inOutColumns: () => m.impmap_field_in_out(),
  numberFormat: () => m.impmap_field_number_format(),
};

/** Why the mapping cannot be applied yet, in words: a missing choice, or the first line that cannot be read. */
export function mappingProblemText(problem: ImportCSVProblem): string {
  if (problem.code === "csv_invalid_settings") {
    const field = String(problem.params?.field ?? "");
    const text = FIELD_TEXT[field];
    return text ? m.impmap_missing({ field: text() }) : errorMessage(problem);
  }
  return errorMessage(problem);
}
