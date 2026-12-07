export interface SocialUser { name: string; username?: string; headline?: string | null; avatar: string; portfolio_url?: string | null; profile_public_id?: string | null; }
export interface SocialComment { public_id: string; body: string; gif_url?: string | null; reactions_count: number; viewer_reaction?: string | null; owner?: boolean; author: SocialUser; created_at: string; replies: SocialComment[]; }
export interface SocialMedia { public_id: string; type: 'image' | 'video' | 'document' | 'link'; mime_type?: string; original_name?: string; status: string; alt_text?: string | null; caption?: string | null; original_url?: string | null; external_url?: string | null; poster_url?: string | null; hls_url?: string | null; }
export interface SocialPost {
    public_id: string; type: string; body?: string | null; language?: string; visibility: string; comments_enabled: boolean;
    lifecycle_status: string; published_at: string; edited_at?: string | null; url: string; author: SocialUser;
    publisher?: { type: string; public_id: string; name: string } | null; hashtags: Array<{slug:string;label:string}>;
    skills: Array<{public_id:string;slug:string;title:string}>; media: SocialMedia[];
    poll?: Array<{public_id:string;label:string;votes_count:number}> | null;
    counts: { reactions:number; comments:number; views:number; shares:number };
    viewer: { reaction?: string | null; bookmarked:boolean; owner:boolean; following_author:boolean; preference?:string|null };
    comments: SocialComment[]; repost_of?: {public_id:string;body?:string|null;author:SocialUser;url:string};
}
export interface Story { publicId:string;caption?:string|null;mediaType:'image'|'video';mediaUrl:string;views:number;expiresAt?:string|null;author:{name:string;avatar:string};owner:boolean; }
export interface HomeFeedData {
    tab:string;lastEventId:number;posts:SocialPost[];nextCursor?:string|null;hasMore:boolean;stories:Story[];
    discovery:Array<{type:string;icon:string;title:string;hint:string;url:string;items:Array<{title:string;summary?:string|null;meta?:string|null;url:string}>}>;
    publisherOptions:Array<{type:string;publicId:string;label:string}>;skills:Array<{publicId:string;title:string}>;
    viewer:{name:string;avatar:string}|null;labels:Record<string,string>;
    endpoints:{feed:string;events:string;createPost:string;login:string};
}
export interface PostDetailData {
    post: SocialPost;
    viewer: {name:string;avatar:string}|null;
    labels: Record<string,string>;
    loginUrl: string;
}
