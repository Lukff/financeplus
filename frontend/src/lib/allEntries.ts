export const ALL_ENTRIES_PATH = "/lancamentos";

/** Filters the all-accounts list opens with (report links carry a tag and their period). */
export interface AllEntriesLink {
  tagId?: number;
  untagged?: boolean;
  payeeId?: number;
  accountId?: number;
  /** Period, YYYY-MM-DD inclusive. */
  from?: string;
  to?: string;
  /** Text typed in the search filter (the command bar's "Ver todos" links here). */
  text?: string;
}

export function allEntriesPath(link: AllEntriesLink = {}): string {
  const params = new URLSearchParams();
  if (link.untagged) params.set("sem-tags", "1");
  else if (link.tagId) params.set("tag", String(link.tagId));
  if (link.payeeId) params.set("favorecido", String(link.payeeId));
  if (link.accountId) params.set("conta", String(link.accountId));
  if (link.from) params.set("de", link.from);
  if (link.to) params.set("ate", link.to);
  if (link.text) params.set("texto", link.text);
  const query = params.toString();
  return `${ALL_ENTRIES_PATH}${query ? `?${query}` : ""}`;
}

export function allEntriesLinkFromPath(path: string): AllEntriesLink {
  const params = new URLSearchParams(path.split("?")[1] ?? "");
  const id = (v: string | null) => (v !== null && /^[0-9]+$/.test(v) && Number(v) > 0 ? Number(v) : undefined);
  const date = (v: string | null) => (v !== null && /^\d{4}-\d{2}-\d{2}$/.test(v) ? v : undefined);
  const link: AllEntriesLink = {};
  if (params.get("sem-tags") === "1") link.untagged = true;
  else if (id(params.get("tag"))) link.tagId = id(params.get("tag"));
  for (const [key, field] of [
    ["favorecido", "payeeId"],
    ["conta", "accountId"],
  ] as const) {
    const v = id(params.get(key));
    if (v) link[field] = v;
  }
  if (date(params.get("de"))) link.from = date(params.get("de"));
  if (date(params.get("ate"))) link.to = date(params.get("ate"));
  const text = params.get("texto")?.trim();
  if (text) link.text = text;
  return link;
}

/** The single account a report filter narrows to, if exactly one is picked. */
export function singleAccount(accountIds: readonly number[]): number | undefined {
  return accountIds.length === 1 ? accountIds[0] : undefined;
}
