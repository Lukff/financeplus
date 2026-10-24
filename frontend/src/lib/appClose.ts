import { Events } from "@wailsio/runtime";

/** The Go shell cancels a window close and emits this; the frontend answers with AppService.Quit. */
const CLOSING_EVENT = "financeplus:closing";
/** The mocked bindings have no shell: tests dispatch this DOM event instead. */
export const MOCK_CLOSING_EVENT = "mock:app-closing";

/** Calls `handler` whenever the user asks to close the window. Returns a cleanup. */
export function onQuitRequested(handler: () => void): () => void {
  if (__MOCK_BINDINGS__) {
    window.addEventListener(MOCK_CLOSING_EVENT, handler);
    return () => window.removeEventListener(MOCK_CLOSING_EVENT, handler);
  }
  return Events.On(CLOSING_EVENT, () => handler());
}
