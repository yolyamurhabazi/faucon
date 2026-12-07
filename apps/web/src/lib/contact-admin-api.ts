import { cookies, headers } from "next/headers";

const apiBaseURL = (process.env.LMS_API_INTERNAL_URL ?? process.env.NEXT_PUBLIC_LMS_API_URL ?? "http://127.0.0.1:8080").replace(/\/$/, "");

export interface ContactAdminMessage {
  public_id: string;
  name: string;
  email: string;
  phone: string;
  subject: string;
  message: string;
  status: "pending" | "replied" | "closed" | "spam";
  reply?: string;
  reply_delivery_status: "not_requested" | "pending" | "processing" | "sent" | "failed";
  reply_delivery_error?: string;
  submitted_at: string;
  replied_at?: string;
  reply_delivered_at?: string;
}

export interface ContactAdminPage {
  items: ContactAdminMessage[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
}

interface Envelope<T> {
  success?: boolean;
  data?: T;
  error?: { message?: string };
  meta?: { pagination?: ContactAdminPage["pagination"] };
}

export class ContactAdminError extends Error {
  constructor(public readonly status: number, message: string) {
    super(message);
  }
}

export async function getAdminContactMessages(filters: { search?: string; status?: string; page?: number }): Promise<ContactAdminPage> {
  const query = new URLSearchParams({ page: String(filters.page ?? 1), per_page: "20" });
  if (filters.search) query.set("search", filters.search);
  if (filters.status) query.set("status", filters.status);
  const cookieStore = await cookies();
  const requestHeaders = await headers();
  const response = await fetch(`${apiBaseURL}/api/v3/admin/contact-messages?${query}`, {
    headers: { Accept: "application/json", Cookie: cookieStore.toString(), "Accept-Language": requestHeaders.get("accept-language") ?? "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(10_000),
  });
  const payload = await response.json() as Envelope<ContactAdminMessage[]>;
  if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
    throw new ContactAdminError(response.status, payload.error?.message ?? "Les messages de contact sont indisponibles.");
  }
  return { items: payload.data, pagination: payload.meta.pagination };
}
