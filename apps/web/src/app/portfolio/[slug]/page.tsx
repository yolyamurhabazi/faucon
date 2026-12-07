import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { PortfolioWorkspace } from "@/components/professional/PortfolioWorkspace";
import { getProfessionalProfile, ProfessionalProfileNotFoundError } from "@/lib/professional-api";

export const dynamic = "force-dynamic";
interface PageProps { params: Promise<{ slug: string }>; }

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { slug } = await params;
  try {
    const profile = await getProfessionalProfile(slug);
    return { title: `${profile.display_name} — ${profile.professional_title || "Portfolio"}`, description: profile.summary?.slice(0, 180), alternates: { canonical: `/portfolio/${profile.slug}` }, openGraph: { title: `${profile.display_name} — ${profile.professional_title || "Portfolio"}`, description: profile.summary?.slice(0, 180), type: "profile", url: `/portfolio/${profile.slug}` } };
  } catch { return { title: "Portfolio" }; }
}

export default async function PortfolioPage({ params }: PageProps) {
  const { slug } = await params;
  let profile;
  try { profile = await getProfessionalProfile(slug); }
  catch (error) { if (error instanceof ProfessionalProfileNotFoundError) notFound(); throw error; }
  return <DiscoveryShell activeModule="ecosystem" railIcon="profile-2user" railItems={[{ href: "/portfolios", title: "Tous les portfolios", meta: "Découvrir les talents" }, { href: "/freelancers", title: "Freelances disponibles", meta: "Proposer une mission" }]} railTitle="Profils professionnels" searchAction="/portfolios" searchPlaceholder="Rechercher un profil"><PortfolioWorkspace profile={profile} /></DiscoveryShell>;
}
