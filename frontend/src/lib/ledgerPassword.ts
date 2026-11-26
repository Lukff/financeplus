/** Mirrors internal/ledgers: the shortest accepted open password, in characters. */
export const MIN_PASSWORD_LENGTH = 8;
export const MAX_PASSWORD_LENGTH = 256;

export type PasswordProblem = "too_short" | "too_long" | "mismatch";

/**
 * Checks a new open password before it is sent. The backend enforces the same length rules;
 * this only saves a round trip and tells the user what is wrong while typing.
 * Length counts characters (code points), not UTF-16 units.
 */
export function passwordProblem(password: string, repeat: string): PasswordProblem | null {
  const length = [...password].length;
  if (length < MIN_PASSWORD_LENGTH) return "too_short";
  if (length > MAX_PASSWORD_LENGTH) return "too_long";
  if (password !== repeat) return "mismatch";
  return null;
}
