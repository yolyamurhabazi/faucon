import type { NextRequest } from "next/server";
import { proxyContactAdministration } from "@/lib/contact-admin-proxy";

interface Context { params: Promise<{ path: string[] }> }
const suffix = async (context: Context) => (await context.params).path.map(encodeURIComponent).join("/");
export async function GET(request: NextRequest, context: Context) { return proxyContactAdministration(request, "GET", await suffix(context)); }
export async function POST(request: NextRequest, context: Context) { return proxyContactAdministration(request, "POST", await suffix(context)); }
export async function DELETE(request: NextRequest, context: Context) { return proxyContactAdministration(request, "DELETE", await suffix(context)); }
