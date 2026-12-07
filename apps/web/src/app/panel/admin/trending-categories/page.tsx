import type { Metadata } from "next";

import { TrendingCategoryAdministrationWorkspace } from "@/components/content/TrendingCategoryAdministrationWorkspace";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { getTrendingCategoryAdministration, TrendingCategoryAdministrationError } from "@/lib/trending-category-administration-api";

export const dynamic="force-dynamic";
export const metadata:Metadata={title:"Administration des catégories tendances",robots:{index:false,follow:false}};
export default async function TrendingCategoryAdministrationPage({searchParams}:{searchParams:Promise<Record<string,string|string[]|undefined>>}){
  const values=await searchParams;const value=(key:string)=>(Array.isArray(values[key])?values[key][0]:values[key]??"").trim();const search=value("search").slice(0,160);const page=/^[1-9][0-9]{0,5}$/.test(value("page"))?Number(value("page")):1;const mode=value("mode")==="create"?"create":"edit";const requestedTrend=/^(?:-?[1-9][0-9]{0,18}|[0-9a-f-]{36})$/i.test(value("trend"))?value("trend"):"";let initial;
  try{initial=await getTrendingCategoryAdministration(search,page)}catch(error){if(error instanceof TrendingCategoryAdministrationError&&(error.status===401||error.status===403)){return <DiscoveryShell activeModule="trending-categories-admin"><section className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h1 className="font-24 mt-12">Accès administrateur requis</h1><p className="font-12 text-gray-500 mb-0">La permission d’administrer les catégories tendances est nécessaire.</p></section></DiscoveryShell>}throw error}
  return <DiscoveryShell activeModule="trending-categories-admin" railIcon="status-up" railItems={[{href:"/panel/admin/categories",title:"Catégories",meta:"Administrer la structure pédagogique"},{href:"/panel/admin/tags",title:"Tags",meta:"Classer les contenus"},{href:"/classes",title:"Catalogue",meta:"Voir la découverte publique"}]} railTitle="Découverte éditoriale" searchAction="/panel/admin/trending-categories" searchPlaceholder="Rechercher une tendance"><TrendingCategoryAdministrationWorkspace initial={initial} initialMode={mode} initialTrend={requestedTrend} search={search}/></DiscoveryShell>
}
