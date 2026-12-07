import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { RecruiterApplicationsWorkspace } from "@/components/career/RecruiterApplicationsWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CareerSessionError, getRecruiterJobApplications } from "@/lib/career-session-api";

interface PageProps{params:Promise<{identifier:string}>;searchParams:Promise<Record<string,string|string[]|undefined>>}
export const dynamic="force-dynamic";
export const metadata:Metadata={title:"Pipeline de recrutement",robots:{index:false,follow:false}};
export default async function RecruiterApplicationsPage({params,searchParams}:PageProps){const{identifier}=await params;let page;try{page=await getRecruiterJobApplications(identifier,await searchParams);}catch(error){if(error instanceof CareerSessionError&&(error.status===401||error.status===403))return <LoginRequired redirect={`/panel/jobs/${identifier}/applications`} verification={error.status===403}/>;if(error instanceof CareerSessionError&&error.status===404)notFound();throw error;}return <DiscoveryShell activeModule="ecosystem" railIcon="people" railItems={[{href:`/jobs/${identifier}`,title:"Voir l’offre publique",meta:"Contrôler la présentation"},{href:"/jobs",title:"Catalogue des emplois",meta:"Toutes les opportunités"}]} railTitle="Recrutement" searchAction="/jobs" searchPlaceholder="Rechercher un emploi"><RecruiterApplicationsWorkspace identifier={identifier} initial={page}/></DiscoveryShell>}
