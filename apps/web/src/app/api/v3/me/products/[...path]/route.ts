import type { NextRequest } from "next/server";
import { proxyStoreManagement } from "@/lib/store-management-proxy";

interface RouteContext { params: Promise<{ path: string[] }>; }
export async function POST(request: NextRequest, context: RouteContext) { return proxyStoreManagement(request, "POST", (await context.params).path); }
export async function PUT(request: NextRequest, context: RouteContext) { return proxyStoreManagement(request, "PUT", (await context.params).path); }
export async function GET(request: NextRequest, context: RouteContext) { return proxyStoreManagement(request, "GET", (await context.params).path); }
export async function PATCH(request: NextRequest, context: RouteContext) { return proxyStoreManagement(request, "PATCH", (await context.params).path); }
export async function DELETE(request: NextRequest, context: RouteContext) { return proxyStoreManagement(request, "DELETE", (await context.params).path); }
