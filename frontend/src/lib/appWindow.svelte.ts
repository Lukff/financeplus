import { Events, Window } from "@wailsio/runtime";

/**
 * The window the app draws its own title bar for. On Windows and Linux the Go shell creates a frameless
 * window (main.go); macOS keeps its own frame, so the bar is not drawn there. The mock build has no shell:
 * it always draws the bar; minimize and close do nothing there and maximize only flips the state.
 */
class AppWindow {
  // Known at once from the WebView2 user agent: the runtime's System.IsWindows() reads an environment
  // that arrives after the first render, which would draw the window without its bar for a moment.
  readonly custom = __MOCK_BINDINGS__ || /Windows|Linux/.test(navigator.userAgent);
  /** Windows handles the caption itself (drag, double-click); on Linux the app does the double-click. */
  private readonly nativeCaption = navigator.userAgent.includes("Windows");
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
    // Linux emits no maximise events: any size change re-reads the state.
    window.addEventListener("resize", sync);
    offs.push(() => window.removeEventListener("resize", sync));
    if (!this.nativeCaption) {
      const onDblClick = (event: MouseEvent) => {
        if ((event.target as Element).closest?.(".fp-titlebar-brand, .fp-titlebar-drag")) this.toggleMaximize();
      };
      document.addEventListener("dblclick", onDblClick);
      offs.push(() => document.removeEventListener("dblclick", onDblClick));
    }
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
