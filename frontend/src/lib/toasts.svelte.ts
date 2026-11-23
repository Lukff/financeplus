import { toastsToDrop } from "./toastLimit";
export type ToastTone = "neutral" | "success" | "error";

export interface ToastOptions {
  title: string;
  detail?: string;
  tone?: ToastTone;
  /** At most one action, e.g. "Desfazer". */
  action?: { label: string; run: () => void };
  /** Milliseconds before it disappears; 0 keeps it until dismissed. Errors default to 0, others to 6000. */
  timeout?: number;
}

export interface Toast extends ToastOptions {
  id: number;
  tone: ToastTone;
}

const MAX_VISIBLE = 3;

class ToastStore {
  items = $state<Toast[]>([]);
  #nextId = 1;
  #timers = new Map<number, ReturnType<typeof setTimeout>>();

  push(options: ToastOptions): number {
    const toast: Toast = { ...options, id: this.#nextId++, tone: options.tone ?? "neutral" };
    const timeout = options.timeout ?? (toast.tone === "error" ? 0 : 6000);
    if (timeout > 0)
      this.#timers.set(
        toast.id,
        setTimeout(() => this.dismiss(toast.id), timeout),
      );
    this.items = [...this.items, toast];
    for (const id of toastsToDrop(
      this.items.map((t) => t.id),
      MAX_VISIBLE,
      (id) => this.#timers.has(id),
    ))
      this.dismiss(id);
    return toast.id;
  }

  dismiss(id: number) {
    clearTimeout(this.#timers.get(id));
    this.#timers.delete(id);
    this.items = this.items.filter((t) => t.id !== id);
  }
}

export const toasts = new ToastStore();
