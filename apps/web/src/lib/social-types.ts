export interface SocialAuthor {
  public_id: string;
  username?: string;
  display_name: string;
  avatar?: string;
  portfolio_url?: string;
}

export interface SocialMedia {
  public_id: string;
  type: "image" | "video" | "document" | "link";
  mime_type?: string;
  status: string;
  alt_text?: string;
  caption?: string;
  original_url?: string;
  external_url?: string;
  poster_url?: string;
  hls_url?: string;
  width?: number;
  height?: number;
  duration_seconds?: number;
}

export interface SocialComment {
  public_id: string;
  body: string;
  gif_url?: string;
  reactions_count: number;
  viewer_reaction?: string;
  owner: boolean;
  author: SocialAuthor;
  created_at: string;
  replies: SocialComment[];
}

export interface SocialPost {
  public_id: string;
  type: string;
  body?: string;
  language: string;
  visibility: string;
  comments_enabled: boolean;
  lifecycle_status: string;
  published_at: string;
  edited_at?: string;
  url: string;
  author: SocialAuthor;
  media: SocialMedia[];
  counts: { reactions: number; comments: number; views: number; shares: number };
  viewer: { reaction?: string; bookmarked: boolean; owner: boolean };
  comments: SocialComment[];
}

export interface SocialStory {
  public_id: string;
  caption?: string;
  media_type: "image" | "video";
  media_url: string;
  views: number;
  expires_at: string;
  author: SocialAuthor;
  owner: boolean;
}

export interface SocialFeedData {
  tab: string;
  posts: SocialPost[];
  stories: SocialStory[];
  next_cursor?: string;
  has_more: boolean;
  last_event_id: number;
}

export interface SocialEnvelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
  meta?: { authenticated?: boolean; last_event_id?: number; counts?: Record<string, number>; reused?: boolean };
}

export interface SocialInitialData {
  feed: SocialFeedData;
  authenticated: boolean;
}
