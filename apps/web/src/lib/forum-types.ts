export interface ForumAuthor {
  public_id: string;
  username?: string;
  display_name: string;
  avatar?: string;
}

export interface ForumMetrics {
  topics: number;
  posts: number;
}

export interface Forum {
  public_id: string;
  slug: string;
  title: string;
  description?: string;
  icon?: string;
  cover?: string;
  closed: boolean;
  metrics: ForumMetrics;
  subforums: Forum[];
  canonical_path: string;
}

export interface ForumViewerState {
  liked: boolean;
  bookmarked: boolean;
  owner: boolean;
}

export interface ForumTopic {
  public_id: string;
  slug: string;
  title: string;
  description: string;
  cover?: string;
  pinned: boolean;
  closed: boolean;
  author: ForumAuthor;
  forum: Forum;
  metrics: { posts: number; likes: number; views: number; participants: number };
  viewer: ForumViewerState;
  created_at: string;
  updated_at: string;
  canonical_path: string;
}

export interface ForumPost {
  public_id: string;
  parent_public_id?: string;
  body: string;
  pinned: boolean;
  likes: number;
  has_attachment: boolean;
  author: ForumAuthor;
  viewer: ForumViewerState;
  created_at: string;
  updated_at: string;
}

export interface ForumPagination {
  current_page: number;
  per_page: number;
  total: number;
  last_page: number;
}

export interface ForumHome {
  forums: Forum[];
  featured_topics: ForumTopic[];
  stats: { forums: number; topics: number; posts: number };
}

export interface ForumTopicDetail {
  topic: ForumTopic;
  posts: ForumPost[];
  pagination: ForumPagination;
}

export interface ForumEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: { api_version?: string; authenticated?: boolean; pagination?: ForumPagination; counts?: { posts?: number; likes?: number } };
}

export type ForumSearchParameters = Record<string, string | string[] | undefined>;
