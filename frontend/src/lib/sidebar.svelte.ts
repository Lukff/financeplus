import { router } from "./router.svelte";

/**
 * Sidebar form: full on wide screens, collapsed rail on work screens. Ctrl+B overrides it for
 * the screen the user is on; moving to another screen goes back to that screen's default.
 */
class SidebarState {
  #override = $state<{ path: string; collapsed: boolean } | null>(null);

  collapsed = $derived.by(() => {
    if (this.#override?.path === router.path) return this.#override.collapsed;
    return router.route?.layout === "work";
  });

  toggle() {
    this.#override = { path: router.path, collapsed: !this.collapsed };
  }
}

export const sidebar = new SidebarState();
