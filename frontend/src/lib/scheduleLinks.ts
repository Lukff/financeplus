const PARAM = "agendamento";

/** Planejar with the edit dialog of one schedule open (the register's schedule badge links here). */
export function schedulePath(scheduleId: number): string {
  return `/planejar?${PARAM}=${scheduleId}`;
}

/** The schedule a Planejar path asks to open, or null. */
export function scheduleIdFromPath(path: string): number | null {
  const value = new URLSearchParams(path.split("?")[1] ?? "").get(PARAM);
  return value !== null && /^[0-9]+$/.test(value) && Number(value) > 0 ? Number(value) : null;
}

/** The real account whose register lists a schedule's entries: the destination of income, the source otherwise. */
export function scheduleAccountId(s: { kind: string; fromId: number; toId: number }): number {
  return s.kind === "income" ? s.toId : s.fromId;
}
