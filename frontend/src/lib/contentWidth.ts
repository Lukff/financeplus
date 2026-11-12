export type ContentWidth = "centered" | "full";

export const CONTENT_WIDTHS: readonly ContentWidth[] = ["centered", "full"];

/** Anything that is not a known width (missing, corrupted storage) falls back to the centered column. */
export function parseContentWidth(value: unknown): ContentWidth {
  return CONTENT_WIDTHS.includes(value as ContentWidth) ? (value as ContentWidth) : "centered";
}

export const toggleContentWidth = (width: ContentWidth): ContentWidth => (width === "full" ? "centered" : "full");
