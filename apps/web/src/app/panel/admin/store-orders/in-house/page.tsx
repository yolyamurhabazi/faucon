import type { Metadata } from "next";

import { StoreOrderAdministrationScreen } from "@/components/content/StoreOrderAdministrationScreen";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Commandes maison", robots: { index: false, follow: false } };

export default async function InHouseStoreOrderAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  return <StoreOrderAdministrationScreen inHouse searchParams={searchParams}/>;
}
