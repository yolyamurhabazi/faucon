import type { Metadata } from "next";
import { LearningWorkspace } from "@/components/learning/LearningWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getLearningView, LearningSessionError } from "@/lib/learning-session-api";

export const metadata: Metadata = { title: "Espace d’apprentissage", robots: { index: false, follow: false } };
export default async function LearningPage({ params, searchParams }: { params: Promise<{ slug: string }>; searchParams: Promise<{ item?: string | string[] }> }) {
  const { slug } = await params;
  const query = await searchParams;
  const requestedItemID = Array.isArray(query.item) ? query.item[0] ?? "" : query.item ?? "";
  let view;
  try { view = await getLearningView(slug); }
  catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect={`/course/${slug}/learning`} verification={error.status === 403} />;
    throw error;
  }
  return <LearningWorkspace initial={view} requestedItemID={requestedItemID} />;
}
