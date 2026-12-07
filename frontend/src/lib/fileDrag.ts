// Files dragged in from outside the page.

// A link or image dragged inside the page also carries `text/uri-list`.
let fromPage = false;
if (typeof window !== "undefined") {
  window.addEventListener("dragstart", () => (fromPage = true), true);
  window.addEventListener("dragend", () => (fromPage = false), true);
}

/** Whether the shell takes file drops (Linux): the page then sees them only as a list of URIs. */
const shellTakesDrops = () =>
  (window as unknown as { _wails?: { flags?: { enableFileDrop?: boolean } } })._wails?.flags?.enableFileDrop === true;

export function hasFiles(event: DragEvent): boolean {
  const types = [...(event.dataTransfer?.types ?? [])];
  return types.includes("Files") || (!fromPage && types.includes("text/uri-list") && shellTakesDrops());
}

/**
 * Lets the dragged file be dropped here. The Wails runtime, listening on `<html>`, marks every file
 * drag as not droppable while the window leaves its own file drop off, and the last listener of a
 * `dragover` wins: call this from a window listener, or stop the event before it reaches `<html>`.
 */
export function acceptFiles(event: DragEvent) {
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "copy";
}

/**
 * Tells a drag that left from one that only moved to another element. WebKitGTK gives `dragleave` no
 * `relatedTarget`, so `gone` waits for the `dragover` that would follow: call `stayed` on each one.
 */
export function leaveWatch(gone: () => void) {
  let timer: ReturnType<typeof setTimeout> | undefined;
  return {
    stayed: () => clearTimeout(timer),
    left() {
      clearTimeout(timer);
      timer = setTimeout(gone, 100);
    },
  };
}
