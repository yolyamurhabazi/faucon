import type { Metadata } from "next";

import { StoreProductAdministrationScreen } from "@/components/content/StoreProductAdministrationScreen";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Produits maison", robots: { index: false, follow: false } };

export default async function InHouseStoreProductAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  return <StoreProductAdministrationScreen inHouse searchParams={searchParams}/>;
}
