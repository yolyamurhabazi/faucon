export interface EventCreator { public_id: string; username?: string; display_name: string; avatar?: string; headline?: string; verified: boolean }
export interface EventCategory { public_id: string; slug: string; title: string; events: number }
export interface EventPriceRange { minimum_minor: number | null; maximum_minor: number | null; currency: string }
export interface EventTicket { public_id: string; title: string; description?: string; options: unknown; icon?: string; price_minor: number; effective_price_minor: number; currency: string; capacity: number | null; available: number | null; reward_points: number | null; discount_percent: number | null; discount_starts_at: string | null; discount_ends_at: string | null }
export interface EventSpeaker { public_id: string; name: string; job_title?: string; description?: string; image?: string; external_url?: string }
export interface EventLocation { address?: string; zip_code?: string }
export interface CommunityEvent {
  public_id: string; slug: string; type: "online" | "in_person"; title: string; subtitle?: string; summary?: string; description?: string; seo_description?: string;
  thumbnail?: string; cover?: string; icon?: string; demo_video?: string; demo_video_source?: string; duration_minutes: number | null;
  starts_at: string | null; ends_at: string | null; sales_end_at: string | null; timezone: string; support_enabled: boolean; certificate_enabled: boolean;
  creator: EventCreator; category?: EventCategory; price: EventPriceRange; metrics: { sales: number; capacity: number | null; tickets: number };
  tickets: EventTicket[]; speakers: EventSpeaker[]; location?: EventLocation; created_at: string; updated_at: string; canonical_path: string;
}
export interface EventPagination { current_page: number; last_page: number; per_page: number; total: number }
export type EventSearchParameters = Record<string, string | string[] | undefined>;
export interface EventAPIEnvelope<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; meta?: { pagination?: EventPagination; api_version?: string } }
