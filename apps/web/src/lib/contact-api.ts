import "server-only";

export interface ContactSettings {
  phone_numbers: string[];
  email_addresses: string[];
  address?: string;
  latitude?: number;
  longitude?: number;
  map_zoom: number;
  additional_title?: string;
  additional_body?: string;
  additional_image?: string;
}

export interface ContactPageData {
  settings: ContactSettings;
  form_token: string;
  form_token_expires_at: string;
}

interface APIResponse<T> {
  success: boolean;
  data?: T;
  error?: { message?: string };
}

const apiBaseURL = process.env.LMS_API_INTERNAL_URL ?? "http://localhost:8081";

export async function getContactPageData(): Promise<ContactPageData> {
  const response = await fetch(`${apiBaseURL}/api/v3/contact`, {
    headers: { Accept: "application/json", "Accept-Language": "fr" },
    cache: "no-store",
    signal: AbortSignal.timeout(5_000),
  });
  const payload = (await response.json()) as APIResponse<ContactPageData>;
  if (!response.ok || !payload.success || !payload.data) {
    throw new Error(payload.error?.message ?? `Contact API returned ${response.status}`);
  }
  return payload.data;
}
