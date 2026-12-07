import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { InstructorApplicationAdministrationWorkspace } from "@/components/instructor/InstructorApplicationAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { getAdminInstructorApplications, InstructorApplicationAdministrationError, type InstructorApplicationAdminFilters } from "@/lib/instructor-application-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Candidatures formateur", robots: { index: false, follow: false } };

export default async function InstructorApplicationAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  const values = await searchParams;
  const value = (key: string) => (Array.isArray(values[key]) ? values[key][0] : values[key] ?? "").trim();
  const status = value("status"), role = value("role");
  const filters: InstructorApplicationAdminFilters = {
    search: value("search").slice(0, 160),
    status: ["", "draft", "pending", "pending_pay_package", "changes_requested", "accepted", "rejected", "withdrawn"].includes(status) ? status as InstructorApplicationAdminFilters["status"] : "",
    role: ["", "teacher", "organization"].includes(role) ? role as InstructorApplicationAdminFilters["role"] : "",
    page: /^[1-9][0-9]{0,5}$/.test(value("page")) ? Number(value("page")) : 1,
  };
  let initial;
  try { initial = await getAdminInstructorApplications(filters); }
  catch (error) { if (error instanceof InstructorApplicationAdministrationError && (error.status === 401 || error.status === 403)) initial = null; else throw error; }
  if (!initial) return <DiscoveryShell activeModule="instructor-applications-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="teacher" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de consulter les candidatures formateur est nécessaire.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="instructor-applications-admin" railIcon="teacher" railItems={[{ href: "/panel/admin/accounts", title: "Comptes utilisateurs", meta: "Rôles et identités" }, { href: "/instructors", title: "Formateurs publics", meta: "Contrôler le résultat publié" }, { href: "/panel/admin/operations", title: "Santé des opérations", meta: "Audit et notifications" }]} railTitle="Modération des candidatures" searchAction="/panel/admin/instructor-applications" searchPlaceholder="Rechercher une candidature"><InstructorApplicationAdministrationWorkspace filters={filters} initial={initial}/></DiscoveryShell>;
}
