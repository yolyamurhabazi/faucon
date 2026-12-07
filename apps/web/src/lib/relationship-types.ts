export interface ProfessionalNetworkPerson {
  public_id: string;
  username?: string;
  display_name: string;
  avatar?: string;
  profile_slug?: string;
  professional_title?: string;
  contact_verified: boolean;
}

export interface ProfessionalRelationship {
  public_id: string;
  status: "pending" | "accepted" | "declined" | "withdrawn" | "blocked";
  person: ProfessionalNetworkPerson;
  created_at: string;
}

export interface ProfessionalNetworkWorkspaceData {
  incoming: ProfessionalRelationship[];
  outgoing: ProfessionalRelationship[];
  connections: ProfessionalRelationship[];
  following: ProfessionalRelationship[];
  blocked: ProfessionalRelationship[];
  suggestions: ProfessionalNetworkPerson[];
  counts: { connections: number; incoming: number; outgoing: number; following: number; blocked: number };
}

export interface ProfessionalRelationshipAction {
  public_id?: string;
  status?: string;
  active: boolean;
  created?: boolean;
  reused: boolean;
}

export interface RelationshipEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: Record<string, unknown>;
}
