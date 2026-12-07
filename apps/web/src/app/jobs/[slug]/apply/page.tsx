import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { JobApplicationWorkspace } from "@/components/career/JobApplicationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CareerSessionError, getJobApplicationContext } from "@/lib/career-session-api";

interface PageProps{params:Promise<{slug:string}>}
export const dynamic="force-dynamic";
export const metadata:Metadata={title:"Postuler",robots:{index:false,follow:false}};
export default async function ApplyPage({params}:PageProps){const{slug}=await params;let context;try{context=await getJobApplicationContext(slug);}catch(error){if(error instanceof CareerSessionError&&(error.status===401||error.status===403))return <LoginRequired redirect={`/jobs/${slug}/apply`} verification={error.status===403}/>;if(error instanceof CareerSessionError&&error.status===404)notFound();throw error;}return <DiscoveryShell activeModule="ecosystem" railIcon="briefcase" railItems={[{href:"/panel/jobs/applications",title:"Mes candidatures",meta:"Suivre les étapes"},{href:"/jobs",title:"Autres emplois",meta:"Explorer les opportunités"}]} railTitle="Votre carrière" searchAction="/jobs" searchPlaceholder="Rechercher un emploi"><JobApplicationWorkspace initial={context}/></DiscoveryShell>}
