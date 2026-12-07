import "server-only";

import { cookies, headers } from "next/headers";

import type { JobApplication, JobApplicationContext, JobApplicationPage } from "@/lib/career-types";
export type { JobApplication, JobApplicationContext, JobApplicationPage } from "@/lib/career-types";
interface Envelope<T> { success: boolean; data?: T; error?: { code?: string; message?: string }; meta?: { pagination?: JobApplicationPage["pagination"] }; }

export class CareerSessionError extends Error { constructor(public readonly status: number, message: string) { super(message); } }

const apiBaseURL=(process.env.LMS_API_INTERNAL_URL??"http://localhost:8081").replace(/\/$/,"");

export async function getJobApplicationContext(identifier:string):Promise<JobApplicationContext>{
  return request<JobApplicationContext>(`/api/v3/me/jobs/${encodeURIComponent(identifier)}/application?locale=fr`);
}

export async function getMyJobApplications(filters:Record<string,string|string[]|undefined>={}):Promise<JobApplicationPage>{
  return pageRequest("/api/v3/me/job-applications",filters);
}

export async function getRecruiterJobApplications(identifier:string,filters:Record<string,string|string[]|undefined>={}):Promise<JobApplicationPage>{
  return pageRequest(`/api/v3/recruiter/jobs/${encodeURIComponent(identifier)}/applications`,filters);
}

async function pageRequest(path:string,filters:Record<string,string|string[]|undefined>):Promise<JobApplicationPage>{
  const query=new URLSearchParams({locale:"fr",per_page:"12"});
  for(const key of ["status","search","page"]){const raw=filters[key];const value=Array.isArray(raw)?raw[0]:raw;if(value?.trim())query.set(key,value.trim().slice(0,255));}
  const cookieStore=await cookies();const requestHeaders=await headers();
  const response=await fetch(`${apiBaseURL}${path}?${query}`,{headers:{Accept:"application/json",Cookie:cookieStore.toString(),"Accept-Language":requestHeaders.get("accept-language")??"fr"},cache:"no-store",signal:AbortSignal.timeout(10_000)});
  const payload=await response.json() as Envelope<JobApplication[]>;
  if(!response.ok||!payload.success||!payload.data||!payload.meta?.pagination)throw new CareerSessionError(response.status,payload.error?.message??"Candidatures indisponibles");
  return{items:payload.data,pagination:payload.meta.pagination};
}

async function request<T>(path:string):Promise<T>{
  const cookieStore=await cookies();const requestHeaders=await headers();
  const response=await fetch(`${apiBaseURL}${path}`,{headers:{Accept:"application/json",Cookie:cookieStore.toString(),"Accept-Language":requestHeaders.get("accept-language")??"fr"},cache:"no-store",signal:AbortSignal.timeout(10_000)});
  const payload=await response.json() as Envelope<T>;
  if(!response.ok||!payload.success||!payload.data)throw new CareerSessionError(response.status,payload.error?.message??"Espace carrière indisponible");
  return payload.data;
}
