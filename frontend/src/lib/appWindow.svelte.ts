import { Events, Window } from "@wailsio/runtime";

/**
 * The window the app draws its own title bar for. On Windows the Go shell creates a frameless window
 * (main.go); elsewhere the OS frame stays for now, so the bar is not drawn. The mock build has no shell:
 * it always draws the bar; minimize and close do nothing there and maximize only flips the state.
 */
class AppWindow {
  // Known at once from the WebView2 user agent: the runtime's System.IsWindows() reads an environment
  // that arrives after the first render, which would draw the window without its bar for a moment.
  readonly custom = __MOCK_BINDINGS__ || navigator.userAgent.includes("Windows");
  maximized = $state(false);

  /** Starts following the maximized state. Returns a cleanup. */
  track(): () => void {
    if (__MOCK_BINDINGS__ || !this.custom) return () => {};
    const sync = () =>
      void Window.IsMaximised().then((value) => {
        this.maximized = value;
      });
    sync();
    const types = Events.Types.Common;
    const offs = [types.WindowMaximise, types.WindowUnMaximise, types.WindowRestore].map((name) =>
      Events.On(name, sync),
    );
    return () => offs.forEach((off) => off());
  }

  minimize() {
    if (__MOCK_BINDINGS__) return;
    void Window.Minimise();
  }

  toggleMaximize() {
    if (__MOCK_BINDINGS__) {
      this.maximized = !this.maximized;
      return;
    }
    void Window.ToggleMaximise();
  }

  /** Goes through the same close request as the OS button (the shell asks the frontend first). */
  close() {
    if (__MOCK_BINDINGS__) return;
    void Window.Close();
  }

  /** The taskbar and Alt+Tab name: "FinancePlus · <ledger>". */
  setTitle(ledgerName: string | undefined) {
    const title = ledgerName ? `FinancePlus · ${ledgerName}` : "FinancePlus";
    if (__MOCK_BINDINGS__) {
      document.title = title;
      return;
    }
    void Window.SetTitle(title);
  }
}

export const appWindow = new AppWindow();
