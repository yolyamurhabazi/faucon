import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { CourseAuthoringWorkspace } from "@/components/learning/CourseAuthoringWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getCourseAuthoringOptions, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Créer un cours", robots: { index: false, follow: false } };

export default async function NewCoursePage() {
  let options;
  try {
    options = await getCourseAuthoringOptions();
  } catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/courses/new" verification={error.status === 403} />;
    throw error;
  }
  return <DiscoveryShell activeModule="courses" railIcon="teacher" railItems={authoringRail} railTitle="Création pédagogique" searchAction="/panel/courses" searchPlaceholder="Rechercher un cours"><CourseAuthoringWorkspace options={options} /></DiscoveryShell>;
}

const authoringRail = [{ href: "/panel/courses", title: "Mes cours", meta: "Tous les statuts" }, { href: "/panel/quizzes/reviews", title: "Corrections des quiz", meta: "Réponses descriptives" }, { href: "/panel/assignments/reviews", title: "Corrections des devoirs", meta: "Soumissions reçues" }];
