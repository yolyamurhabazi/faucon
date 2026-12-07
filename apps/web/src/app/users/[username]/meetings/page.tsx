import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { PublicMeetingReservation } from "@/components/meetings/PublicMeetingReservation";
import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { getPublicMeetingAvailability, PublicMeetingAPIError, publicMeetingAssetURL } from "@/lib/public-meeting-api";

export const metadata: Metadata = { title: "Réserver un rendez-vous", description: "Choisissez un créneau disponible et réservez un rendez-vous avec un formateur.", robots: { index: false, follow: true } };

export default async function InstructorMeetingsPage({ params, searchParams }: { params: Promise<{ username: string }>; searchParams: Promise<{ date?: string | string[] }> }) {
  const { username } = await params; const values = await searchParams; const date = Array.isArray(values.date) ? values.date[0] : values.date ?? "";
  let availability;
  try { availability = await getPublicMeetingAvailability(username, date); } catch (error) { if (error instanceof PublicMeetingAPIError && error.status === 404) notFound(); throw error; }
  const avatar = publicMeetingAssetURL(availability.instructor.avatar_url);
  return <DiscoveryShell activeModule="people" railIcon="calendar" railTitle="Rendez-vous" railItems={[{ href: "/instructor-finder", title: "Trouver un formateur", meta: "Annuaire et filtres" }, { href: "/meeting-packages", title: "Forfaits de rendez-vous", meta: "Plusieurs séances" }, { href: "/panel/meetings/reservation", title: "Mes réservations", meta: "Suivre mes rendez-vous" }]}>
    <main className="public-meeting">
      <section className="public-meeting__hero bg-white rounded-20 p-20"><div className="public-meeting__avatar">{avatar ? <ResilientImage alt="" fallback={<Icon name="profile-circle" size={34}/>} fill sizes="88px" src={avatar} unoptimized/> : <Icon name="profile-circle" size={34}/>}</div><div><small>RENDEZ-VOUS AVEC</small><h1>{availability.instructor.name}</h1><p>{availability.instructor.headline || availability.instructor.bio || "Accompagnement individuel et professionnel."}</p><Link href={`/users/${availability.instructor.username}/profile`}><Icon name="profile-circle" size={17}/>Voir le profil</Link></div><span className="public-meeting__mode"><Icon name="video-play" size={18}/>Réservation sécurisée</span></section>
      <form action={`/users/${availability.instructor.username}/meetings`} className="public-meeting__date bg-white rounded-20 p-16 mt-16"><label htmlFor="meeting-date"><Icon name="calendar" size={21}/><span><strong>Date du rendez-vous</strong><small>Les créneaux occupés sont retirés automatiquement.</small></span></label><input defaultValue={availability.selected_date} id="meeting-date" max={availability.maximum_date} min={availability.minimum_date} name="date" type="date"/><button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/>Afficher</button></form>
      {availability.is_owner ? <div className="public-meeting__owner mt-16"><Icon name="danger" size={18}/>Vous consultez votre propre calendrier. La réservation personnelle est désactivée.</div> : <PublicMeetingReservation availability={availability}/>} 
    </main>
  </DiscoveryShell>;
}
