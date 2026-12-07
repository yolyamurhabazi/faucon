export interface ProfessionalDashboardEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code: string; message: string };
}

export interface DashboardSkill {
  public_id: string;
  slug: string;
  title: string;
  level: number;
  progress: number;
  status: string;
  evidence_count: number;
  verified: boolean;
}

export interface DashboardProject {
  public_id: string;
  slug: string;
  title: string;
  summary?: string;
  status: string;
  visibility: string;
  looking_for_collaborators: boolean;
  url: string;
}

export interface DashboardJobSuggestion {
  public_id: string;
  slug: string;
  title: string;
  work_arrangement: string;
  country?: string;
  skill_score: number;
  matched_skills: number;
  required_skills: number;
  url: string;
}

export interface ProfessionalDashboardData {
  account: { public_id: string; display_name: string; avatar?: string; contact_verified: boolean };
  profile: {
    exists: boolean;
    public_id?: string;
    slug?: string;
    url?: string;
    professional_title?: string;
    summary?: string;
    availability: string;
    location?: string;
    completion: number;
    checklist: Record<"profile" | "title" | "summary" | "availability" | "location" | "skill" | "avatar", boolean>;
  };
  counts: Record<"skills" | "verified_evidence" | "certificates" | "projects" | "applications" | "missions" | "services" | "contracts" | "startups" | "posts" | "unread_messages", number>;
  pending_actions: { proposals_to_review: number; contracts_to_accept: number; milestones_to_review: number };
  application_stats: Array<{ status: string; count: number }>;
  skills: DashboardSkill[];
  projects: DashboardProject[];
  job_suggestions: DashboardJobSuggestion[];
}
