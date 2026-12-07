import "server-only";
import { cookies,headers } from "next/headers";
import type { ImpactEnvelope,ImpactGoal,ImpactWorkspaceData } from "@/lib/impact-types";

export class ImpactSessionError extends Error { constructor(public readonly status:number,message:string){super(message)} }
const api=(process.env.LMS_API_INTERNAL_URL??"http://localhost:8081").replace(/\/$/,"");

export async function getImpactWorkspace(page=1):Promise<ImpactWorkspaceData>{return request<ImpactWorkspaceData>(`/api/v3/me/impact/goals?page=${page}&per_page=10`)}
export async function getImpactGoal(goalID:string):Promise<ImpactGoal>{return request<ImpactGoal>(`/api/v3/me/impact/goals/${encodeURIComponent(goalID)}`)}
async function request<T>(path:string):Promise<T>{const cookieStore=await cookies(),requestHeaders=await headers();const response=await fetch(`${api}${path}`,{headers:{Accept:"application/json",Cookie:cookieStore.toString(),"Accept-Language":requestHeaders.get("accept-language")??"fr"},cache:"no-store",signal:AbortSignal.timeout(10_000)});const payload=await response.json() as ImpactEnvelope<T>;if(!response.ok||!payload.success||payload.data===undefined)throw new ImpactSessionError(response.status,payload.error?.message??"L’espace Objectif est temporairement indisponible.");return payload.data}
