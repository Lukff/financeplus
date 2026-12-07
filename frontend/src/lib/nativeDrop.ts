// Files dropped on the window where the shell, not the page, receives them (see fileDrag.ts).
import { Events } from "@wailsio/runtime";
import { errorMessage, type ErrorPayload } from "$lib/errors";

const FILE_DROPPED_EVENT = "financeplus:file-dropped";
/** The mocked bindings have no shell: tests dispatch this DOM event instead. */
const MOCK_FILE_DROPPED_EVENT = "mock:file-dropped";

interface Payload {
  name: string;
  /** Base64. */
  data: string;
  error?: ErrorPayload;
}

export interface NativeDrop extends Pick<Payload, "name" | "data"> {
  /** Why the file could not be read, ready to show. */
  failure: string | null;
}

/** Calls `handler` for each file the shell hands over. Returns a cleanup. */
export function onFileDropped(handler: (drop: NativeDrop) => void): () => void {
  const receive = ({ name, data, error }: Payload) =>
    handler({ name, data, failure: error ? errorMessage(error) : null });
  if (__MOCK_BINDINGS__) {
    const listener = (event: Event) => receive((event as CustomEvent<Payload>).detail);
    window.addEventListener(MOCK_FILE_DROPPED_EVENT, listener);
    return () => window.removeEventListener(MOCK_FILE_DROPPED_EVENT, listener);
  }
  return Events.On(FILE_DROPPED_EVENT, (event) => receive(event.data as Payload));
}
