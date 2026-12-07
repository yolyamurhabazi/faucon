import type { Metadata } from "next";
import { AssignmentReviewWorkspace } from "@/components/learning/AssignmentReviewWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getAssignmentReviews, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Copies à corriger", robots: { index: false, follow: false } };

export default async function AssignmentReviewsPage({ searchParams }: { searchParams: Promise<{ status?: string; search?: string; page?: string }> }) {
  const values = await searchParams;
  const allowed = ["", "not_submitted", "pending", "passed", "not_passed"];
  const status = allowed.includes(values.status ?? "pending") ? (values.status ?? "pending") : "pending";
  const search = (values.search ?? "").slice(0, 255);
  const page = /^[1-9][0-9]{0,5}$/.test(values.page ?? "") ? Number(values.page) : 1;
  let initial;
  try { initial = await getAssignmentReviews(status, search, page); }
  catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/assignments/reviews" verification={error.status === 403} />;
    throw error;
  }
  return <DiscoveryShell activeModule="courses" railIcon="document" railTitle="Espace formateur" searchAction="/panel/assignments/reviews" searchPlaceholder="Rechercher une copie">
    <AssignmentReviewWorkspace initial={initial} initialSearch={search} initialStatus={status} />
  </DiscoveryShell>;
}
