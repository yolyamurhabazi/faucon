import type { Metadata } from "next";

import { MyApplicationsWorkspace } from "@/components/career/MyApplicationsWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { CareerSessionError, getMyJobApplications } from "@/lib/career-session-api";

interface PageProps{searchParams:Promise<Record<string,string|string[]|undefined>>}
export const dynamic="force-dynamic";
export const metadata:Metadata={title:"Mes candidatures",robots:{index:false,follow:false}};
export default async function MyApplicationsPage({searchParams}:PageProps){let page;try{page=await getMyJobApplications(await searchParams);}catch(error){if(error instanceof CareerSessionError&&(error.status===401||error.status===403))return <LoginRequired redirect="/panel/jobs/applications" verification={error.status===403}/>;throw error;}return <DiscoveryShell activeModule="ecosystem" railIcon="briefcase" railItems={[{href:"/jobs",title:"Emplois ouverts",meta:"Découvrir les offres"},{href:"/portfolios",title:"Votre portfolio",meta:"Présenter vos preuves"}]} railTitle="Carrière" searchAction="/jobs" searchPlaceholder="Rechercher un emploi"><MyApplicationsWorkspace initial={page}/></DiscoveryShell>}
