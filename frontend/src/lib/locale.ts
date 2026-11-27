export type AppLocale = "pt-BR" | "en";

export const APP_LOCALES: readonly AppLocale[] = ["pt-BR", "en"];
export const DEFAULT_LOCALE: AppLocale = "pt-BR";

/** Anything that is not a known locale (missing, corrupted storage) falls back to PT-BR. */
export function parseLocale(value: unknown): AppLocale {
  return APP_LOCALES.includes(value as AppLocale) ? (value as AppLocale) : DEFAULT_LOCALE;
}

/** Whether dates are formatted and typed as MM/DD/YYYY (English) rather than DD/MM/YYYY (PT-BR). */
export function isMDY(locale: AppLocale): boolean {
  return locale === "en";
}
