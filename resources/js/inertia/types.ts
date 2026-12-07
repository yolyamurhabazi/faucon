export interface FrontendPageProps {
    auth: {
        username: string | null;
        name: string;
        avatar: string;
    } | null;
    locale: string;
    direction: 'ltr' | 'rtl';
    theme: string;
    permissions: Record<string, boolean>;
    features: Record<string, boolean>;
    realtime: { enabled: boolean; pollingSeconds: number } | null;
    flash: { success?: string | null; toast?: unknown } | null;
    errors: Record<string, string>;
}

export interface AnalyticsPost {
    publicId: string;
    excerpt: string;
    url: string;
    impressions: number;
    videoViews: number;
    watchSeconds: number;
    reactions: number;
    comments: number;
    shares: number;
}

export interface AnalyticsLabels {
    title: string;
    period: string;
    from: string;
    to: string;
    apply: string;
    posts: string;
    impressions: string;
    uniqueReach: string;
    videoViews: string;
    watchTime: string;
    averageWatchTime: string;
    completionRate: string;
    engagementRate: string;
    retention: string;
    sources: string;
    noAnalytics: string;
    publication: string;
    reactions: string;
    comments: string;
    shares: string;
}

export interface ConversationParticipant { username:string;name:string;avatar:string;profileUrl?:string|null;professionalTitle?:string|null; }
export interface ConversationSummary { publicId:string;title:string;avatar:string;lastMessage?:string|null;updatedAt?:string|null;unread:number;type:'direct'|'group'|'context';muted:boolean;archived:boolean;participants:ConversationParticipant[]; }
export interface ConversationMessage { publicId:string;body:string;type:string;sentAt:string;mine:boolean;sender?:{username:string;name:string;avatar:string}|null;replyTo?:{publicId:string;body:string}|null; }
export interface ConversationDetail extends ConversationSummary { messages:ConversationMessage[];hasMore:boolean;nextBefore?:string|null; }
export interface MessagingWorkspaceData { conversations:ConversationSummary[];activeConversation:ConversationDetail|null;unreadTotal:number;nextCursor?:string|null; }
export interface MessageRecipient { username:string;name:string;avatar:string;professionalTitle?:string|null; }
export interface ProjectDto { publicId:string;slug:string;title:string;summary?:string|null;description?:string|null;coverImage?:string|null;demoUrl?:string|null;repositoryUrl?:string|null;visibility:string;status:string;lookingForCollaborators:boolean;publicUrl:string;createdAt?:string|null; }
export interface PageDto<T> { data:T[];currentPage:number;lastPage:number;total:number;previousUrl?:string|null;nextUrl?:string|null; }
export interface MissionDto { publicId:string;title:string;description:string;client:{name?:string|null};mine:boolean;budgetMin?:string|null;budgetMax?:string|null;currency:string;budgetType:string;visibility:string;status:string;deadline?:string|null;proposalsCount:number; }
export interface ServiceDto { publicId:string;title:string;description:string;status:string;packages:Array<{tier:string;title:string;price:string;currency:string;deliveryDays:number;revisions:number}>; }
export interface ProposalDto { publicId:string;status:string;amount:string;currency:string;deliveryDays:number;coverLetter:string;mission?:{publicId:string;title:string}|null; }
export interface MilestoneDto { publicId:string;title:string;description?:string|null;amount:string;status:string;dueDate?:string|null;submittedAt?:string|null;approvedAt?:string|null; }
export interface ContractDto { publicId:string;status:string;currency:string;total:string;client:{name?:string|null};freelancer:{name?:string|null};viewerRole:'client'|'freelancer';subject?:string|null;milestones:MilestoneDto[]; }
