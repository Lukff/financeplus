import type { UpcomingPeriod } from "./upcomingPeriod";

// Shared by every register for the session only: a view choice, not data, so it is never persisted.
export const upcomingView = $state<{ period: UpcomingPeriod }>({ period: "1" });
