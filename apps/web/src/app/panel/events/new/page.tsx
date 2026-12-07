import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { EventAuthoringWorkspace } from "@/components/events/EventAuthoringWorkspace";
import { Icon } from "@/components/theme/Icon";
import { EventManagementError, getEventAuthoringOptions } from "@/lib/event-management-api";

export const dynamic="force-dynamic";
export default async function NewEventPage(){let options:Awaited<ReturnType<typeof getEventAuthoringOptions>>|null=null,access=false;try{options=await getEventAuthoringOptions()}catch(error){if(error instanceof EventManagementError&&(error.status===401||error.status===403))access=true;else throw error}if(access||!options)return <DiscoveryShell activeModule="managed-events"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Création non autorisée</h1><p className="font-12 text-gray-500">Votre compte ne possède pas l’autorisation requise.</p></section></DiscoveryShell>;return <DiscoveryShell activeModule="managed-events" railIcon="calendar" railItems={[{href:"/panel/events",title:"Mes événements",meta:"Retour à la liste"},{href:"/events",title:"Catalogue public",meta:"Voir les publications"}]} railTitle="Édition événementielle"><EventAuthoringWorkspace options={options}/></DiscoveryShell>}
