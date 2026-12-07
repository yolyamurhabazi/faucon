import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { ProfessionalProfileEditor } from "@/components/professional/ProfessionalProfileEditor";
import { getProfessionalProfileEditor, ProfessionalProfileSessionError } from "@/lib/professional-profile-api";

export const dynamic="force-dynamic";
export const metadata:Metadata={title:"Mon portfolio professionnel",robots:{index:false,follow:false}};

export default async function ProfessionalPortfolioPage(){let editor;try{editor=await getProfessionalProfileEditor()}catch(error){if(error instanceof ProfessionalProfileSessionError&&(error.status===401||error.status===403))return <LoginRequired redirect="/panel/professional/portfolio" verification={error.status===403}/>;throw error}return <DiscoveryShell activeModule="professional-portfolio" railIcon="profile-2user" railItems={[{href:"/portfolios",title:"Annuaire des profils",meta:"Découvrir la communauté"},{href:"/panel/professional/projects",title:"Mes projets",meta:"Ajouter des preuves"},{href:"/jobs",title:"Opportunités",meta:"Explorer les emplois"}]} railTitle="Portfolio" searchAction="/portfolios" searchPlaceholder="Rechercher un profil"><ProfessionalProfileEditor initial={editor}/></DiscoveryShell>}
