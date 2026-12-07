import { ContactAdminWorkspace } from "@/components/contact/ContactAdminWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { ContactAdminError, getAdminContactMessages } from "@/lib/contact-admin-api";

export const dynamic = "force-dynamic";
type Search = Promise<Record<string, string | string[] | undefined>>;

export default async function ContactMessagesAdminPage({ searchParams }: { searchParams: Search }) {
  const values = await searchParams;
  const filters = { search: single(values.search).slice(0, 200), status: single(values.status) };
  const page = positive(single(values.page));
  let initial: Awaited<ReturnType<typeof getAdminContactMessages>> | null = null;
  let denied = false;
  try { initial = await getAdminContactMessages({ ...filters, page }); }
  catch (error) { if (error instanceof ContactAdminError && (error.status === 401 || error.status === 403)) denied = true; else throw error; }
  if (denied || !initial) return <DiscoveryShell activeModule="contact"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44} /><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">Votre compte ne possède pas l’autorisation de gérer les messages de contact.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="contact" railIcon="message-notif" railItems={[{ href: "/contact", title: "Formulaire public", meta: "Contrôler le parcours visiteur" }, { href: "/panel/admin/operations", title: "Santé opérationnelle", meta: "Surveiller les workers" }, { href: "/panel/notifications", title: "Notifications", meta: "Consulter les alertes" }]} railTitle="Relation utilisateurs" searchAction="/panel/admin/contact-messages" searchPlaceholder="Rechercher un message"><ContactAdminWorkspace filters={filters} initial={initial} /></DiscoveryShell>;
}
function single(value: string | string[] | undefined) { return (Array.isArray(value) ? value[0] : value ?? "").trim(); }
function positive(value: string) { const result = Number(value); return Number.isSafeInteger(result) && result > 0 ? result : 1; }
