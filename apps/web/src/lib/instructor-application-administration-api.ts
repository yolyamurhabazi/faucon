import { cookies, headers } from "next/headers";

import type { InstructorApplication, InstructorApplicationStatus, InstructorRequestedRole } from "@/lib/instructor-application-types";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8081").replace(/\/$/, "");

export interface InstructorApplicationReview extends InstructorApplication {
  account_id: string;
  legacy_id?: number;
  display_name: string;
  email?: string;
  avatar_url?: string;
  category_titles: string[];
  version: number;
  reviewer_name?: string;
  reviewed_at?: string;
}

export interface InstructorApplicationAdminFilters {
  search: string;
  status: "" | InstructorApplicationStatus;
  role: "" | InstructorRequestedRole;
  page: number;
}

export interface InstructorApplicationAdminPage {
  applications: InstructorApplicationReview[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
  permissions: { accept: boolean; review: boolean };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  meta?: { pagination?: InstructorApplicationAdminPage["pagination"]; permissions?: InstructorApplicationAdminPage["permissions"] };
  error?: { message?: string };
}

export class InstructorApplicationAdministrationError extends Error {
  constructor(public readonly status: number, message: string) { super(message); }
}

export async function getAdminInstructorApplications(filters: InstructorApplicationAdminFilters): Promise<InstructorApplicationAdminPage> {
  const cookieStore = await cookies(), requestHeaders = await headers();
  const query = new URLSearchParams({ search: filters.search, status: filters.status, role: filters.role, page: String(filters.page), per_page: "12" });
  const response = await fetch(`${apiBaseURL}/api/v3/admin/instructor-applications?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<InstructorApplicationReview[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination || !payload.meta.permissions) {
    throw new InstructorApplicationAdministrationError(response.status, payload.error?.message ?? "Les candidatures formateur sont indisponibles.");
  }
  return { applications: payload.data, pagination: payload.meta.pagination, permissions: payload.meta.permissions };
}
