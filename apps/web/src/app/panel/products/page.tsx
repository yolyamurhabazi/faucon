import { ProductManagementWorkspace } from "@/components/commerce/ProductManagementWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getOwnedProducts, StoreManagementError } from "@/lib/store-management-api";
import { getProductCategories } from "@/lib/store-api";

export const dynamic = "force-dynamic";
type Search = Promise<Record<string,string|string[]|undefined>>;

export default async function ProductsPanelPage({ searchParams }: { searchParams: Search }) {
  const values=await searchParams,status=single(values.status),search=single(values.search),page=positive(single(values.page));
  let loaded:Awaited<ReturnType<typeof getOwnedProducts>>|null=null,categories:Awaited<ReturnType<typeof getProductCategories>>=[];let accessError=false;
  try{[loaded,categories]=await Promise.all([getOwnedProducts({status,search,page}),getProductCategories()])}catch(error){if(error instanceof StoreManagementError&&(error.status===401||error.status===403))accessError=true;else throw error}
  if(accessError||!loaded)return <DiscoveryShell activeModule="store"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès vendeur requis</h1><p className="font-12 text-gray-500 mb-0">Connectez-vous avec un compte autorisé à gérer les produits.</p></section></DiscoveryShell>;
  return <DiscoveryShell activeModule="store" railIcon="shopping-bag" railItems={[{href:"/panel/products/fulfillments",title:"Livraisons produits",meta:"Commandes à préparer"},{href:"/products",title:"Boutique publique",meta:"Voir le catalogue"},{href:"/panel/purchases",title:"Mes achats",meta:"Historique des commandes"},{href:"/cart",title:"Mon panier",meta:"Sélection actuelle"}]} railTitle="Boutique professionnelle" searchAction="/panel/products" searchPlaceholder="Rechercher un produit"><ProductManagementWorkspace categories={categories} initial={loaded}/></DiscoveryShell>;
}
function single(value:string|string[]|undefined){return(Array.isArray(value)?value[0]:value??"").trim()}
function positive(value:string){const result=Number(value);return Number.isSafeInteger(result)&&result>0?result:1}
