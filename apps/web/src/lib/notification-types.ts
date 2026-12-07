export interface NotificationResource {
  type?: string;
  public_id?: string;
}

export interface AccountNotification {
  public_id: string;
  category: string;
  title: string;
  body: string;
  action_url?: string;
  resource: NotificationResource;
  data: Record<string, unknown>;
  read: boolean;
  created_at: string;
}

export interface NotificationPagination {
  current_page: number;
  per_page: number;
  total: number;
  last_page: number;
}

export interface NotificationPage {
  items: AccountNotification[];
  pagination: NotificationPagination;
  unread: number;
}

export interface NotificationEnvelope<T> {
  success: boolean;
  data?: T;
  meta?: {
    api_version?: string;
    pagination?: NotificationPagination;
    unread?: number;
  };
  error?: { code?: string; message?: string };
}
