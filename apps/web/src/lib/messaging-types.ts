export interface MessagingParticipant {
  public_id: string;
  username?: string;
  display_name: string;
  avatar?: string;
  portfolio_slug?: string;
  professional_title?: string;
}

export interface ProfessionalMessageReference {
  public_id: string;
  body: string;
}

export interface ProfessionalMessage {
  public_id: string;
  body: string;
  type: "text" | "system";
  sent_at: string;
  mine: boolean;
  sender?: MessagingParticipant;
  reply_to?: ProfessionalMessageReference;
}

export interface ProfessionalConversation {
  public_id: string;
  title: string;
  avatar?: string;
  last_message?: string;
  updated_at: string;
  unread: number;
  type: "direct" | "group" | "context";
  muted: boolean;
  archived: boolean;
  participants: MessagingParticipant[];
  messages?: ProfessionalMessage[];
  has_more?: boolean;
  next_before?: string;
}

export interface MessagingWorkspaceData {
  conversations: ProfessionalConversation[];
  active_conversation?: ProfessionalConversation;
  unread_total: number;
  next_cursor?: string;
}

export interface MessagingRecipientPage {
  recipients: MessagingParticipant[];
}

export interface MessagingSendResult {
  message: ProfessionalMessage;
  reused: boolean;
}

export interface MessagingEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: Record<string, unknown>;
}
