import type { LucideIcon } from "@lucide/svelte";
import House from "@lucide/svelte/icons/house";
import Wallet from "@lucide/svelte/icons/wallet";
import Tags from "@lucide/svelte/icons/tags";
import Download from "@lucide/svelte/icons/download";
import ChartColumn from "@lucide/svelte/icons/chart-column";
import SlidersHorizontal from "@lucide/svelte/icons/sliders-horizontal";
import CalendarClock from "@lucide/svelte/icons/calendar-clock";
import RefreshCw from "@lucide/svelte/icons/refresh-cw";
import { m } from "$lib/paraglide/messages";
import { accountIdFromPath } from "./register";

export { redirectPath, tabParam } from "./routePaths";

export type RouteId =
  "home" | "accounts" | "entries" | "import" | "plan" | "reports" | "organize" | "settings" | "sync";

export interface Route {
  id: RouteId;
  path: string;
  icon: LucideIcon;
  label: () => string;
  /** Content density: wide screens are airy, work screens (tables) are compact. Never touches the sidebar. */
  layout: "wide" | "work";
  /** Sits at the foot of the sidebar, apart from the daily destinations. */
  foot?: boolean;
  /** For a screen outside the sidebar: the item that stays marked while it is open. */
  sidebar?: RouteId;
}

/** Sidebar order. Ctrl+1…6 follow it. */
export const routes: readonly Route[] = [
  { id: "home", path: "/inicio", icon: House, label: () => m.nav_home(), layout: "wide" },
  { id: "accounts", path: "/contas", icon: Wallet, label: () => m.nav_accounts(), layout: "work" },
  { id: "plan", path: "/planejar", icon: CalendarClock, label: () => m.nav_plan(), layout: "work" },
  { id: "reports", path: "/relatorios", icon: ChartColumn, label: () => m.nav_reports(), layout: "wide" },
  { id: "organize", path: "/organizar", icon: Tags, label: () => m.nav_organize(), layout: "work", foot: true },
  {
    id: "settings",
    path: "/configuracoes",
    icon: SlidersHorizontal,
    label: () => m.nav_settings(),
    layout: "wide",
    foot: true,
  },
];

/** Screens outside the sidebar (and its Ctrl+N shortcuts): reached from a chip or a link. */
const hiddenRoutes: readonly Route[] = [
  // Reached from Contas, an account's register, Início or a dropped file; Contas stays marked.
  { id: "import", path: "/importar", icon: Download, label: () => m.imp_title(), layout: "work", sidebar: "accounts" },
  // Every account's entries at once, reached from Contas and from report links; Contas stays marked.
  {
    id: "entries",
    path: "/lancamentos",
    icon: Wallet,
    label: () => m.entries_title(),
    layout: "work",
    sidebar: "accounts",
  },
  { id: "sync", path: "/sincronizacao", icon: RefreshCw, label: () => m.sync_title(), layout: "wide" },
  { id: "sync", path: "/sincronizacao/escolher", icon: RefreshCw, label: () => m.sync_choice_title(), layout: "wide" },
];

export const defaultRoute = routes[0];

export function routeForPath(fullPath: string): Route | undefined {
  const path = fullPath.split("?")[0];
  // An account's register (/contas/<id>) lives under the Accounts item of the sidebar.
  if (accountIdFromPath(path) !== null) return routes.find((r) => r.id === "accounts");
  return routes.find((r) => r.path === path) ?? hiddenRoutes.find((r) => r.path === path);
}
