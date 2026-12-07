export type MeetingBookingView = "reservations" | "requests";
export type MeetingBookingStatus = "pending" | "open" | "finished" | "canceled";

export interface MeetingBookingCounterpart {
  public_id: string;
  username?: string;
  display_name: string;
  avatar?: string;
  profile_url?: string;
}

export interface MeetingBooking {
  public_id: string;
  counterpart: MeetingBookingCounterpart;
  booking_date: string;
  starts_at: string;
  ends_at: string;
  time_label: string;
  meeting_type: "online" | "in_person";
  participant_count: number;
  currency: string;
  paid_amount_minor: number;
  paid_amount_label: string;
  discount_percent?: number;
  description?: string;
  status: MeetingBookingStatus;
  capabilities: {
    access_configured: boolean;
    can_configure_access: boolean;
    can_join: boolean;
    can_finish: boolean;
  };
  reserved_at?: string;
  created_at: string;
}

export interface MeetingBookingAccess {
  booking_public_id: string;
  link: string;
  password?: string;
  configured_at?: string;
}

export interface MeetingBookingMutationResult {
  booking_public_id: string;
  status: MeetingBookingStatus;
  access_configured: boolean;
  reused: boolean;
}

export interface MeetingBookingWorkspaceData {
  view: MeetingBookingView;
  items: MeetingBooking[];
  summary: {
    total: number;
    pending: number;
    open: number;
    finished: number;
    canceled: number;
    active_minutes: number;
    paid_amount_minor: number;
  };
  pagination: { current_page: number; per_page: number; total: number; last_page: number };
}

export interface MeetingBookingFilters {
  search: string;
  status: string;
  meeting_type: string;
  from: string;
  to: string;
  page: number;
}

export interface MeetingBookingEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}
