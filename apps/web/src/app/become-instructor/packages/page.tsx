import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { getInstructorApplication, InstructorApplicationSessionError } from "@/lib/instructor-application-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Forfaits d’inscription formateur", robots: { index: false, follow: false } };

export default async function InstructorPackagesPage() {
  let initial: Awaited<ReturnType<typeof getInstructorApplication>> | null = null;
  let sessionStatus: number | null = null;
  try { initial = await getInstructorApplication(); }
  catch (error) { if (error instanceof InstructorApplicationSessionError && (error.status === 401 || error.status === 403)) sessionStatus = error.status; else throw error; }
  if (sessionStatus !== null) return <LoginRequired redirect="/become-instructor/packages" verification={sessionStatus === 403}/>;
  if (!initial) throw new Error("Instructor packages could not be loaded.");
  const audience = initial.application?.requested_role === "organization" ? "organizations" : "instructors";
  const packages = initial.packages.filter((item) => item.audience === audience);
  return <DiscoveryShell activeModule="become-instructor" railIcon="card" railTitle="Inscription professionnelle" railItems={[{ href: "/become-instructor", title: "Ma candidature", meta: "Revenir au dossier" }, { href: "/instructors", title: "Formateurs", meta: "Voir l’annuaire" }]}><main className="instructor-packages"><header className="instructor-packages__hero bg-white rounded-24 p-24"><span><Icon name="card" size={29}/></span><div><small>FORFAITS D’INSCRIPTION</small><h1>Choisissez uniquement une offre active</h1><p>Les offres sont filtrées selon le rôle demandé et proviennent directement de la configuration de la plateforme.</p></div></header>{packages.length ? <section className="instructor-packages__grid mt-16">{packages.map((item) => <article className="bg-white rounded-20 p-20" key={item.public_id}><span><Icon name="award" size={26}/></span><h2>{item.title}</h2><p>{item.description || "Accès professionnel configuré par l’administration."}</p><strong>{new Intl.NumberFormat("fr-FR", { style: "currency", currency: item.currency }).format(item.price_minor / 100)}</strong><small>{item.duration_days} jours</small><button className="btn btn-primary" disabled type="button"><Icon name="shield-tick" size={18}/>Sélection sécurisée à venir</button></article>)}</section> : <section className="instructor-packages__empty bg-white rounded-24 p-32 mt-16"><Icon name="tick-circle" size={44}/><h2>Aucun forfait actif</h2><p>Aucun paiement n’est actuellement imposé pour envoyer votre candidature. Nous n’affichons pas d’offre fictive.</p><a className="btn btn-primary" href="/become-instructor"><Icon name="arrow-left" size={18}/>Revenir à ma candidature</a></section>}</main></DiscoveryShell>;
}
