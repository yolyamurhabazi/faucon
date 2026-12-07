import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { notFound } from "next/navigation";

import { Icon } from "@/components/theme/Icon";
import { ShareButton } from "@/components/theme/ShareButton";
import { FreeEnrollmentButton } from "@/components/learning/FreeEnrollmentButton";
import { CourseCartButton } from "@/components/commerce/CourseCartButton";
import { CourseNotFoundError, getCourse, learningAssetURL, type LearningCourse } from "@/lib/learning-api";

export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  try {
    const course = await getCourse((await params).slug);
    return { title: course.title, description: course.seo_description || course.summary, alternates: { canonical: course.canonical_path }, openGraph: { title: course.title, description: course.summary, type: "website", url: course.canonical_path } };
  } catch (error) {
    if (error instanceof CourseNotFoundError) return { title: "Cours introuvable" };
    throw error;
  }
}

export default async function CourseDetailPage({ params }: { params: Promise<{ slug: string }> }) {
  let course: LearningCourse;
  try { course = await getCourse((await params).slug); } catch (error) { if (error instanceof CourseNotFoundError) notFound(); throw error; }
  const cover = learningAssetURL(course.cover_image || course.thumbnail);
  const thumbnail = learningAssetURL(course.thumbnail || course.cover_image);
  return <div className="container position-relative mt-80 pb-120">
    <section className="course-hero d-flex flex-column justify-content-end rounded-32 px-20 bg-gray-200">
      <div className="course-hero__mask rounded-32" />
      {cover ? <Image alt={course.title} className="course-hero__cover-img img-cover rounded-32" fill priority sizes="(max-width: 991px) 100vw, 760px" src={cover} unoptimized /> : null}
      <div className="course-hero__content position-relative z-index-3">
        <div className="d-flex align-items-center text-white opacity-50"><Link className="text-white" href="/classes">Cours</Link>{course.category ? <><Icon className="mx-2" name="arrow-right-1" size={16} /><span>{course.category.title}</span></> : null}</div>
        <h1 className="course-hero__title font-32 font-weight-bold text-white mt-4">{course.title}</h1>
        {course.summary ? <p className="mt-8 text-white opacity-50">{course.summary}</p> : null}
        <div className="d-flex align-items-center flex-wrap gap-24 mt-12"><span className="d-flex align-items-center font-12 text-white"><Icon name="teacher" size={16} /><strong className="mx-4">{course.counters.sales}</strong><span className="opacity-50">apprenants</span></span><span className="d-flex align-items-center font-12 text-white"><Icon name="note-2" size={16} /><strong className="mx-4">{course.counters.items}</strong><span className="opacity-50">contenus</span></span></div>
        <div className="d-flex align-items-center mt-20"><div className="size-40 rounded-circle bg-white d-flex-center"><Icon className="text-primary" name="teacher" size={22} /></div><div className="ml-8"><strong className="font-14 text-white">{course.teacher.display_name}</strong><p className="mt-2 font-12 text-white">Formateur</p></div></div>
      </div>
    </section>

    <div className="d-flex flex-column flex-lg-row gap-24 mt-24">
      <div className="course-body-side position-relative course-body-card flex-1">
        <section className="bg-white rounded-24 p-24"><h2 className="font-20 font-weight-bold">À propos de ce cours</h2><p className="mt-16 text-gray-500 preserve-lines">{plainText(course.description || course.summary || "")}</p></section>
        <section className="bg-white rounded-24 p-24 mt-16"><h2 className="font-20 font-weight-bold">Contenu du cours</h2><div className="mt-16">{course.chapters?.map((chapter) => <article className="border-gray-200 rounded-16 p-16 mt-12" key={chapter.public_id}><div className="d-flex align-items-center justify-content-between"><strong>{chapter.title}</strong><span className="font-12 text-gray-500">{chapter.items.length} élément{chapter.items.length > 1 ? "s" : ""}</span></div><div className="d-flex flex-wrap gap-8 mt-12">{chapter.items.map((item) => <span className="badge badge-gray" key={item.public_id}>{itemLabel(item.type)}</span>)}</div></article>)}</div></section>
        {course.prerequisites?.length ? <section className="bg-white rounded-24 p-24 mt-16"><h2 className="font-20 font-weight-bold">Prérequis</h2><p className="font-13 text-gray-500 mt-8">Les éléments obligatoires doivent être accessibles sur votre compte avant l’inscription.</p><div className="course-prerequisites mt-12">{course.prerequisites.map((item) => <Link className="course-prerequisite rounded-12" href={item.canonical_path as `/course/${string}`} key={item.public_id}><span className="course-prerequisite__icon"><Icon name="book-1" size={19} /></span><span><strong>{item.title}</strong><small>{item.required ? "Obligatoire" : "Recommandé"}</small></span><Icon name="arrow-right-1" size={17} /></Link>)}</div></section> : null}
      </div>
      <aside className="course-right-side position-relative"><div className="course-right-side-section position-relative"><div className="course-right-side-section__mask" /><div className="position-relative bg-white rounded-24 pb-24 z-index-2">{thumbnail ? <div className="course-right-side__thumbnail position-relative bg-gray-200"><Image alt={course.title} className="img-cover" fill sizes="320px" src={thumbnail} unoptimized /></div> : null}<div className="p-16"><div className="font-24 font-weight-bold text-primary">{formatPrice(course)}</div>{course.price_minor === 0 ? <FreeEnrollmentButton slug={course.slug} /> : <CourseCartButton slug={course.slug} />}<ShareButton title={course.title} url={course.canonical_path} /><h2 className="font-12 font-weight-bold mt-20">Ce cours comprend</h2><Feature enabled={course.certificate} icon="medal" label="Certificat officiel" /><Feature enabled={course.support} icon="message-question" label="Assistance du formateur" /><Feature enabled={course.forum} icon="messages" label="Forum du cours" /><Feature enabled={course.downloadable} icon="document-download" label="Contenu téléchargeable" /><div className="d-flex align-items-center mt-12 font-12 text-gray-500"><Icon name="clock-1" size={20} /><span className="ml-4">{formatDuration(course.duration_minutes)}</span></div></div></div></div></aside>
    </div>
  </div>;
}

function Feature({ enabled, icon, label }: { enabled: boolean; icon: "medal" | "message-question" | "messages" | "document-download"; label: string }) { return enabled ? <div className="d-flex align-items-center mt-12 font-12 text-gray-500"><Icon name={icon} size={20} /><span className="ml-4">{label}</span></div> : null; }
function formatPrice(course: LearningCourse) { return course.price_minor === 0 ? "Gratuit" : new Intl.NumberFormat("fr-FR", { style: "currency", currency: course.currency }).format(course.price_minor / 100); }
function formatDuration(minutes: number) { const hours = Math.floor(minutes / 60); const rest = minutes % 60; return hours ? `${hours} h${rest ? ` ${rest} min` : ""}` : `${rest} min`; }
function itemLabel(type: string) { return ({ text_lesson: "Leçon", quiz: "Quiz", assignment: "Devoir", session: "Session" } as Record<string, string>)[type] ?? type; }
function plainText(value: string) { return value.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ").trim(); }
