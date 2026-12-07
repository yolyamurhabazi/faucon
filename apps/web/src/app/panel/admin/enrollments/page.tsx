import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { AdminEnrollmentWorkspace, type AdminEnrollmentFilters } from "@/components/learning/AdminEnrollmentWorkspace";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { getAdminEnrollments, LearningSessionError } from "@/lib/learning-session-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Gestion des inscriptions", robots: { index: false, follow: false } };

export default async function AdminEnrollmentsPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => typeof values[key] === "string" ? values[key] : "";
  const filters: AdminEnrollmentFilters = {
    status: ["", "active", "completed", "expired", "revoked"].includes(value("status")) ? value("status") : "",
    source: ["", "purchase", "free", "manual", "gift", "bundle", "subscription", "installment"].includes(value("source")) ? value("source") : "",
    search: value("search").slice(0, 255), course: value("course").slice(0, 128),
    page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try { initial = await getAdminEnrollments(filters); }
  catch (error) {
    if (error instanceof LearningSessionError && error.status === 401) return <LoginRequired redirect="/panel/admin/enrollments" />;
    if (error instanceof LearningSessionError && error.status === 403) return <DiscoveryShell activeModule="courses"><section className="bg-white rounded-16 p-40 text-center"><h1 className="font-24">Accès administrateur requis</h1><p className="text-gray-500 mb-0">Votre compte ne possède pas le rôle administrateur nécessaire pour gérer les inscriptions.</p></section></DiscoveryShell>;
    throw error;
  }
  return <DiscoveryShell activeModule="courses" railIcon="shield-tick" railItems={[{ href: "/panel/courses", title: "Cours formateur", meta: "Rapports pédagogiques" }, { href: "/panel/results", title: "Résultats", meta: "Évaluations personnelles" }, { href: "/panel/calendar", title: "Calendrier", meta: "Sessions et échéances" }]} railTitle="Administration pédagogique" searchAction="/panel/admin/enrollments" searchPlaceholder="Rechercher une inscription"><AdminEnrollmentWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
