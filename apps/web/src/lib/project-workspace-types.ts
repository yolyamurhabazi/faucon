export interface ManagedProject {
  public_id: string;
  slug: string;
  title: string;
  summary?: string;
  description?: string;
  cover_image?: string;
  demo_url?: string;
  repository_url?: string;
  visibility: "public" | "connections" | "members" | "private";
  status: "draft" | "published" | "archived";
  looking_for_collaborators: boolean;
  public_url: string;
  created_at: string;
  updated_at: string;
}

export interface ProjectPagination {
  current_page: number;
  last_page: number;
  per_page: number;
  total: number;
}

export interface ProjectWorkspaceData {
  projects: ManagedProject[];
  pagination: ProjectPagination;
}

export interface ProjectEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: { pagination?: ProjectPagination };
}
