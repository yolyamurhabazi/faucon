import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { InstructorApplicationWorkspace } from "@/components/instructor/InstructorApplicationWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getInstructorApplication, InstructorApplicationSessionError } from "@/lib/instructor-application-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Devenir formateur", description: "Soumettre une candidature sécurisée pour devenir formateur ou organisation.", robots: { index: false, follow: false } };

export default async function BecomeInstructorPage() {
  let initial: Awaited<ReturnType<typeof getInstructorApplication>> | null = null;
  let sessionStatus: number | null = null;
  try { initial = await getInstructorApplication(); }
  catch (error) { if (error instanceof InstructorApplicationSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status; else throw error; }
  if (sessionStatus !== null) return <LoginRequired redirect="/become-instructor" verification={sessionStatus === 403}/>;
  if (!initial) throw new Error("Instructor application could not be loaded.");
  return <DiscoveryShell activeModule="become-instructor" railIcon="teacher" railTitle="Enseigner sur la plateforme" railItems={[{ href: "/instructors", title: "Annuaire des formateurs", meta: "Découvrir les profils" }, { href: "/become-instructor/packages", title: "Forfaits d’inscription", meta: "Offres disponibles" }, { href: "/contact", title: "Besoin d’aide ?", meta: "Contacter l’assistance" }]}><InstructorApplicationWorkspace initial={initial}/></DiscoveryShell>;
}
