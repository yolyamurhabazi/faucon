import type { Metadata } from "next";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginSessionAdministrationWorkspace } from "@/components/identity/LoginSessionAdministrationWorkspace";
import { Icon } from "@/components/theme/Icon";
import { getAdminLoginSessions, SessionAdministrationError, type LoginSessionFilters } from "@/lib/session-administration-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Historique des connexions", robots: { index: false, follow: false } };

export default async function LoginSessionsPage({ searchParams }: { searchParams: Promise<Record<string,string|string[]|undefined>> }) {
  const values=await searchParams;const value=(key:string)=>(Array.isArray(values[key])?values[key][0]:values[key]??"").trim();
  const filters:LoginSessionFilters={search:value("search").slice(0,160),source:["","native","legacy"].includes(value("source"))?value("source"):"",status:["","active","revoked","expired","archived"].includes(value("status"))?value("status"):"",from:/^\d{4}-\d{2}-\d{2}$/.test(value("from"))?value("from"):"",to:/^\d{4}-\d{2}-\d{2}$/.test(value("to"))?value("to"):"",page:/^[1-9][0-9]{0,5}$/.test(value("page"))?Number(value("page")):1};
  let initial;try{initial=await getAdminLoginSessions(filters);}catch(error){if(error instanceof SessionAdministrationError&&(error.status===401||error.status===403))initial=null;else throw error;}
  if(!initial)return <DiscoveryShell activeModule="login-sessions-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission de consulter l’historique des connexions est nécessaire.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="login-sessions-admin" railIcon="shield-security" railItems={[{href:"/panel/security/sessions",title:"Mes appareils",meta:"Sécurité personnelle"},{href:"/panel/admin/accounts",title:"Comptes utilisateurs",meta:"Accès et rôles"},{href:"/panel/admin/operations",title:"Santé des opérations",meta:"Services et files"}]} railTitle="Sécurité des identités" searchAction="/panel/admin/login-sessions" searchPlaceholder="Rechercher un compte"><LoginSessionAdministrationWorkspace filters={filters} initial={initial}/></DiscoveryShell>;
}
