// Pure path helpers of the router (no component imports, so they can be unit tested).

/** The `aba` (tab) query parameter of a path, or "" when there is none. */
export function tabParam(fullPath: string): string {
  return new URLSearchParams(fullPath.split("?")[1] ?? "").get("aba") ?? "";
}

/** Where a path that moved lives now ("/tags" is a tab of "/organizar"); the query is kept. */
export function redirectPath(fullPath: string): string {
  const [path, query = ""] = fullPath.split("?");
  const params = new URLSearchParams(query);
  const aba = params.get("aba");
  let target: string;
  let tab: string | null;
  switch (path) {
    case "/agendados":
      [target, tab] = ["/planejar", aba === "sugestoes" ? "sugestoes" : null];
      break;
    case "/orcamentos":
      [target, tab] = ["/planejar", "orcamento"];
      break;
    case "/tags":
      [target, tab] = ["/organizar", null];
      break;
    case "/favorecidos":
      [target, tab] = ["/organizar", "favorecidos"];
      break;
    case "/importar":
      if (aba !== "regras") return fullPath;
      [target, tab] = ["/organizar", "regras"];
      break;
    default:
      return fullPath;
  }
  params.delete("aba");
  const rest = params.toString();
  const all = [tab ? `aba=${tab}` : "", rest].filter(Boolean).join("&");
  return all ? `${target}?${all}` : target;
}
