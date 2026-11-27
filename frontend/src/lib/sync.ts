import { m } from "$lib/paraglide/messages";

/** Where this computer and the sync folder stand. */
export const SYNC_STATES = [
  "off",
  "in_sync",
  "local_changes",
  "remote_changed",
  "both_changed",
  "not_sent",
  "remote_missing",
  "folder_other_ledger",
  "folder_unavailable",
  "folder_both_forms",
] as const;

export type SyncStateName = (typeof SYNC_STATES)[number];

/** Icon names; the components map them to Lucide icons (see syncIcons.ts), so this file stays testable. */
export type SyncIconName = "check" | "upload" | "download" | "compare" | "cloud-off" | "alert" | "folder-x";

export interface SyncChip {
  /** The chip text. */
  label: () => string;
  /** One sentence for the sync screen: what the state means and what to do. */
  hint: () => string;
  /** Existing badge classes of the design system only. */
  badge: string;
  icon: SyncIconName;
}

const chips: Record<Exclude<SyncStateName, "off">, SyncChip> = {
  in_sync: {
    label: () => m.sync_state_in_sync(),
    hint: () => m.sync_hint_in_sync(),
    badge: "fp-badge fp-badge--positive",
    icon: "check",
  },
  local_changes: {
    label: () => m.sync_state_local_changes(),
    hint: () => m.sync_hint_local_changes(),
    badge: "fp-badge fp-badge--accent",
    icon: "upload",
  },
  remote_changed: {
    label: () => m.sync_state_remote_changed(),
    hint: () => m.sync_hint_remote_changed(),
    badge: "fp-badge fp-badge--info",
    icon: "download",
  },
  both_changed: {
    label: () => m.sync_state_both_changed(),
    hint: () => m.sync_hint_both_changed(),
    badge: "fp-badge fp-badge--warning",
    icon: "compare",
  },
  not_sent: {
    label: () => m.sync_state_not_sent(),
    hint: () => m.sync_hint_not_sent(),
    badge: "fp-badge",
    icon: "upload",
  },
  remote_missing: {
    label: () => m.sync_state_remote_missing(),
    hint: () => m.sync_hint_remote_missing(),
    badge: "fp-badge fp-badge--warning",
    icon: "cloud-off",
  },
  folder_other_ledger: {
    label: () => m.sync_state_folder_other_ledger(),
    hint: () => m.sync_hint_folder_other_ledger(),
    badge: "fp-badge fp-badge--negative",
    icon: "alert",
  },
  folder_unavailable: {
    label: () => m.sync_state_folder_unavailable(),
    hint: () => m.sync_hint_folder_unavailable(),
    badge: "fp-badge fp-badge--negative",
    icon: "folder-x",
  },
  folder_both_forms: {
    label: () => m.sync_state_folder_both_forms(),
    hint: () => m.sync_hint_folder_both_forms(),
    badge: "fp-badge fp-badge--negative",
    icon: "alert",
  },
};

/** The chip of a state, or null when there is nothing to show (sync off, or a state this app does not know). */
export function chipFor(state: string | undefined | null): SyncChip | null {
  if (!state || state === "off") return null;
  return Object.hasOwn(chips, state) ? chips[state as keyof typeof chips] : null;
}

/** States where the sidebar chip offers "Enviar": there is something on this computer the folder does not have. */
export const SENDABLE_STATES: readonly string[] = ["local_changes", "not_sent"];

export const canSendFrom = (state: string | undefined | null): boolean => !!state && SENDABLE_STATES.includes(state);

/** States where the folder has a version this computer does not: "Receber" is worth offering. */
export const canReceiveFrom = (state: string | undefined | null): boolean =>
  state === "remote_changed" || state === "both_changed";

export type SyncDotTone = "warning" | "info" | "negative";

/**
 * The dot on the ledger avatar: shown when the state needs attention (something to send, a version to
 * receive, a conflict or a problem), never when in sync or when sync is off. Sendable states are the
 * warning tone; the others keep the tone their chip had.
 */
export function syncDotFor(state: string | undefined | null): { tone: SyncDotTone; label: string } | null {
  const chip = chipFor(state);
  if (!chip || state === "in_sync") return null;
  if (canSendFrom(state)) return { tone: "warning", label: chip.label() };
  const tone = chip.badge.match(/fp-badge--(\w+)/)?.[1];
  return { tone: tone === "info" || tone === "negative" ? tone : "warning", label: chip.label() };
}
