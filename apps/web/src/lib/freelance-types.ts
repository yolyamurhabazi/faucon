export interface FreelanceMoney { minor: number; currency: string; formatted: string }
export interface FreelanceParty { public_id: string; name: string; avatar_path?: string }
export interface FreelanceMission {
  public_id: string; slug: string; title: string; description: string; client: FreelanceParty; mine: boolean;
  budget_min?: FreelanceMoney; budget_max?: FreelanceMoney; budget_type: "fixed" | "hourly" | "negotiable";
  deadline?: string; visibility: "public" | "connections" | "invited"; status: string; proposals_count: number; created_at: string;
}
export interface FreelanceServicePackage { public_id: string; tier: "basic" | "standard" | "premium"; title: string; description?: string; price: FreelanceMoney; delivery_days: number; revisions: number; deliverables: string[] }
export interface FreelanceService { public_id: string; slug: string; title: string; description: string; cover_path?: string; status: string; packages: FreelanceServicePackage[]; created_at: string }
export interface FreelanceProposal { public_id: string; mission: { public_id: string; title: string }; freelancer?: FreelanceParty; amount: FreelanceMoney; delivery_days: number; cover_letter: string; status: string; created_at: string }
export interface FreelanceMilestone { public_id: string; title: string; description?: string; amount: FreelanceMoney; due_date?: string; status: string; delivery_note?: string; delivery_url?: string; submitted_at?: string; approved_at?: string }
export interface FreelanceContract { public_id: string; status: string; total: FreelanceMoney; client: FreelanceParty; freelancer: FreelanceParty; viewer_role: "client" | "freelancer"; subject: string; milestones: FreelanceMilestone[]; created_at: string }
export interface FreelanceWorkspaceData {
  missions: FreelanceMission[];
  pagination: { current_page: number; last_page: number; per_page: number; total: number };
  my_missions: FreelanceMission[]; my_services: FreelanceService[]; my_proposals: FreelanceProposal[];
  received_proposals: FreelanceProposal[]; contracts: FreelanceContract[];
}
export interface FreelanceMutation { kind: "mission" | "service" | "proposal" | "contract" | "milestone"; public_id: string; status?: string; reused: boolean }
export interface FreelanceEnvelope<T> { success: boolean; data?: T; error?: { code: string; message: string }; meta?: Record<string, unknown> }
