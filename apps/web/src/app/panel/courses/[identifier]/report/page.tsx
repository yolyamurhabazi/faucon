import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { InstructorCourseReportWorkspace, type InstructorReportFilters } from "@/components/learning/InstructorCourseReportWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getInstructorCourseReport, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Rapport pédagogique", robots: { index: false, follow: false } };

export default async function InstructorCourseReportPage({ params, searchParams }: { params: Promise<{ identifier: string }>; searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const { identifier } = await params;
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: InstructorReportFilters = {
    status: ["", "completed", "in_progress", "not_started"].includes(value("status")) ? value("status") : "",
    search: value("search").slice(0, 255),
    sort: ["newest", "oldest", "progress_high", "progress_low", "activity_high", "name"].includes(value("sort")) ? value("sort") : "newest",
    page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try { initial = await getInstructorCourseReport(identifier, filters); }
  catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect={`/panel/courses/${encodeURIComponent(identifier)}/report`} verification={error.status === 403} />;
    if (error instanceof LearningSessionError && error.status === 404) notFound();
    throw error;
  }
  return <DiscoveryShell activeModule="courses" railIcon="teacher" railItems={[{ href: "/panel/quizzes/reviews", title: "Corrections des quiz", meta: `${initial.summary.quiz_pending} en attente` }, { href: "/panel/assignments/reviews", title: "Corrections des devoirs", meta: `${initial.summary.assignment_pending} en attente` }, { href: `/course/${initial.course.slug}`, title: "Voir la fiche du cours", meta: "Page publique" }]} railTitle="Actions pédagogiques" searchAction={initial.course.report_path} searchPlaceholder="Rechercher un apprenant"><InstructorCourseReportWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
