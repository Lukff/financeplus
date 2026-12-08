export type TextSize = "small" | "medium" | "large";

export const TEXT_SIZES: readonly TextSize[] = ["small", "medium", "large"];
export const DEFAULT_TEXT_SIZE: TextSize = "medium";

/** Root font size of each step; "small" is the size of the design system's text styles. */
export const TEXT_SCALE: Record<TextSize, string> = { small: "100%", medium: "110%", large: "120%" };

export function parseTextSize(value: unknown): TextSize {
  return TEXT_SIZES.includes(value as TextSize) ? (value as TextSize) : DEFAULT_TEXT_SIZE;
}
