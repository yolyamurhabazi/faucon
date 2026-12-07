import type { NextRequest } from "next/server";
import { proxyStoreManagement } from "@/lib/store-management-proxy";

export async function GET(request: NextRequest) { return proxyStoreManagement(request, "GET"); }
export async function POST(request: NextRequest) { return proxyStoreManagement(request, "POST"); }
