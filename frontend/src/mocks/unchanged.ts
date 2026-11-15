// A mock write that turns out to change nothing calls unchanged(), so it announces nothing, like a
// Go write that commits nothing (db.WriteIf with changed=false, a top-up with nothing due).
let flagged = false;

export function unchanged(): void {
  flagged = true;
}

/**
 * Runs a mock call and reports whether it called unchanged(). Every caller of unchanged() does so
 * before its first await, so the flag is read right after the call: another call made before this
 * one's promise settles cannot touch the answer.
 */
export function callNoting<T>(call: () => T): { result: T; changed: () => boolean } {
  flagged = false;
  const result = call();
  const changed = !flagged;
  return { result, changed: () => changed };
}
