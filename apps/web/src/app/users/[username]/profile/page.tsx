import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { PeopleProfile } from "@/components/people/PeopleProfile";
import { getPublicPerson, PublicPersonNotFoundError } from "@/lib/people-api";

export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: { params: Promise<{ username: string }> }): Promise<Metadata> {
  try {
    const person = await getPublicPerson((await params).username);
    return { title: person.display_name, description: person.headline || person.bio || `Profil public de ${person.display_name}.`, alternates: { canonical: `/users/${person.username}/profile` } };
  } catch (error) {
    if (error instanceof PublicPersonNotFoundError) return { title: "Profil introuvable", robots: { index: false, follow: false } };
    throw error;
  }
}

export default async function PublicUserProfilePage({ params }: { params: Promise<{ username: string }> }) {
  let person: Awaited<ReturnType<typeof getPublicPerson>>;
  try {
    person = await getPublicPerson((await params).username);
  } catch (error) {
    if (error instanceof PublicPersonNotFoundError) notFound();
    throw error;
  }
  return <PeopleProfile person={person}/>;
}
