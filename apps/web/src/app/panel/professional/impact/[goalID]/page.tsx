import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { ImpactGoalDetail } from "@/components/impact/ImpactGoalDetail";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getImpactGoal,ImpactSessionError } from "@/lib/impact-session-api";
export const dynamic="force-dynamic";export const metadata:Metadata={title:"Objectif professionnel",robots:{index:false,follow:false}};
export default async function ImpactGoalPage({params}:{params:Promise<{goalID:string}>}){const {goalID}=await params;let goal;try{goal=await getImpactGoal(goalID)}catch(error){if(error instanceof ImpactSessionError){if(error.status===404)notFound();if(error.status===401||error.status===403)return <LoginRequired redirect={`/panel/professional/impact/${goalID}`} verification={error.status===403}/>}throw error}return <DiscoveryShell activeModule="professional-impact" railIcon="flag" railTitle="Objectif actif" railItems={[{href:"/panel/professional/impact",title:"Tous mes objectifs",meta:`${goal.progress}% de progression`},{href:"/panel/professional/portfolio",title:"Mes preuves",meta:`${goal.evidence_options.length} disponible${goal.evidence_options.length>1?"s":""}`},{href:"/jobs",title:"Emplois",meta:"Explorer les opportunités"}]} searchAction="/jobs" searchPlaceholder="Rechercher une opportunité"><ImpactGoalDetail initial={goal}/></DiscoveryShell>}
