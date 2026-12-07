import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LandingRenderer } from "@/components/landings/LandingRenderer";
import { getLanding, LandingNotFoundError, landingAssetURL } from "@/lib/landing-api";

export const dynamic = "force-dynamic";

interface PageProps { params: Promise<{ landingUrl: string }>; }

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  try {
    const landing = await getLanding((await params).landingUrl);
    const image = landingAssetURL(landing.preview_image);
    return { title: landing.title, alternates: { canonical: landing.canonical_path }, openGraph: { title: landing.title, type: "website", url: landing.canonical_path, ...(image ? { images: [image] } : {}) } };
  } catch (error) {
    if (error instanceof LandingNotFoundError) return { title: "Page introuvable" };
    throw error;
  }
}

export default async function LandingPage({ params }: PageProps) {
  let landing;
  try { landing = await getLanding((await params).landingUrl); }
  catch (error) { if (error instanceof LandingNotFoundError) notFound(); throw error; }
  return <DiscoveryShell activeModule="home" railIcon="magic-star" railTitle="Continuer à explorer" railItems={[
    { href: "/classes", title: "Cours et parcours", meta: "Développer vos compétences" },
    { href: "/instructors", title: "Formateurs", meta: "Rencontrer les experts" },
    { href: "/ecosystem", title: "Écosystème", meta: "Projets, emplois et startups" },
  ]}><LandingRenderer landing={landing}/></DiscoveryShell>;
}
