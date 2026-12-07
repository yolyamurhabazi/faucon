import type { Route } from "next";
import Link from "next/link";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { peopleAssetURL, type PublicPerson } from "@/lib/people-api";

export function PeopleProfile({ person }: { person: PublicPerson }) {
  const organization = person.role === "organization";
  const avatar = peopleAssetURL(person.avatar);
  const cover = peopleAssetURL(person.cover);
  return <DiscoveryShell activeModule="people" railIcon={organization ? "building-4" : "teacher"} railItems={[
    { href: organization ? "/organizations" : "/instructors", title: organization ? "Toutes les organisations" : "Tous les formateurs", meta: "Retour à l’annuaire" },
    { href: "/classes", title: "Cours disponibles", meta: "Explorer le catalogue" },
  ]} railTitle="Continuer à explorer">
    <main className="people-profile pb-80">
      <section className="people-profile__hero bg-white rounded-24">
        <div className="people-profile__cover">{cover ? <ResilientImage alt="" fallback={<span/>} fill priority sizes="(max-width: 991px) 100vw, 760px" src={cover} unoptimized/> : null}</div>
        <div className="people-profile__identity"><span className="people-profile__avatar"><ResilientImage alt="" fallback={<Icon name={organization ? "building-4" : "profile-circle"} size={46}/>} fill priority sizes="96px" src={avatar} unoptimized/></span><div><span className="people-profile__type"><Icon name={organization ? "building-4" : "teacher"} size={15}/>{organization ? "Organisation" : "Formateur"}</span><h1>{person.display_name}{person.contact_verified ? <Icon name="tick-circle" size={20}/> : null}</h1><p>{person.headline || person.bio || (organization ? "Organisation de formation" : "Formateur de la plateforme")}</p></div></div>
      </section>
      <section className="people-profile__metrics bg-white rounded-20 mt-16"><Metric icon="video-play" label="Cours" value={person.metrics.courses}/><Metric icon="people" label={organization ? "Formateurs" : "Apprenants"} value={organization ? person.metrics.instructors : person.metrics.students}/><Metric icon="shopping-bag" label="Produits" value={person.metrics.products}/></section>
      {(person.about || person.bio) ? <section className="people-profile__section bg-white rounded-20 p-24 mt-16"><h2><Icon name="profile-circle" size={20}/>À propos</h2><p>{person.about || person.bio}</p></section> : null}
      <section className="people-profile__section bg-white rounded-20 p-24 mt-16"><h2><Icon name="book-1" size={20}/>Cours publics</h2>{person.courses.length ? <div className="people-profile__courses">{person.courses.map((course) => <Link className="people-profile__course" href={`/course/${course.slug}` as Route} key={course.public_id}><span><strong>{course.title}</strong>{course.summary ? <small>{course.summary}</small> : null}</span><Icon name="arrow-right-3" size={18}/></Link>)}</div> : <p className="people-profile__empty">Aucun cours public actuellement.</p>}</section>
    </main>
  </DiscoveryShell>;
}

function Metric({ icon, label, value }: { icon: "video-play" | "people" | "shopping-bag"; label: string; value: number }) {
  return <div><Icon name={icon} size={20}/><span><strong>{value.toLocaleString("fr-FR")}</strong><small>{label}</small></span></div>;
}
