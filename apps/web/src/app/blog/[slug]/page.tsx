import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { Icon } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { BlogShareActions } from "@/components/community/BlogShareActions";
import { BlogPostNotFoundError, blogAssetURL, getBlogPost, type BlogPost } from "@/lib/blog-api";

export const dynamic = "force-dynamic";

export async function generateMetadata({ params }: { params: Promise<{ slug: string }> }): Promise<Metadata> {
  try {
    const post = await getBlogPost((await params).slug); const image = blogAssetURL(post.image);
    return { title: post.title, description: plainText(post.meta_description || post.description || post.subtitle || ""), alternates: { canonical: post.canonical_path }, openGraph: { title: post.title, description: plainText(post.description || post.subtitle || ""), type: "article", url: post.canonical_path, publishedTime: post.created_at, modifiedTime: post.updated_at, ...(image ? { images: [image] } : {}) } };
  } catch (error) { if (error instanceof BlogPostNotFoundError) return { title: "Article introuvable" }; throw error; }
}

export default async function BlogPostPage({ params }: { params: Promise<{ slug: string }> }) {
  let post: BlogPost;
  try { post = await getBlogPost((await params).slug); } catch (error) { if (error instanceof BlogPostNotFoundError) notFound(); throw error; }
  const image = blogAssetURL(post.image);
  return <main className="container mt-40 pb-120">
    <article className="blog-native-detail bg-white rounded-24 overflow-hidden">
      <header className="blog-native-detail__header p-24 p-lg-40"><div className="d-flex align-items-center flex-wrap font-12 text-gray-500"><Link className="text-primary" href="/blog">Blog</Link>{post.category ? <><Icon className="mx-4" name="arrow-right-1" size={15} /><Link className="text-gray-500" href={`/blog?category=${encodeURIComponent(post.category.slug)}`}>{post.category.title}</Link></> : null}</div><h1 className="font-32 font-weight-bold mt-16">{post.title}</h1>{post.subtitle ? <p className="font-16 text-gray-500 mt-10 mb-0">{plainText(post.subtitle)}</p> : null}<div className="d-flex align-items-center flex-wrap gap-16 mt-20"><span className="size-42 rounded-circle bg-primary-20 d-flex-center"><Icon className="text-primary" name="profile-circle" size={22} /></span><div className="d-flex flex-column"><strong className="font-13">{post.author.display_name}</strong><span className="font-11 text-gray-500">{formatDate(post.created_at)}</span></div><span className="blog-native-detail__metric"><Icon name="eye" size={17} />{post.metrics.views}</span>{post.metrics.reading_time_minutes > 0 ? <span className="blog-native-detail__metric"><Icon name="clock-1" size={17} />{post.metrics.reading_time_minutes} min</span> : null}</div></header>
      <div className="blog-native-detail__cover position-relative bg-gray-200"><ResilientImage alt={post.title} className="img-cover" fallback={<span className="d-flex-center h-100 text-primary"><Icon name="note-2" size={68} /></span>} fill priority sizes="(max-width: 991px) 100vw, 760px" src={image} unoptimized /></div>
      <div className="blog-native-detail__content p-24 p-lg-40">{post.description ? <p className="blog-native-detail__lead">{plainText(post.description)}</p> : null}<div className="blog-native-detail__text">{plainText(post.content ?? "")}</div><div className="d-flex align-items-center justify-content-between flex-wrap gap-12 mt-32 pt-20 border-top-gray-100"><span className="font-12 text-gray-500">Partager cette ressource</span><BlogShareActions path={post.canonical_path} title={post.title} /></div></div>
    </article>
    {post.related.length ? <section className="mt-24"><h2 className="font-20 font-weight-bold">Articles associés</h2><div className="row">{post.related.map((item) => <div className="col-12 col-md-6 mt-16" key={item.public_id}><Link className="blog-native-related bg-white rounded-16 p-16 d-flex text-decoration-none" href={`/blog/${item.slug}`}><span className="size-48 rounded-12 bg-primary-20 d-flex-center text-primary"><Icon name="note-2" size={24} /></span><span className="ml-10"><strong className="font-13 text-dark">{item.title}</strong><small className="d-block text-gray-500 mt-4">{item.author.display_name}</small></span></Link></div>)}</div></section> : null}
  </main>;
}

function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { day: "numeric", month: "long", year: "numeric", timeZone: "UTC" }).format(new Date(value)); }
function plainText(value: string) { return value.replace(/<\s*br\s*\/?\s*>/gi, "\n").replace(/<\/(p|div|h[1-6]|li)>/gi, "\n").replace(/<[^>]*>/g, " ").replace(/&nbsp;/gi, " ").replace(/&amp;/gi, "&").replace(/&lt;/gi, "<").replace(/&gt;/gi, ">").replace(/[ \t]+/g, " ").replace(/\n{3,}/g, "\n\n").trim(); }
