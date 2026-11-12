// Pure helpers behind the Amount and Badge atoms (UX2-S1): which value, text and Pomar classes they
// render. Kept out of the .svelte files so the props that change the output are unit-tested.

import { formatBRL } from "./format";
import { amountToneClass, amountView } from "./liability";
import type { AccountRef } from "./register";

/** Sizes that exist in the Pomar bundle: no class (the surrounding text size), `md` (13px), `lg` (30px) and `display` (32px). */
export type AmountSize = "md" | "lg" | "display";

/** Tones of `fp-badge` defined by the Pomar bundle. No tone is the neutral badge. */
export type BadgeTone = "positive" | "negative" | "warning" | "info" | "accent" | "forecast" | "dashed" | "plain";

export interface AmountInput {
  /** Centavos. */
  value: number;
  size?: AmountSize;
  muted?: boolean;
  /** Fixed tone for a value that is not read through an account (import lines): green income or muted transfer. Ignored with `account`. */
  tone?: "income" | "transfer" | "forecast";
  /** With `account`, the value is a register amount in natural sign and is read through `amountView`. */
  account?: { type: string };
  counterpart?: AccountRef;
}

/** The text and the classes of an amount. */
export function amountParts({ value, size, muted = false, tone, account, counterpart }: AmountInput): { text: string; classes: string[] } {
  const view = account ? amountView(value, account, counterpart) : { value, tone: tone === "forecast" ? ("plain" as const) : (tone ?? ("plain" as const)) };
  const classes = ["fp-amount", amountToneClass(view.tone), !account && tone === "forecast" && "fp-amount--forecast", size && `fp-amount--${size}`, muted && "fp-muted"].filter(
    (c): c is string => Boolean(c),
  );
  return { text: formatBRL(view.value), classes };
}

/** The classes of a badge. */
export function badgeClasses(tone?: BadgeTone): string[] {
  return tone ? ["fp-badge", `fp-badge--${tone}`] : ["fp-badge"];
}
