export type JobApplicationStatus = "received" | "shortlisted" | "interview" | "offer" | "accepted" | "rejected" | "withdrawn";
export interface JobApplicationJob { public_id: string; slug: string; title: string; expired: boolean; }
export interface JobApplicant { public_id: string; display_name: string; avatar?: string; portfolio_slug?: string; professional_title?: string; }
export interface JobInterview { public_id: string; scheduled_at: string; duration_minutes: number; mode: "video" | "phone" | "on_site"; location?: string; meeting_url?: string; candidate_note?: string; private_note?: string; status: "scheduled" | "completed" | "cancelled" | "no_show"; created_at: string; }
export interface JobApplication { public_id: string; job: JobApplicationJob; applicant?: JobApplicant; cover_letter?: string; resume_legacy_id?: number; status: JobApplicationStatus; private_notes?: string; version: number; submitted_at: string; updated_at: string; interviews: JobInterview[]; }
export interface JobApplicationContext { job: JobApplicationJob; application?: JobApplication; can_apply: boolean; reason?: "own_job" | "closed" | "already_applied"; }
export interface JobApplicationPage { items: JobApplication[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }
