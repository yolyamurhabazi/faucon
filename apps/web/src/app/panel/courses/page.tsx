import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { InstructorCoursesWorkspace, type InstructorCourseFilters } from "@/components/learning/InstructorCoursesWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getInstructorCourses, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes cours formateur", robots: { index: false, follow: false } };

export default async function InstructorCoursesPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: InstructorCourseFilters = {
    status: ["", "active", "pending", "is_draft", "inactive"].includes(value("status")) ? value("status") : "",
    type: ["", "webinar", "course", "text_lesson"].includes(value("type")) ? value("type") : "",
    search: value("search").slice(0, 255),
    sort: ["newest", "oldest", "title", "learners_high", "pending_reviews"].includes(value("sort")) ? value("sort") : "newest",
    page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try { initial = await getInstructorCourses(filters); }
  catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/courses" verification={error.status === 403} />;
    throw error;
  }
  return <DiscoveryShell activeModule="courses" railIcon="teacher" railItems={[{ href: "/panel/quizzes/reviews", title: "Corrections des quiz", meta: "Réponses descriptives" }, { href: "/panel/assignments/reviews", title: "Corrections des devoirs", meta: "Soumissions reçues" }, { href: "/panel/calendar", title: "Calendrier", meta: "Sessions et échéances" }]} railTitle="Espace formateur" searchAction="/panel/courses" searchPlaceholder="Rechercher un cours"><InstructorCoursesWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
