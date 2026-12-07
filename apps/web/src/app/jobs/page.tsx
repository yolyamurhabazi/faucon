import type { Metadata } from "next";

import { JobDirectory } from "@/components/career/JobDirectory";
import type { JobSearchParameters } from "@/lib/career-api";

export const dynamic="force-dynamic";
export const metadata:Metadata={title:"Emplois",description:"Découvrez les offres reliées aux compétences et preuves professionnelles de la plateforme.",alternates:{canonical:"/jobs"}};
export default async function JobsPage({searchParams}:{searchParams:Promise<JobSearchParameters>}){return <JobDirectory searchParams={await searchParams}/>;}
