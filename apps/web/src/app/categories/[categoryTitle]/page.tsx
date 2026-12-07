import type { Metadata, Route } from "next";
import { notFound } from "next/navigation";

import { CourseCatalog } from "@/components/learning/CourseCatalog";
import { getCourseCategories, type LearningSearchParameters } from "@/lib/learning-api";

export const dynamic = "force-dynamic";

async function category(slug: string) {
  const categories = await getCourseCategories();
  return categories.find((item) => item.slug === slug);
}

export async function generateMetadata({ params }: { params: Promise<{ categoryTitle: string }> }): Promise<Metadata> {
  const { categoryTitle } = await params;
  const item = await category(categoryTitle);
  if (!item) return {};
  return { title: item.title, description: item.subtitle || `Cours de la catégorie ${item.title}.`, alternates: { canonical: `/categories/${item.slug}` } };
}

export default async function CategoryPage({ params, searchParams }: { params: Promise<{ categoryTitle: string }>; searchParams: Promise<LearningSearchParameters> }) {
  const { categoryTitle } = await params;
  const item = await category(categoryTitle);
  if (!item) notFound();
  return <CourseCatalog basePath={`/categories/${item.slug}` as Route} category={item.slug} description={item.subtitle || `Découvrez les cours publics de la catégorie ${item.title}.`} searchParams={await searchParams} title={item.title} />;
}
