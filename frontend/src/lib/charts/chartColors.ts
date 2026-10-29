// Chart colors. Only design tokens (CSS variables), never hex values: the tokens carry the light
// and dark palettes, so a chart repaints with the theme without any JS.
//
// - Categorical: the 8 tag slots (`--tag-1` .. `--tag-8`) plus the neutral `--tag-none`.
// - Sequential: the violet ramp `--seq-1` .. `--seq-7` (low to high magnitude).
// - Diverging: orange (negative) through a neutral middle to blue (positive), `--div-*`.

/** How many categorical slots the design system defines. */
export const TAG_SLOTS = 8;
/** Steps of the sequential ramp. */
export const SEQUENTIAL_STEPS = 7;
/** Steps on each side of the diverging scale (the middle is one more color). */
export const DIVERGING_STEPS = 3;

/** Color of things that have no slot (no tag, "Others"). */
export const NEUTRAL_COLOR = "var(--tag-none)";

/** The slot (1 to 8) a position maps to, cycling when there are more than eight. */
export function slotFor(index: number): number {
  const n = Math.trunc(index);
  return ((((n - 1) % TAG_SLOTS) + TAG_SLOTS) % TAG_SLOTS) + 1;
}

/** The categorical color of a tag slot. No slot (null, undefined, 0) is the neutral color. */
export function tagColor(slot: number | null | undefined): string {
  if (slot == null || !Number.isFinite(slot) || slot < 1) return NEUTRAL_COLOR;
  return `var(--tag-${slotFor(slot)})`;
}

/** The soft background and readable ink of a slot, for legends and chips next to a chart. */
export function tagSoftColors(slot: number | null | undefined): { bg: string; ink: string } {
  if (slot == null || !Number.isFinite(slot) || slot < 1) return { bg: "var(--surface-sunken)", ink: "var(--ink-muted)" };
  const s = slotFor(slot);
  return { bg: `var(--tag-${s}-bg)`, ink: `var(--tag-${s}-ink)` };
}

/** Colors for `count` series, one slot each in order (cycling past eight). */
export function seriesColors(count: number): string[] {
  return Array.from({ length: Math.max(0, count) }, (_, i) => tagColor(i + 1));
}

/** A step (1 to 7) of the sequential ramp, clamped. */
export function sequentialStep(step: number): string {
  const s = Math.min(SEQUENTIAL_STEPS, Math.max(1, Math.round(step)));
  return `var(--seq-${s})`;
}

/** The sequential color of `value` on a 0..max scale. Zero or less is the lightest step. */
export function sequentialColor(value: number, max: number): string {
  if (!(max > 0) || !(value > 0)) return sequentialStep(1);
  return sequentialStep(1 + Math.round((Math.min(value, max) / max) * (SEQUENTIAL_STEPS - 1)));
}

/**
 * The diverging color of `value` on a -maxAbs..+maxAbs scale: orange below zero, blue above, the
 * neutral middle at (or rounded to) zero. Seven distinct colors.
 */
export function divergingColor(value: number, maxAbs: number): string {
  if (!(maxAbs > 0) || !Number.isFinite(value)) return "var(--div-mid)";
  // Symmetric rounding, so +x and -x land on mirrored steps.
  const step = Math.round((Math.min(maxAbs, Math.abs(value)) / maxAbs) * DIVERGING_STEPS);
  if (step === 0) return "var(--div-mid)";
  return value < 0 ? `var(--div-neg-${step})` : `var(--div-pos-${step})`;
}
