/**
 * "Nova conta" and "Nova tag" asked from outside their screen (the command bar): the screen that owns
 * the dialog opens it once it is on screen and clears the request.
 */
class CreateRequest {
  pending = $state<"account" | "tag" | null>(null);

  /** True once for the screen that owns `kind`, which then opens its dialog. */
  take(kind: "account" | "tag"): boolean {
    if (this.pending !== kind) return false;
    this.pending = null;
    return true;
  }
}

export const createRequest = new CreateRequest();
