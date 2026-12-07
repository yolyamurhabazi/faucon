import "server-only";

import { cookies, headers } from "next/headers";

export interface ResearchSubject { public_id:string; slug:string; title:string; description?:string; records_count:number; is_primary?:boolean }
export interface ResearchAffiliation { name:string; department?:string; country?:string; ror_id?:string }
export interface ResearchContributor { public_id?:string; display_name:string; given_name?:string; family_name?:string; role:string; orcid?:string; orcid_verified?:boolean; is_corresponding:boolean; affiliations:ResearchAffiliation[] }
export interface ResearchIdentifier { scheme:string; value:string; verified?:boolean; resolver_url?:string }
export interface ResearchLicense { code:string; label?:string; url:string }
export interface ManagedResearchFile { public_id:string;role:"primary"|"supplementary"|"data";name:string;mime_type:string;size_bytes:number;access_level:"inherit"|"public"|"authenticated"|"embargo"|"private";embargo_until?:string|null;scan_status:string;download_count?:number }
export type ResearchStatus="draft"|"submitted"|"changes_requested"|"published"|"rejected"|"withdrawn"|"retracted";
export interface ManagedResearchRecord {
  public_id:string;slug:string;url:string;type:string;title:string;abstract:string;description:string;methodology:string;results:string;limitations:string;context:string;
  language:string;status:ResearchStatus;publication_claim:string;access_level:string;license:ResearchLicense;publication_date:string;published_at?:string|null;
  subjects:ResearchSubject[];keywords:string[];contributors:ResearchContributor[];identifiers:ResearchIdentifier[];journal:{title:string;volume:string;issue:string;pages:string};
  publisher:string;edition:string;institution:string;degree:string;conference_name:string;country:string;external_url:string;rights_confirmed:boolean;
  embargo_until?:string|null;reviewer_message:string;files:ManagedResearchFile[];can_edit:boolean;can_submit:boolean;editor_path:string;public_path:string;submitted_at?:string|null;reviewed_at?:string|null;created_at:string;updated_at:string;
}
export interface ResearchAuthoringOptions { subjects:ResearchSubject[];types:string[];languages:string[];access_levels:string[];publication_claims:string[];contributor_roles:string[];identifier_schemes:string[];licenses:ResearchLicense[] }
export interface ManagedResearchPage {items:ManagedResearchRecord[];pagination:{total:number;current_page:number;last_page:number;per_page:number}}
export interface ResearchCommunityReport {public_id:string;target_type:"record"|"comment";target_public_id:string;record_public_id:string;record_slug:string;record_title:string;target_excerpt?:string;reporter_name:string;reason:string;details?:string;risk_score:number;status:"open"|"reviewing"|"resolved"|"dismissed"|"appealed";created_at:string;updated_at:string}
export interface ResearchCommunityReportPage {items:ResearchCommunityReport[];pagination:ManagedResearchPage["pagination"]}
interface Envelope<T>{success:boolean;data?:T;error?:{message?:string};meta?:{pagination?:ManagedResearchPage["pagination"]}}
export class ResearchManagementError extends Error{constructor(public readonly status:number,message:string){super(message)}}
const apiBaseURL=(process.env.LMS_API_INTERNAL_URL??"http://localhost:8081").replace(/\/$/,"");

export async function getManagedResearch(filters:{status?:string;search?:string;page?:number}={}):Promise<ManagedResearchPage>{const query=new URLSearchParams({status:filters.status??"",search:filters.search??"",page:String(filters.page??1),per_page:"12",locale:"fr"});const payload=await request<ManagedResearchRecord[]>(`/api/v3/me/research?${query}`);return{items:payload.data??[],pagination:payload.meta?.pagination??{total:0,current_page:1,last_page:1,per_page:12}}}
export async function getResearchAuthoringOptions(){return requireData(await request<ResearchAuthoringOptions>("/api/v3/me/research/options?locale=fr"))}
export async function getManagedResearchRecord(identifier:string){return requireData(await request<ManagedResearchRecord>(`/api/v3/me/research/${encodeURIComponent(identifier)}/editor?locale=fr`))}
export async function getResearchModeration(filters:{status?:string;search?:string;page?:number}={}):Promise<ManagedResearchPage>{const query=new URLSearchParams({status:filters.status??"submitted",search:filters.search??"",page:String(filters.page??1),per_page:"12",locale:"fr"});const payload=await request<ManagedResearchRecord[]>(`/api/v3/admin/research/moderation?${query}`);return{items:payload.data??[],pagination:payload.meta?.pagination??{total:0,current_page:1,last_page:1,per_page:12}}}
export async function getResearchCommunityReports(filters:{status?:string;search?:string;page?:number}={}):Promise<ResearchCommunityReportPage>{const query=new URLSearchParams({status:filters.status??"open",search:filters.search??"",page:String(filters.page??1),per_page:"12",locale:"fr"});const payload=await request<ResearchCommunityReport[]>(`/api/v3/admin/research/reports?${query}`);return{items:payload.data??[],pagination:payload.meta?.pagination??{total:0,current_page:1,last_page:1,per_page:12}}}
async function request<T>(path:string):Promise<Envelope<T>>{const cookieStore=await cookies(),requestHeaders=await headers();const response=await fetch(`${apiBaseURL}${path}`,{headers:{Accept:"application/json",Cookie:cookieStore.toString(),"Accept-Language":requestHeaders.get("accept-language")??"fr"},cache:"no-store",signal:AbortSignal.timeout(10_000)});const payload=await response.json() as Envelope<T>;if(!response.ok||!payload.success)throw new ResearchManagementError(response.status,payload.error?.message??"La gestion des publications est indisponible.");return payload}
function requireData<T>(payload:Envelope<T>):T{if(!payload.data)throw new ResearchManagementError(502,"La réponse éditoriale est incomplète.");return payload.data}
