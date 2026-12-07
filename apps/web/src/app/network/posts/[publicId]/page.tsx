import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { SocialPostDetail } from "@/components/social/SocialFeed";
import { getSocialPost, SocialAPIError } from "@/lib/social-api";

export const dynamic = "force-dynamic";

type PageProps = { params: Promise<{ publicId: string }> };

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { publicId } = await params;
  try {
    const { post } = await getSocialPost(publicId);
    const description = post.body?.slice(0, 160) || `Publication de ${post.author.display_name}`;
    return { title: `Publication de ${post.author.display_name}`, description, openGraph: { title: `Publication de ${post.author.display_name}`, description, type: "article" } };
  } catch { return { title: "Publication" }; }
}

export default async function SocialPostPage({ params }: PageProps) {
  const { publicId } = await params;
  let result;
  try {
    result = await getSocialPost(publicId);
  } catch (error) {
    if (error instanceof SocialAPIError && error.status === 404) notFound();
    throw error;
  }
  return <DiscoveryShell activeModule="home" railIcon="people" railItems={[
    { href: "/portfolios", title: "Profils professionnels", meta: "Découvrir des talents" },
    { href: "/projects", title: "Projets publics", meta: "Trouver des collaborateurs" },
    { href: "/jobs", title: "Opportunités", meta: "Voir les emplois" },
  ]} railTitle="Votre réseau" searchAction="/" searchPlaceholder="Rechercher dans le réseau"><SocialPostDetail authenticated={result.authenticated} post={result.post} /></DiscoveryShell>;
}
