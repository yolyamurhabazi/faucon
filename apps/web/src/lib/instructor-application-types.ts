export type InstructorApplicationStatus = "draft" | "pending" | "pending_pay_package" | "changes_requested" | "accepted" | "rejected" | "withdrawn";
export type InstructorRequestedRole = "teacher" | "organization";
export type InstructorDocumentPurpose = "identity_scan" | "certificate";

export interface InstructorApplicationCategory {
  public_id: string;
  parent_id?: string;
  slug: string;
  title: string;
}

export interface InstructorApplicationFile {
  public_id: string;
  purpose: InstructorDocumentPurpose;
  original_name: string;
  mime_type: string;
  extension: string;
  size_bytes: number;
  scan_status: "not_configured" | "pending" | "clean" | "infected" | "failed";
  created_at: string;
}

export interface InstructorApplication {
  public_id: string;
  requested_role: InstructorRequestedRole;
  description?: string;
  status: InstructorApplicationStatus;
  category_ids: string[];
  files: InstructorApplicationFile[];
  submitted_at?: string;
  review_note?: string;
  created_at: string;
  updated_at: string;
}

export interface InstructorRegistrationPackage {
  public_id: string;
  audience: "instructors" | "organizations";
  title: string;
  description?: string;
  duration_days: number;
  price_minor: number;
  currency: string;
  icon?: string;
  limits: Record<string, unknown>;
}

export interface InstructorApplicationWorkspaceData {
  application: InstructorApplication | null;
  categories: InstructorApplicationCategory[];
  packages: InstructorRegistrationPackage[];
  packages_enabled: boolean;
  file_policy: {
    maximum_bytes: number;
    extensions: string[];
    identity_required: boolean;
    certificate_required: boolean;
  };
}

export interface InstructorApplicationMutation {
  application: InstructorApplication;
  reused: boolean;
}

export interface InstructorApplicationEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}
