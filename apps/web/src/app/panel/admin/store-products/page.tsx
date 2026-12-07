import type { Metadata } from "next";

import { StoreProductAdministrationScreen } from "@/components/content/StoreProductAdministrationScreen";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Produits de la boutique", robots: { index: false, follow: false } };

export default async function StoreProductAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  return <StoreProductAdministrationScreen inHouse={false} searchParams={searchParams}/>;
}
