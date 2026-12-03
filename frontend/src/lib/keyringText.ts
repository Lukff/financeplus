import { m } from "$lib/paraglide/messages";

/** A dialog text that says the password is kept here, or its variant for a computer without a vault. */
export function keyringText(available: boolean, kept: () => string, notKept: () => string): string {
  return available ? kept() : `${notKept()} ${m.sync_no_keyring_note()}`;
}
