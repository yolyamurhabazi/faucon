import type { Metadata } from "next";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { CourseAuthoringWorkspace } from "@/components/learning/CourseAuthoringWorkspace";
import { CourseCurriculumWorkspace } from "@/components/learning/CourseCurriculumWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getCourseAuthoringDraft, getCourseAuthoringOptions, getCourseCurriculum, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Modifier un cours", robots: { index: false, follow: false } };

export default async function EditCoursePage({ params }: { params: Promise<{ identifier: string }> }) {
  const { identifier } = await params;
  let result;
  try {
    result = await Promise.all([getCourseAuthoringOptions(), getCourseAuthoringDraft(identifier), getCourseCurriculum(identifier)]);
  } catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect={`/panel/courses/${encodeURIComponent(identifier)}/edit`} verification={error.status === 403} />;
    if (error instanceof LearningSessionError && error.status === 404) notFound();
    throw error;
  }
  const [options, course, curriculum] = result;
  return <DiscoveryShell activeModule="courses" railIcon="teacher" railItems={[{ href: "/panel/courses/new", title: "Créer un autre cours", meta: "Nouveau brouillon" }, { href: course.public_path, title: "Voir la fiche publique", meta: course.status === "active" ? "Cours publié" : "Aperçu" }, { href: "/panel/courses", title: "Mes cours", meta: "Retour à la liste" }]} railTitle="Édition du cours" searchAction="/panel/courses" searchPlaceholder="Rechercher un cours"><CourseAuthoringWorkspace initial={course} options={options} /><CourseCurriculumWorkspace initial={curriculum} /></DiscoveryShell>;
}
