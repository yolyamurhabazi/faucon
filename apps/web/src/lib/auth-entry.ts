import type { Route } from "next";

export type PublicAuthEntryMode = "login" | "register" | "forgot" | "verification";

type QueryValue = string | string[] | undefined;

export function authEntryURL(mode: PublicAuthEntryMode, searchParams: Record<string, QueryValue> = {}): Route {
  const query = new URLSearchParams({ auth: mode });
  const redirect = singleValue(searchParams.redirect);
  if (isSafeLocalPath(redirect)) query.set("redirect", redirect);

  if (mode === "verification") {
    const challenge = singleValue(searchParams.challenge_id);
    const token = singleValue(searchParams.token);
    if (isUUID(challenge) && token.length > 0 && token.length <= 512) {
      query.set("challenge_id", challenge);
      query.set("token", token);
    }
  }

  return `/?${query.toString()}` as Route;
}

function singleValue(value: QueryValue) {
  return Array.isArray(value) ? value[0] ?? "" : value ?? "";
}

function isSafeLocalPath(value: string) {
  return value.startsWith("/") && !value.startsWith("//") && !value.includes("\\") && value.length <= 2_048;
}

function isUUID(value: string) {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(value);
}
