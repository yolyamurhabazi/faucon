import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export const badgeTypeLabels: Record<string, string> = {
  register_date: "Ancienneté du compte", course_count: "Cours publiés", course_rate: "Évaluation des cours",
  sale_count: "Ventes de cours", support_rate: "Qualité du support", product_sale_count: "Ventes de produits",
  make_topic: "Sujets de forum", send_post_in_topic: "Messages de forum", instructor_blog: "Articles publiés", jobs_count: "Emplois publiés",
};

export interface AdminBadge {
  public_id: string; type: string; title: string; description: string; image: string;
  condition_from: number; condition_to: number; reward_score: number | null; version: number;
  award_count: number; translation_locale: string; created_at: string; updated_at: string;
}

export interface BadgeAdministrationPage {
  badges: AdminBadge[];
  types: string[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> { success?: boolean; data?: T; meta?: { pagination?: BadgeAdministrationPage["pagination"]; types?: string[] }; error?: { message?: string } }

export class BadgeAdministrationError extends Error { constructor(public readonly status: number, message: string) { super(message); } }

export async function getBadgeAdministration(search: string, type: string, page: number): Promise<BadgeAdministrationPage> {
  const cookieStore = await cookies(); const requestHeaders = await headers();
  const query = new URLSearchParams({ search, type, page: String(page), per_page: "12", locale: "fr" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/badges?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store", signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<AdminBadge[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.types) throw new BadgeAdministrationError(response.status, payload.error?.message ?? "L’administration des badges est indisponible.");
  return { badges: payload.data, types: payload.meta.types, pagination: payload.meta.pagination };
}
