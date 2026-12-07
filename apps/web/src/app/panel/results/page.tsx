import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { LearningResultsWorkspace, type ResultFilters } from "@/components/learning/LearningResultsWorkspace";
import { getLearningResults, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes résultats", robots: { index: false, follow: false } };

export default async function ResultsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: ResultFilters = {
    kind: ["", "quiz", "assignment"].includes(value("kind")) ? value("kind") : "",
    status: ["", "passed", "failed", "pending", "in_progress", "expired"].includes(value("status")) ? value("status") : "",
    search: value("search").slice(0, 255), course: value("course").slice(0, 128),
    sort: ["newest", "oldest", "grade_high", "grade_low"].includes(value("sort")) ? value("sort") : "newest",
    page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try { initial = await getLearningResults(filters); }
  catch (error) {
    if (error instanceof LearningSessionError && (error.status === 401 || error.status === 403)) return <LoginRequired redirect="/panel/results" verification={error.status === 403} />;
    throw error;
  }
  return <DiscoveryShell activeModule="courses" railIcon="medal" railItems={[{ href: "/panel/certificates/my-achievements", title: "Mes certificats", meta: "Preuves vérifiables" }, { href: "/panel/calendar", title: "Mon calendrier", meta: "Prochaines échéances" }]} railTitle="Progression" searchAction="/panel/results" searchPlaceholder="Rechercher un résultat"><LearningResultsWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
