export type MeetingPackageDurationUnit = "day" | "week" | "month" | "year";

export interface MeetingPackage {
  public_id: string;
  title: string;
  locale: string;
  icon_url?: string;
  duration_quantity: number;
  duration_unit: MeetingPackageDurationUnit;
  session_count: number;
  session_duration_minutes: number;
  currency: string;
  price_minor?: number;
  discount_percent?: number;
  discounted_price_minor?: number;
  enabled: boolean;
  sales_count: number;
  created_at: string;
  updated_at: string;
}

export interface MeetingPackageWorkspaceData {
  items: MeetingPackage[];
  summary: { total: number; enabled: number; total_sales: number; total_sessions: number };
}

export interface MeetingPackageMutationResult {
  package?: MeetingPackage;
  deleted?: boolean;
  reused: boolean;
}

export interface MeetingPackageInput {
  locale: string;
  title: string;
  icon_path: string;
  duration_quantity: number;
  duration_unit: MeetingPackageDurationUnit;
  session_count: number;
  session_duration_minutes: number;
  currency: string;
  price_minor: number | null;
  discount_percent: number | null;
  enabled: boolean;
}

export interface MeetingPackageEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code: string; message: string };
}

export type MeetingPackageSalesView = "sold" | "purchased";
export interface MeetingPackageSalesFilters { search: string; status: string; package_id: string; from: string; to: string; sort: string; page: number }
export interface MeetingPackageCounterpart { public_id: string; name: string; avatar_url?: string; profile_url?: string }
export interface MeetingPackageSale {
  public_id: string; package_public_id: string; package_title: string; counterpart: MeetingPackageCounterpart;
  session_count: number; finished_sessions: number; scheduled_sessions: number; unscheduled_sessions: number;
  session_duration_minutes: number; currency: string; paid_amount_minor?: number; paid_at: string; expires_at: string;
  status: "open" | "finished"; sessions_url: string;
}
export interface MeetingPackageSalesWorkspaceData {
  view: MeetingPackageSalesView;
  items: MeetingPackageSale[];
  summary: { total: number; open: number; finished: number; paid_total_minor: number; currency: string; total_duration_minutes: number };
  page: { current: number; per_page: number; total: number; last: number };
}

export interface MeetingPackageSessionCapabilities {
  can_schedule: boolean;
  can_configure_access: boolean;
  can_join: boolean;
  can_finish: boolean;
}

export interface MeetingPackageSession {
  public_id: string;
  sequence_number: number;
  scheduled_at?: string;
  duration_minutes: number;
  provider?: string;
  status: "draft" | "active" | "inactive" | "finished" | "canceled";
  access_configured: boolean;
  finished_at?: string;
  capabilities: MeetingPackageSessionCapabilities;
}

export interface MeetingPackageSessionWorkspaceData {
  view: MeetingPackageSalesView;
  sale: MeetingPackageSale;
  sessions: MeetingPackageSession[];
  server_time: string;
}

export interface MeetingPackageSessionAccess {
  session_public_id: string;
  link: string;
  password?: string;
  configured_at: string;
}

export interface MeetingPackageSessionMutationResult {
  session: MeetingPackageSession;
  reused: boolean;
}
