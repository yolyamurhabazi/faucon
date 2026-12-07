import type { Metadata } from "next";

import { StoreOrderAdministrationScreen } from "@/components/content/StoreOrderAdministrationScreen";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Commandes de la boutique", robots: { index: false, follow: false } };

export default async function StoreOrderAdministrationPage({ searchParams }: { searchParams: Promise<Record<string, string | string[] | undefined>> }) {
  return <StoreOrderAdministrationScreen inHouse={false} searchParams={searchParams}/>;
}
