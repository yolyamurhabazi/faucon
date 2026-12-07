export type MeetingDay = "monday" | "tuesday" | "wednesday" | "thursday" | "friday" | "saturday" | "sunday";
export type MeetingSlotType = "all" | "online" | "in_person";

export interface MeetingSettings {
  public_id?: string;
  configured: boolean;
  enabled: boolean;
  currency: string;
  online_amount_minor: number;
  discount_percent?: number;
  in_person: boolean;
  in_person_amount_minor?: number;
  group_meeting: boolean;
  online_group_min_students?: number;
  online_group_max_students?: number;
  online_group_amount_minor?: number;
  in_person_group_min_students?: number;
  in_person_group_max_students?: number;
  in_person_group_amount_minor?: number;
  packages_enabled: boolean;
}

export interface MeetingAvailabilitySlot {
  public_id: string;
  day: MeetingDay;
  meeting_type: MeetingSlotType;
  start_time: string;
  end_time: string;
  time_label: string;
  description?: string;
  created_at: string;
}

export interface MeetingSettingsWorkspaceData {
  settings: MeetingSettings;
  slots: MeetingAvailabilitySlot[];
  summary: { slot_count: number; weekly_minutes: number; online_slots: number; in_person_slots: number };
}

export interface MeetingSettingsMutationResult {
  workspace: MeetingSettingsWorkspaceData;
  reused: boolean;
}

export interface MeetingSettingsEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}
