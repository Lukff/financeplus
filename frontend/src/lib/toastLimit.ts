/**
 * Which toasts to drop when more than `max` are shown, the newest (last) never among them: the
 * oldest that closes by itself first; one that waits for the user (an error) only when every older
 * toast waits.
 */
export function toastsToDrop(ids: number[], max: number, closesItself: (id: number) => boolean): number[] {
  const left = [...ids];
  const out: number[] = [];
  while (left.length > max && left.length > 1) {
    const at = Math.max(0, left.slice(0, -1).findIndex(closesItself));
    out.push(...left.splice(at, 1));
  }
  return out;
}
