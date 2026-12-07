import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { SocialFeed } from "@/components/social/SocialFeed";
import { getSocialFeed } from "@/lib/social-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Accueil", description: "Apprenez, partagez vos réalisations et découvrez des opportunités professionnelles." };

type PageProps = { searchParams: Promise<{ tab?: string; search?: string }> };

export default async function HomePage({ searchParams }: PageProps) {
  const { tab, search } = await searchParams;
  const initial = await getSocialFeed(tab, search);
  return <DiscoveryShell activeModule="home" railIcon="magic-star" railItems={[
    { href: "/classes", title: "Développer vos compétences", meta: "Cours et parcours disponibles" },
    { href: "/jobs", title: "Opportunités professionnelles", meta: "Emplois adaptés à votre profil" },
    { href: "/research", title: "Recherche et innovation", meta: "Dernières publications" },
    { href: "/projects", title: "Projets collaboratifs", meta: "Rejoindre une équipe" },
  ]} railTitle="À découvrir" searchAction="/search" searchPlaceholder="Rechercher partout"><SocialFeed initial={initial} search={search ?? ""} /></DiscoveryShell>;
}
