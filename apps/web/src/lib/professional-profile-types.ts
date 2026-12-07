export interface ProfessionalProfileEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code: string; message: string };
}

export interface EditablePortfolio {
  exists: boolean;
  public_id?: string;
  slug: string;
  public_url?: string;
  qr_path?: string;
  professional_title?: string;
  summary?: string;
  availability: "unavailable" | "open_to_work" | "open_to_freelance" | "open_to_both";
  location?: string;
  preferred_work_arrangement?: "" | "on_site" | "remote" | "hybrid";
  preferred_currency?: string;
  is_public: boolean;
  analytics_consent: boolean;
}

export interface ManagedPortfolioSkill {
  public_id: string;
  slug: string;
  title: string;
  level: number;
  progress: number;
  status: string;
  visible: boolean;
  evidence_count: number;
  verified: boolean;
}

export interface PortfolioSkillCatalogItem { public_id: string; slug: string; title: string; category?: string }

export interface ProfessionalProfileEditorData {
  profile: EditablePortfolio;
  skills: ManagedPortfolioSkill[];
  skill_catalog: PortfolioSkillCatalogItem[];
  can_manage_skills: boolean;
}

export interface ProfileEditorMutation { kind: "profile" | "skill"; public_id: string; status: string; reused: boolean }
