import { redirect } from "next/navigation";

export default async function MeetingOverviewRedirect({ params, searchParams }: { params: Promise<{ username: string }>; searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const { username } = await params; const source = await searchParams; const values = new URLSearchParams();
  for (const [key, raw] of Object.entries(source)) { const value = Array.isArray(raw) ? raw[0] : raw; if (value) values.set(key, value); }
  redirect(`/users/${encodeURIComponent(username)}/meetings${values.size ? `?${values}` : ""}`);
}
