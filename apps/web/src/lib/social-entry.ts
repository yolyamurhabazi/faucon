import type { Route } from "next";

type QueryValue = string | string[] | undefined;

const allowedTabs = new Set(["for_you", "following", "latest", "videos", "drafts"]);

export function socialHomeURL(searchParams: Record<string, QueryValue> = {}, forcedTab = ""): Route {
  const query = new URLSearchParams();
  const requestedTab = forcedTab || single(searchParams.tab);
  if (allowedTabs.has(requestedTab) && requestedTab !== "for_you") query.set("tab", requestedTab);
  const search = single(searchParams.search).trim().slice(0, 200);
  if (search) query.set("search", search);
  return (query.size ? `/?${query.toString()}` : "/") as Route;
}

function single(value: QueryValue) {
  return Array.isArray(value) ? value[0] ?? "" : value ?? "";
}
