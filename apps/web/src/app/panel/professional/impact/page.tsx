import type { Metadata } from "next";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { ImpactWorkspace } from "@/components/impact/ImpactWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getImpactWorkspace,ImpactSessionError } from "@/lib/impact-session-api";
export const dynamic="force-dynamic";export const metadata:Metadata={title:"Mes objectifs professionnels",robots:{index:false,follow:false}};
export default async function ImpactPage({searchParams}:{searchParams:Promise<{page?:string}>}){const query=await searchParams;let data;try{data=await getImpactWorkspace(Number(query.page)||1)}catch(error){if(error instanceof ImpactSessionError&&(error.status===401||error.status===403))return <LoginRequired redirect="/panel/professional/impact" verification={error.status===403}/>;throw error}return <DiscoveryShell activeModule="professional-impact" railIcon="status-up" railTitle="Impact professionnel" railItems={[{href:"/panel/professional",title:"Tableau de bord",meta:"Vue professionnelle"},{href:"/panel/professional/portfolio",title:"Portfolio",meta:"Compétences et preuves"},{href:"/jobs",title:"Opportunités",meta:"Emplois compatibles"}]} searchAction="/jobs" searchPlaceholder="Rechercher une opportunité"><ImpactWorkspace initial={data}/></DiscoveryShell>}
