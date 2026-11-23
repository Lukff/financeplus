/**
 * Calls `fire` once a burst of `bump` calls settles: `settleMs` after the last one, but never more
 * than `maxWaitMs` after the first, so a steady stream cannot defer it for ever.
 */
export function settler(
  fire: () => void,
  settleMs: number,
  maxWaitMs: number,
  now: () => number = Date.now,
): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let firstAt = 0;
  const run = () => {
    clearTimeout(timer);
    timer = undefined;
    fire();
  };
  return () => {
    const t = now();
    if (timer === undefined) firstAt = t;
    const left = Math.min(settleMs, firstAt + maxWaitMs - t);
    if (left <= 0) return run();
    clearTimeout(timer);
    timer = setTimeout(run, left);
  };
}
