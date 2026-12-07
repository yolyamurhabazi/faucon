export interface StartupWorkspaceEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code: string; message: string };
}

export interface ManagedStartupMember {
  public_id: string;
  name: string;
  avatar?: string;
  role: "owner" | "admin" | "editor" | "recruiter" | "finance" | "member";
  title?: string;
  status: "invited" | "active" | "declined";
}

export interface ManagedStartupMilestone {
  public_id: string;
  title: string;
  description?: string;
  target_date?: string;
  completed_at?: string;
  status: "planned" | "in_progress" | "completed" | "blocked";
}

export interface ManagedStartup {
  public_id: string;
  slug: string;
  name: string;
  tagline?: string;
  pitch?: string;
  sector?: string;
  stage: "idea" | "prototype" | "mvp" | "early" | "growth" | "scale";
  country?: string;
  website?: string;
  logo?: string;
  cover?: string;
  status: "draft" | "published" | "pending" | "suspended";
  role: ManagedStartupMember["role"];
  membership_status: ManagedStartupMember["status"];
  can_manage_members: boolean;
  can_manage_content: boolean;
  public_url: string;
  members: ManagedStartupMember[];
  milestones: ManagedStartupMilestone[];
  projects_count: number;
  open_jobs_count: number;
  created_at: string;
  updated_at: string;
}

export interface StartupWorkspaceData {
  startups: ManagedStartup[];
  invitations: ManagedStartup[];
  programs: IncubationProgram[];
  mentorship_sessions: MentorshipSession[];
  can_create_programs: boolean;
}

export interface IncubationApplication {
  public_id: string;
  startup_id: string;
  startup_name: string;
  motivation?: string;
  status: "submitted" | "shortlisted" | "accepted" | "rejected" | "withdrawn";
}

export interface IncubationProgram {
  public_id: string;
  slug: string;
  title: string;
  description?: string;
  organization_id: string;
  organization_name: string;
  applications_open_at?: string;
  applications_close_at?: string;
  starts_at?: string;
  ends_at?: string;
  capacity?: number;
  status: "open" | "active";
  applications_count: number;
  my_applications: IncubationApplication[];
  applications: IncubationApplication[];
  can_manage: boolean;
}

export interface MentorshipSession {
  public_id: string;
  program_id?: string;
  program_title?: string;
  startup_id: string;
  startup_name: string;
  mentor_id: string;
  mentor_name: string;
  created_by_id: string;
  created_by_name: string;
  scheduled_at: string;
  duration_minutes: number;
  meeting_link?: string;
  agenda?: string;
  notes?: string;
  status: "scheduled" | "completed" | "canceled";
  can_manage: boolean;
}

export interface StartupMutation {
  kind: "startup" | "invitation" | "milestone" | "program" | "application" | "mentorship";
  public_id: string;
  status: string;
  reused: boolean;
}
