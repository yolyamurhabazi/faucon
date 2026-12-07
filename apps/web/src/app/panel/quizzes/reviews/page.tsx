import type { Metadata } from "next";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { QuizReviewWorkspace } from "@/components/learning/QuizReviewWorkspace";
import { getQuizReviews, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Réponses descriptives à corriger", robots: { index: false, follow: false } };

export default async function QuizReviewsPage({ searchParams }: { searchParams: Promise<{ status?: string; search?: string; page?: string }> }) {
  const values = await searchParams;
  const allowed = ["", "waiting", "passed", "failed"];
  const status = allowed.includes(values.status ?? "waiting") ? (values.status ?? "waiting") : "waiting";
  const search = (values.search ?? "").slice(0, 255);
  const page = /^[1-9][0-9]{0,5}$/.test(values.page ?? "") ? Number(values.page) : 1;
  let initial;
  try { initial = await getQuizReviews(status, search, page); }
  catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/quizzes/reviews" verification={error.status === 403} />;
    throw error;
  }
  return <DiscoveryShell activeModule="courses" railIcon="message-question" railTitle="Espace formateur" searchAction="/panel/quizzes/reviews" searchPlaceholder="Rechercher une réponse">
    <QuizReviewWorkspace initial={initial} initialSearch={search} initialStatus={status} />
  </DiscoveryShell>;
}
