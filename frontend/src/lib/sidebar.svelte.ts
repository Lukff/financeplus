const STORAGE_KEY = "financeplus.sidebarCollapsed";

// Per-viewer convenience only: storage can be blocked or empty, and the app must work without it.
function load(): boolean {
  try {
    return localStorage.getItem(STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

function save(collapsed: boolean) {
  try {
    localStorage.setItem(STORAGE_KEY, collapsed ? "1" : "0");
  } catch {
    // ignore
  }
}

/**
 * Sidebar form: full or collapsed rail. Only the user changes it (the button at the foot of the
 * sidebar, or Ctrl+B); no screen opens or closes it. The choice is remembered between runs.
 */
class SidebarState {
  collapsed = $state(load());

  toggle() {
    this.collapsed = !this.collapsed;
    save(this.collapsed);
  }
}

export const sidebar = new SidebarState();
