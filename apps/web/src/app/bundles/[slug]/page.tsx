import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { ShareButton } from "@/components/theme/ShareButton";
import { BundleCartButton } from "@/components/commerce/BundleCartButton";
import { BundleNotFoundError, bundleAssetURL, formatBundlePrice, getBundle, type LearningBundle } from "@/lib/bundle-api";

export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  try {
    const bundle = await getBundle((await params).slug);
    const image = bundleAssetURL(bundle.cover_image || bundle.thumbnail);
    return { title: bundle.title, description: bundle.seo_description || bundle.summary, alternates: { canonical: bundle.canonical_path }, openGraph: { title: bundle.title, description: bundle.summary, type: "website", url: bundle.canonical_path, ...(image ? { images: [image] } : {}) } };
  } catch (error) {
    if (error instanceof BundleNotFoundError) return { title: "Pack introuvable" };
    throw error;
  }
}

export default async function BundleDetailPage({ params }: { params: Promise<{ slug: string }> }) {
  let bundle: LearningBundle;
  try { bundle = await getBundle((await params).slug); } catch (error) { if (error instanceof BundleNotFoundError) notFound(); throw error; }
  const cover = bundleAssetURL(bundle.cover_image || bundle.thumbnail);
  return <div className="container position-relative mt-80 pb-120">
    <section className="course-hero d-flex flex-column justify-content-end rounded-32 px-20 bg-gray-200">
      <div className="course-hero__mask rounded-32" />
      <ResilientImage alt={bundle.title} className="course-hero__cover-img img-cover rounded-32" fallback={<span className="bundle-detail__cover-fallback d-flex-center text-white"><Icon name="category-2" size={72} /></span>} fill priority sizes="(max-width: 991px) 100vw, 760px" src={cover} unoptimized />
      <div className="course-hero__content position-relative z-index-3"><div className="d-flex align-items-center text-white opacity-50"><Link className="text-white" href="/bundles">Packs</Link>{bundle.category ? <><Icon className="mx-2" name="arrow-right-1" size={16} /><span>{bundle.category.title}</span></> : null}</div><h1 className="course-hero__title font-32 font-weight-bold text-white mt-4">{bundle.title}</h1>{bundle.summary ? <p className="mt-8 text-white opacity-50">{plainText(bundle.summary)}</p> : null}<div className="d-flex align-items-center flex-wrap gap-24 mt-12"><span className="d-flex align-items-center font-12 text-white"><Icon name="book-1" size={16} /><strong className="mx-4">{bundle.metrics.courses}</strong><span className="opacity-50">cours inclus</span></span><span className="d-flex align-items-center font-12 text-white"><Icon name="clock-1" size={16} /><strong className="mx-4">{formatDuration(bundle.metrics.duration_minutes)}</strong></span></div><div className="d-flex align-items-center mt-20"><div className="size-40 rounded-circle bg-white d-flex-center"><Icon className="text-primary" name="teacher" size={22} /></div><div className="ml-8"><strong className="font-14 text-white">{bundle.teacher.display_name}</strong><p className="mt-2 font-12 text-white">Formateur</p></div></div></div>
    </section>
    <div className="d-flex flex-column flex-lg-row gap-24 mt-24">
      <div className="course-body-side position-relative course-body-card flex-1">
        <section className="bg-white rounded-24 p-24"><h2 className="font-20 font-weight-bold">À propos de ce parcours</h2><p className="mt-16 text-gray-500 preserve-lines">{plainText(bundle.description || bundle.summary || "")}</p></section>
        <section className="bg-white rounded-24 p-24 mt-16" id="courses-inclus"><div className="d-flex align-items-center justify-content-between"><h2 className="font-20 font-weight-bold">Cours inclus</h2><span className="font-12 text-gray-500">{bundle.metrics.courses} cours</span></div>{bundle.courses.length ? <div className="bundle-course-list mt-12">{bundle.courses.map((course, index) => <Link className="bundle-course-list__item" href={`/course/${course.slug}`} key={course.public_id}><span className="bundle-course-list__order">{String(index + 1).padStart(2, "0")}</span><span className="bundle-course-list__content"><strong>{course.title}</strong>{course.summary ? <small>{plainText(course.summary)}</small> : null}</span><span className="bundle-course-list__duration"><Icon name="clock-1" size={16} />{formatDuration(course.duration_minutes)}</span><Icon name="arrow-right-1" size={18} /></Link>)}</div> : <p className="font-12 text-gray-500 mt-12">Les cours de ce pack seront affichés dès leur publication.</p>}</section>
      </div>
      <aside className="course-right-side position-relative"><div className="course-right-side-section position-relative"><div className="course-right-side-section__mask" /><div className="position-relative bg-white rounded-24 p-20 z-index-2"><div className="font-24 font-weight-bold text-primary">{formatBundlePrice(bundle)}</div>{bundle.courses_price_minor > bundle.price_minor ? <div className="font-12 text-gray-500 mt-4">Valeur des cours : <s>{formatMinor(bundle.courses_price_minor, bundle.currency)}</s></div> : null}{bundle.price_minor > 0 ? <BundleCartButton slug={bundle.slug} /> : <a className="btn btn-primary btn-block mt-16" href="#courses-inclus"><Icon name="book-1" size={19} /><span className="ml-6">Explorer les cours</span></a>}<ShareButton title={bundle.title} url={bundle.canonical_path} /><h2 className="font-12 font-weight-bold mt-20">Ce pack comprend</h2><Feature icon="book-1" label={`${bundle.metrics.courses} cours complémentaires`} /><Feature icon="clock-1" label={formatDuration(bundle.metrics.duration_minutes)} />{bundle.certificate ? <Feature icon="medal" label="Certificat du parcours" /> : null}{bundle.access_days ? <Feature icon="calendar-tick" label={`${bundle.access_days} jours d’accès`} /> : null}{bundle.points > 0 ? <Feature icon="award" label={`${bundle.points} points de récompense`} /> : null}</div></div></aside>
    </div>
  </div>;
}

function Feature({ icon, label }: { icon: "award" | "book-1" | "calendar-tick" | "clock-1" | "medal"; label: string }) { return <div className="d-flex align-items-center mt-12 font-12 text-gray-500"><Icon name={icon} size={20} /><span className="ml-4">{label}</span></div>; }
function formatDuration(minutes: number) { const hours = Math.floor(minutes / 60); const rest = minutes % 60; return hours ? `${hours} h${rest ? ` ${rest} min` : ""}` : `${rest} min`; }
function formatMinor(value: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(value / 100); }
function plainText(value: string) { return value.replace(/<[^>]*>/g, " ").replace(/\s+/g, " ").trim(); }
