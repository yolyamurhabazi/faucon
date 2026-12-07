import "server-only";

import type { EcosystemPerson, EcosystemSkill } from "@/lib/ecosystem-api";

export interface JobSalary {
  type: "fixed_amount" | "range" | "negotiable";
  fixed_minor?: number;
  min_minor?: number;
  max_minor?: number;
  currency?: string;
  period: "hour" | "day" | "month" | "year" | "project";
}

export interface ProfessionalJob {
  public_id: string;
  slug: string;
  url: string;
  title: string;
  summary?: string;
  description?: string;
  important_notes?: string;
  seo_description?: string;
  thumbnail?: string;
  cover?: string;
  icon?: string;
  video?: string;
  creator: EcosystemPerson;
  startup?: { public_id: string; slug: string; name: string };
  category?: { public_id: string; title: string };
  employment_type?: { public_id: string; title: string };
  experience_level?: { public_id: string; title: string };
  skills: EcosystemSkill[];
  work_arrangement: "on_site" | "remote" | "hybrid";
  salary: JobSalary;
  company_size?: number;
  hiring_count?: number;
  hiring_end_at?: string;
  expired: boolean;
  country?: string;
  location?: string;
  applications: number;
  created_at: string;
  updated_at: string;
}

export type JobSearchParameters = Record<string, string | string[] | undefined>;
interface Pagination { current_page: number; last_page: number; per_page: number; total: number; }
interface APIResponse<T> { success: boolean; data?: T; error?: { message?: string }; meta?: { pagination?: Pagination }; }
export class JobNotFoundError extends Error {}

const apiBaseURL=(process.env.LMS_API_INTERNAL_URL??"http://localhost:8081").replace(/\/$/,"");
const allowed=["search","skill","category","work_arrangement","payment_type","country","sort","page","per_page"] as const;

function normalizedParameters(source:JobSearchParameters){const parameters=new URLSearchParams();for(const key of allowed){const raw=source[key];const value=Array.isArray(raw)?raw[0]:raw;if(typeof value==="string"&&value.trim())parameters.set(key,value.trim().slice(0,255));}parameters.set("locale","fr");parameters.set("per_page",parameters.get("per_page")??"12");return parameters;}
export async function getJobs(source:JobSearchParameters){const parameters=normalizedParameters(source);const payload=await request<ProfessionalJob[]>(`/api/v3/jobs?${parameters.toString()}`);if(!payload.meta?.pagination)throw new Error("Jobs API omitted pagination metadata");return{items:payload.data??[],pagination:payload.meta.pagination,parameters};}
export async function getJob(identifier:string){const payload=await request<ProfessionalJob>(`/api/v3/jobs/${encodeURIComponent(identifier)}?locale=fr`);if(!payload.data)throw new JobNotFoundError("Job not found");return payload.data;}
async function request<T>(path:string):Promise<APIResponse<T>>{const response=await fetch(`${apiBaseURL}${path}`,{headers:{Accept:"application/json","Accept-Language":"fr"},cache:"no-store",signal:AbortSignal.timeout(5_000)});const payload=await response.json() as APIResponse<T>;if(response.status===404)throw new JobNotFoundError(payload.error?.message??"Job not found");if(!response.ok||!payload.success)throw new Error(payload.error?.message??`Jobs API returned ${response.status}`);return payload;}
