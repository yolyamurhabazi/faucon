import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { Icon, type IconName } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { ShareButton } from "@/components/theme/ShareButton";
import { formatUpcomingPrice, getUpcomingCourse, UpcomingCourseNotFoundError, upcomingAssetURL, type UpcomingCourse } from "@/lib/upcoming-api";

export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  try {
    const course = await getUpcomingCourse((await params).slug);
    const image = upcomingAssetURL(course.cover_image || course.thumbnail);
    return { title: course.title, description: course.seo_description || course.summary, alternates: { canonical: course.canonical_path }, openGraph: { title: course.title, description: course.summary, type: "website", url: course.canonical_path, ...(image ? { images: [image] } : {}) } };
  } catch (error) {
    if (error instanceof UpcomingCourseNotFoundError) return { title: "Cours à venir introuvable" };
    throw error;
  }
}

export default async function UpcomingCourseDetailPage({ params }: { params: Promise<{ slug: string }> }) {
  let course: UpcomingCourse;
  try { course = await getUpcomingCourse((await params).slug); } catch (error) { if (error instanceof UpcomingCourseNotFoundError) notFound(); throw error; }
  const cover = upcomingAssetURL(course.cover_image || course.thumbnail);
  return <div className="container position-relative mt-80 pb-120">
    <section className="course-hero d-flex flex-column justify-content-end rounded-32 px-20 bg-gray-200">
      <div className="course-hero__mask rounded-32" />
      <ResilientImage alt={course.title} className="course-hero__cover-img img-cover rounded-32" fallback={<span className="bundle-detail__cover-fallback d-flex-center text-white"><Icon name="calendar-tick" size={72} /></span>} fill priority sizes="(max-width: 991px) 100vw, 760px" src={cover} unoptimized />
      <div className="course-hero__content position-relative z-index-3"><div className="d-flex align-items-center text-white opacity-50"><Link className="text-white" href="/upcoming_courses">Cours à venir</Link>{course.category ? <><Icon className="mx-2" name="arrow-right-1" size={16} /><span>{course.category.title}</span></> : null}</div><h1 className="course-hero__title font-32 font-weight-bold text-white mt-4">{course.title}</h1>{course.summary ? <p className="mt-8 text-white opacity-50">{plainText(course.summary)}</p> : null}<div className="d-flex align-items-center flex-wrap gap-24 mt-12"><span className="d-flex align-items-center font-12 text-white"><Icon name="calendar" size={16} /><strong className="mx-4">{course.publish_at ? formatDate(course.publish_at) : "Date à confirmer"}</strong></span><span className="d-flex align-items-center font-12 text-white"><Icon name="people" size={16} /><strong className="mx-4">{course.followers_count}</strong><span className="opacity-50">personne{course.followers_count > 1 ? "s" : ""} intéressée{course.followers_count > 1 ? "s" : ""}</span></span></div><div className="d-flex align-items-center mt-20"><div className="size-40 rounded-circle bg-white d-flex-center"><Icon className="text-primary" name="teacher" size={22} /></div><div className="ml-8"><strong className="font-14 text-white">{course.teacher.display_name}</strong><p className="mt-2 font-12 text-white">Formateur</p></div></div></div>
    </section>
    <div className="d-flex flex-column flex-lg-row gap-24 mt-24">
      <div className="course-body-side position-relative course-body-card flex-1"><section className="bg-white rounded-24 p-24"><h2 className="font-20 font-weight-bold">À propos de ce lancement</h2><p className="mt-16 text-gray-500 preserve-lines">{plainText(course.description || course.summary || "Les informations détaillées seront publiées prochainement.")}</p></section>{course.assigned_course ? <section className="bg-white rounded-24 p-24 mt-16"><h2 className="font-20 font-weight-bold">Le cours est maintenant disponible</h2><p className="font-12 text-gray-500 mt-8">Retrouvez le parcours complet, son programme et ses ressources pédagogiques.</p><Link className="btn btn-primary mt-16" href={`/course/${course.assigned_course.slug}`}><Icon name="book-1" size={19} /><span className="ml-6">Ouvrir {course.assigned_course.title}</span></Link></section> : null}</div>
      <aside className="course-right-side position-relative"><div className="course-right-side-section position-relative"><div className="course-right-side-section__mask" /><div className="position-relative bg-white rounded-24 p-20 z-index-2"><div className="font-24 font-weight-bold text-primary">{formatUpcomingPrice(course)}</div><div className="d-flex align-items-center mt-8 text-gray-500"><Icon name="calendar-tick" size={19} /><span className="ml-6 font-12">{course.publish_at ? formatDate(course.publish_at) : "Date à confirmer"}</span></div><ShareButton title={course.title} url={course.canonical_path} /><h2 className="font-12 font-weight-bold mt-20">Ce lancement prévoit</h2>{course.duration_minutes ? <Feature icon="clock-1" label={formatDuration(course.duration_minutes)} /> : null}{course.capacity !== undefined ? <Feature icon="people" label={`${course.capacity} places`} /> : null}{course.features.certificate ? <Feature icon="medal" label="Certificat" /> : null}{course.features.support ? <Feature icon="message-question" label="Support formateur" /> : null}{course.features.quizzes ? <Feature icon="task-square" label="Quiz inclus" /> : null}{course.features.assignments ? <Feature icon="document" label="Travaux pratiques" /> : null}{course.points > 0 ? <Feature icon="award" label={`${course.points} points`} /> : null}</div></div></aside>
    </div>
  </div>;
}

function Feature({ icon, label }: { icon: IconName; label: string }) { return <div className="d-flex align-items-center mt-12 font-12 text-gray-500"><Icon name={icon} size={20} /><span className="ml-4">{label}</span></div>; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "long", timeStyle: "short" }).format(new Date(value)); }
function formatDuration(minutes: number) { const hours = Math.floor(minutes / 60); const rest = minutes % 60; return hours ? `${hours} h${rest ? ` ${rest} min` : ""}` : `${rest} min`; }
function plainText(value: string) { return value.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ").trim(); }
