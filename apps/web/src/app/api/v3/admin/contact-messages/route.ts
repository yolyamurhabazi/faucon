import type { NextRequest } from "next/server";
import { proxyContactAdministration } from "@/lib/contact-admin-proxy";

export async function GET(request: NextRequest) { return proxyContactAdministration(request, "GET"); }
