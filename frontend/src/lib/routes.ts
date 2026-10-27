import type { LucideIcon } from "@lucide/svelte";
import House from "@lucide/svelte/icons/house";
import Wallet from "@lucide/svelte/icons/wallet";
import Tag from "@lucide/svelte/icons/tag";
import Store from "@lucide/svelte/icons/store";
import Download from "@lucide/svelte/icons/download";
import Target from "@lucide/svelte/icons/target";
import ChartColumn from "@lucide/svelte/icons/chart-column";
import SlidersHorizontal from "@lucide/svelte/icons/sliders-horizontal";
import CalendarClock from "@lucide/svelte/icons/calendar-clock";
import RefreshCw from "@lucide/svelte/icons/refresh-cw";
import { m } from "$lib/paraglide/messages";
import { accountIdFromPath } from "./register";

export type RouteId = "home" | "accounts" | "tags" | "payees" | "import" | "scheduled" | "budgets" | "reports" | "settings" | "sync";

export interface Route {
  id: RouteId;
  path: string;
  icon: LucideIcon;
  label: () => string;
  /** Content density: wide screens are airy, work screens (tables) are compact. Never touches the sidebar. */
  layout: "wide" | "work";
}

/** Sidebar order. Ctrl+1…8 follow it. */
export const routes: readonly Route[] = [
  { id: "home", path: "/inicio", icon: House, label: () => m.nav_home(), layout: "wide" },
  { id: "accounts", path: "/contas", icon: Wallet, label: () => m.nav_accounts(), layout: "work" },
  { id: "tags", path: "/tags", icon: Tag, label: () => m.nav_tags(), layout: "work" },
  { id: "payees", path: "/favorecidos", icon: Store, label: () => m.nav_payees(), layout: "work" },
  { id: "import", path: "/importar", icon: Download, label: () => m.nav_import(), layout: "work" },
  { id: "scheduled", path: "/agendados", icon: CalendarClock, label: () => m.nav_scheduled(), layout: "work" },
  { id: "budgets", path: "/orcamentos", icon: Target, label: () => m.nav_budgets(), layout: "wide" },
  { id: "reports", path: "/relatorios", icon: ChartColumn, label: () => m.nav_reports(), layout: "wide" },
  { id: "settings", path: "/configuracoes", icon: SlidersHorizontal, label: () => m.nav_settings(), layout: "wide" },
];

/** Screens outside the sidebar (and its Ctrl+N shortcuts): reached from a chip or a link. */
const hiddenRoutes: readonly Route[] = [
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
