import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { JobWorkspace } from "@/components/career/JobWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { getJob,JobNotFoundError } from "@/lib/career-api";

export const dynamic="force-dynamic";interface PageProps{params:Promise<{slug:string}>}
export async function generateMetadata({params}:PageProps):Promise<Metadata>{try{const job=await getJob((await params).slug);const description=(job.seo_description||job.summary||job.description||"").slice(0,180);return{title:job.title,description,alternates:{canonical:`/jobs/${job.slug}`},openGraph:{title:job.title,description,type:"website",url:`/jobs/${job.slug}`}}}catch{return{title:"Emploi"}}}
export default async function JobPage({params}:PageProps){let job;try{job=await getJob((await params).slug)}catch(error){if(error instanceof JobNotFoundError)notFound();throw error}return <DiscoveryShell activeModule="ecosystem" railIcon="briefcase" railItems={[{href:"/jobs",title:"Toutes les offres",meta:"Explorer les opportunités"},{href:"/portfolios",title:"Portfolios",meta:"Découvrir les talents"},{href:"/classes",title:"Développer mes compétences",meta:"Voir les cours"}]} railTitle="Carrière" searchAction="/jobs" searchPlaceholder="Rechercher un emploi"><JobWorkspace job={job}/></DiscoveryShell>}
