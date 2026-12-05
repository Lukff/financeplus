// Files dragged in from outside the page.

export const hasFiles = (event: DragEvent) => !!event.dataTransfer && [...event.dataTransfer.types].includes("Files");

/**
 * Lets the dragged file be dropped here. The Wails runtime, listening on `<html>`, marks every file
 * drag as not droppable while the window leaves its own file drop off, and the last listener of a
 * `dragover` wins: call this from a window listener, or stop the event before it reaches `<html>`.
 */
export function acceptFiles(event: DragEvent) {
  event.preventDefault();
  if (event.dataTransfer) event.dataTransfer.dropEffect = "copy";
}
