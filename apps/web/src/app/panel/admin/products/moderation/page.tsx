import { ProductModerationWorkspace } from "@/components/commerce/ProductModerationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getProductModerationQueue, StoreManagementError } from "@/lib/store-management-api";

export const dynamic = "force-dynamic";
type Search = Promise<Record<string,string|string[]|undefined>>;

export default async function ProductModerationPage({ searchParams }: { searchParams: Search }) {
  const values=await searchParams,search=single(values.search),page=positive(single(values.page));
  let initial:Awaited<ReturnType<typeof getProductModerationQueue>>|null=null,accessError=false;
  try{initial=await getProductModerationQueue({search,page})}catch(error){if(error instanceof StoreManagementError&&(error.status===401||error.status===403))accessError=true;else throw error}
  if(accessError||!initial)return <DiscoveryShell activeModule="store"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">Votre compte ne possède pas l’autorisation de modérer les produits.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="store" railIcon="shield-tick" railItems={[{href:"/panel/admin/discount-codes",title:"Codes promotionnels",meta:"Gérer les réductions"},{href:"/panel/admin/offline-payments",title:"Paiements hors ligne",meta:"Contrôler les preuves"},{href:"/panel/admin/financial-journal",title:"Journal financier",meta:"Vérifier les écritures"}]} railTitle="Contrôle de la boutique" searchAction="/panel/admin/products/moderation" searchPlaceholder="Rechercher une soumission"><ProductModerationWorkspace initial={initial}/></DiscoveryShell>;
}
function single(value:string|string[]|undefined){return(Array.isArray(value)?value[0]:value??"").trim()}
function positive(value:string){const result=Number(value);return Number.isSafeInteger(result)&&result>0?result:1}
