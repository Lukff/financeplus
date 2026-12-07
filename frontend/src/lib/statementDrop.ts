// The importer's own drop zone, whether the page or the shell receives the file.
import { errorMessage } from "$lib/errors";
import { acceptFiles, hasFiles, leaveWatch } from "$lib/fileDrag";
import { fileToBase64 } from "$lib/importing";
import { onFileDropped } from "$lib/nativeDrop";

interface Options {
  accepting: () => boolean;
  hover: (over: boolean) => void;
  /** `data` is base64. */
  take: (name: string, data: string) => Promise<void>;
  fail: (name: string, message: string) => void;
}

export function statementDrop({ accepting, hover, take, fail }: Options) {
  const highlight = leaveWatch(() => hover(false));
  return {
    ondragover(event: DragEvent) {
      if (!hasFiles(event)) return;
      event.preventDefault(); // without this the drop is not delivered, and the webview would open the file
      highlight.stayed();
      hover(accepting());
      if (!accepting()) return;
      acceptFiles(event);
      event.stopPropagation(); // this zone is below <html>: the runtime would take the drop away again
    },
    ondragleave(event: DragEvent) {
      const next = event.relatedTarget;
      if (!(next instanceof Node) || !(event.currentTarget as HTMLElement).contains(next)) highlight.left();
    },
    async ondrop(event: DragEvent) {
      if (!hasFiles(event)) return;
      event.preventDefault();
      hover(false);
      const dropped = event.dataTransfer?.files[0];
      if (!dropped || !accepting()) return;
      try {
        await take(dropped.name, await fileToBase64(dropped));
      } catch (error) {
        fail(dropped.name, errorMessage(error));
      }
    },
    /** Takes the files the shell receives while the zone is on screen. Returns a cleanup. */
    listen: (shown: () => boolean) =>
      onFileDropped(({ name, data, failure }) => {
        hover(false);
        if (!shown() || !accepting()) return;
        if (failure) fail(name, failure);
        else void take(name, data);
      }),
  };
}
