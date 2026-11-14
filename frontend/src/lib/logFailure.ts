/**
 * For background work whose failure the screen does not show (a refresh, a top-up): the figure on
 * screen keeps its last value and the failure goes to the console instead of disappearing.
 */
export function logFailure(error: unknown): void {
  console.warn("background call failed", error);
}
