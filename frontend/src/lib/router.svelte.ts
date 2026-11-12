import { redirectPath } from "./routePaths";
import { defaultRoute, routeForPath, type Route } from "./routes";

function currentPath(): string {
  const raw = window.location.hash.replace(/^#/, "") || defaultRoute.path;
  const path = redirectPath(raw);
  // A path that moved (an old link, a typed hash) is rewritten in place: back does not return to it.
  if (path !== raw) window.history.replaceState(null, "", `#${path}`);
  return path;
}

/** Hash-based router: a desktop webview has no server to resolve real paths. */
class Router {
  path = $state(currentPath());

  /** The sidebar route for the current path, or undefined for screens outside the sidebar. */
  route = $derived<Route | undefined>(routeForPath(this.path));

  /** Starts listening to hash changes. Returns a cleanup. */
  listen(): () => void {
    const update = () => (this.path = currentPath());
    window.addEventListener("hashchange", update);
    update();
    return () => window.removeEventListener("hashchange", update);
  }

  go(path: string) {
    path = redirectPath(path);
    window.location.hash = path;
    this.path = path; // now, not on the hashchange event: callers navigate and then keep working
  }

  /** Like `go`, but replaces the history entry: for state kept in the query (filters), not for navigation. */
  replace(path: string) {
    path = redirectPath(path);
    window.history.replaceState(null, "", `#${path}`);
    this.path = path;
  }
}

export const router = new Router();
