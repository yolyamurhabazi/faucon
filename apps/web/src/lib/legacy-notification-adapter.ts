import type { NextRequest } from "next/server";

import { proxyNotifications } from "@/lib/notification-proxy";

type LegacyNotificationMutation = "read" | "readAll";

function forbidden(message: string) {
  return Response.json({
    success: false,
    error: { code: "forbidden", message },
  }, {
    status: 403,
    headers: { "Cache-Control": "private, no-store" },
  });
}

function csrfFromCookie(request: NextRequest) {
  return request.cookies.get("lms_csrf_v3")?.value?.trim() ?? "";
}

function validateLegacyAjaxMutation(request: NextRequest) {
  if (request.headers.get("x-requested-with")?.toLowerCase() !== "xmlhttprequest") {
    return forbidden("Cette action doit provenir de l’interface de notifications.");
  }

  const fetchSite = request.headers.get("sec-fetch-site")?.toLowerCase();
  if (fetchSite && fetchSite !== "same-origin" && fetchSite !== "none") {
    return forbidden("L’origine de cette action n’est pas autorisée.");
  }

  const origin = request.headers.get("origin");
  if (origin && origin !== request.nextUrl.origin) {
    return forbidden("L’origine de cette action n’est pas autorisée.");
  }

  const csrf = csrfFromCookie(request);
  if (!csrf) return forbidden("Le jeton de sécurité est manquant.");
  return csrf;
}

function legacySuccess(request: NextRequest, mode: LegacyNotificationMutation) {
  if (mode === "read") {
    return Response.json([], {
      status: 200,
      headers: {
        "Cache-Control": "private, no-store",
        "X-LMS-Legacy-Adapter": "notifications-v1",
      },
    });
  }

  const english = request.headers.get("accept-language")?.toLowerCase().startsWith("en") ?? false;
  const title = english ? "Request successful" : "Demande réussie";
  const message = english
    ? "All your notifications have been marked as read."
    : "Toutes vos notifications ont été marquées comme lues.";
  return Response.json({
    code: 200,
    title,
    text: message,
    msg: message,
    timeout: 2000,
  }, {
    status: 200,
    headers: {
      "Cache-Control": "private, no-store",
      "X-LMS-Legacy-Adapter": "notifications-v1",
    },
  });
}

export async function proxyLegacyNotificationMutation(
  request: NextRequest,
  upstreamPath: string,
  mode: LegacyNotificationMutation,
) {
  const validation = validateLegacyAjaxMutation(request);
  if (validation instanceof Response) return validation;

  const upstream = await proxyNotifications(request, upstreamPath, "POST", validation);
  if (!upstream.ok) return upstream;
  return legacySuccess(request, mode);
}
