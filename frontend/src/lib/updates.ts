import { UpdateService } from "$bindings";
import { errorMessage } from "./errors";
import { logFailure } from "./logFailure";
import { m } from "$lib/paraglide/messages";
import { toasts } from "./toasts.svelte";

export function openRelease(version: string): void {
  void UpdateService.OpenRelease(version).catch((error) => toasts.push({ title: errorMessage(error), tone: "error" }));
}

/** The check of the app opening: a notice that stays when there is a newer version, nothing otherwise. */
export function announceNewVersion(): void {
  void UpdateService.CheckOnOpen()
    .then((status) => {
      if (!status) return;
      const { version } = status;
      toasts.push({
        title: m.update_available({ version }),
        action: { label: m.update_see(), run: () => openRelease(version) },
        timeout: 0,
      });
    })
    .catch(logFailure);
}
