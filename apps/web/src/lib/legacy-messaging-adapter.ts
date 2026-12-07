import type { NextRequest } from "next/server";

import type {
  MessagingEnvelope,
  MessagingParticipant,
  MessagingRecipientPage,
  MessagingWorkspaceData,
  ProfessionalConversation,
  ProfessionalMessage,
} from "@/lib/messaging-types";
import { proxyMessaging } from "@/lib/messaging-proxy";

type ReadMode = "workspace" | "unread" | "recipients" | "conversation" | "search";
type MutationMode = "read" | "readAll" | "preferences" | "send" | "start";

type LegacyParticipant = {
  publicId: string;
  username?: string;
  name: string;
  avatar?: string;
  profileUrl: string | null;
  professionalTitle?: string;
};

function participant(item: MessagingParticipant): LegacyParticipant {
  return {
    publicId: item.public_id,
    username: item.username,
    name: item.display_name,
    avatar: item.avatar,
    profileUrl: item.portfolio_slug ? `/portfolio/${encodeURIComponent(item.portfolio_slug)}` : null,
    professionalTitle: item.professional_title,
  };
}

function message(item: ProfessionalMessage) {
  return {
    publicId: item.public_id,
    body: item.body,
    type: item.type,
    sentAt: item.sent_at,
    mine: item.mine,
    sender: item.sender ? {
      publicId: item.sender.public_id,
      username: item.sender.username,
      name: item.sender.display_name,
      avatar: item.sender.avatar,
    } : null,
    replyTo: item.reply_to ? { publicId: item.reply_to.public_id, body: item.reply_to.body } : null,
  };
}

function conversation(item: ProfessionalConversation) {
  return {
    publicId: item.public_id,
    title: item.title,
    avatar: item.avatar,
    lastMessage: item.last_message,
    updatedAt: item.updated_at,
    unread: item.unread,
    type: item.type,
    muted: item.muted,
    archived: item.archived,
    participants: item.participants.map(participant),
    messages: item.messages?.map(message),
    hasMore: item.has_more,
    nextBefore: item.next_before,
  };
}

function legacyData(mode: ReadMode, data: unknown) {
  if (mode === "workspace") {
    const workspace = data as MessagingWorkspaceData;
    return {
      conversations: workspace.conversations.map(conversation),
      activeConversation: workspace.active_conversation ? conversation(workspace.active_conversation) : null,
      unreadTotal: workspace.unread_total,
      nextCursor: workspace.next_cursor ?? null,
    };
  }
  if (mode === "conversation") return conversation(data as ProfessionalConversation);
  if (mode === "recipients") {
    const page = data as MessagingRecipientPage;
    return { recipients: page.recipients.map(participant) };
  }
  if (mode === "search") {
    const result = data as { messages: ProfessionalMessage[] };
    return { messages: result.messages.map(message) };
  }
  return data;
}

function mutationData(mode: MutationMode, data: unknown) {
  if (mode === "start") {
    const item = data as ProfessionalConversation;
    return {
      redirect_url: `/panel/professional/messages/${item.public_id}`,
      conversation_public_id: item.public_id,
    };
  }
  if (mode === "send") {
    const result = data as { message: ProfessionalMessage; reused?: boolean };
    return { message: message(result.message), reused: result.reused ?? false };
  }
  if (mode === "preferences") {
    const item = data as ProfessionalConversation;
    return { publicId: item.public_id, muted: item.muted, archived: item.archived };
  }
  return data;
}

async function fields(request: NextRequest, maximumBytes = 32 * 1024) {
  const declared = Number(request.headers.get("content-length") ?? "0");
  if (Number.isFinite(declared) && declared > maximumBytes) throw new Error("payload_too_large");

  const contentType = request.headers.get("content-type")?.toLowerCase() ?? "";
  if (contentType.includes("multipart/form-data")) {
    const values: Record<string, string> = {};
    const form = await request.formData();
    for (const [key, value] of form.entries()) {
      if (typeof value === "string") values[key] = value;
    }
    return values;
  }

  const raw = await request.text();
  if (new TextEncoder().encode(raw).byteLength > maximumBytes) throw new Error("payload_too_large");
  if (!raw.trim()) return {};
  if (contentType.includes("application/json")) {
    const parsed = JSON.parse(raw) as Record<string, unknown>;
    const values: Record<string, string> = {};
    for (const [key, value] of Object.entries(parsed)) {
      if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") values[key] = String(value);
    }
    return values;
  }
  return Object.fromEntries(new URLSearchParams(raw));
}

function invalidPayload(error: unknown) {
  const tooLarge = error instanceof Error && error.message === "payload_too_large";
  return Response.json({
    success: false,
    error: {
      code: tooLarge ? "payload_too_large" : "validation_failed",
      message: tooLarge ? "The request is too large." : "The request payload is invalid.",
    },
  }, {
    status: tooLarge ? 413 : 422,
    headers: { "Cache-Control": "private, no-store" },
  });
}

async function transformedMutation(request: NextRequest, upstreamPath: string, mode: MutationMode, bodyOverride?: string) {
  const upstream = await proxyMessaging(request, upstreamPath, mode === "preferences" ? "PATCH" : "POST", 32 * 1024, bodyOverride);
  if (!upstream.ok) return upstream;
  try {
    const payload = await upstream.json() as MessagingEnvelope<unknown>;
    return Response.json({
      success: true,
      data: mutationData(mode, payload.data),
      html: {},
      meta: { ...(payload.meta ?? {}), adapter: "legacy_messaging_v1" },
      message: null,
    }, {
      status: upstream.status,
      headers: { "Cache-Control": "private, no-store" },
    });
  } catch {
    return Response.json({
      success: false,
      error: { code: "upstream_contract_invalid", message: "The messaging response is invalid." },
    }, {
      status: 502,
      headers: { "Cache-Control": "private, no-store" },
    });
  }
}

export async function proxyLegacyMessagingRead(request: NextRequest, upstreamPath: string, mode: ReadMode) {
  const upstream = await proxyMessaging(request, upstreamPath, "GET");
  if (!upstream.ok) return upstream;

  try {
    const payload = await upstream.json() as MessagingEnvelope<unknown>;
    return Response.json({
      success: true,
      data: legacyData(mode, payload.data),
      meta: { ...(payload.meta ?? {}), adapter: "legacy_messaging_v1" },
    }, {
      status: upstream.status,
      headers: { "Cache-Control": "private, no-store" },
    });
  } catch {
    return Response.json({
      success: false,
      error: { code: "upstream_contract_invalid", message: "The messaging response is invalid." },
    }, {
      status: 502,
      headers: { "Cache-Control": "private, no-store" },
    });
  }
}

export async function proxyLegacyMessagingMutation(request: NextRequest, upstreamPath: string, mode: "read" | "readAll" | "start") {
  return transformedMutation(request, upstreamPath, mode);
}

export async function proxyLegacyMessagingPreferences(request: NextRequest, upstreamPath: string) {
  try {
    const input = await fields(request, 4 * 1024);
    const payload: Record<string, boolean> = {};
    for (const key of ["muted", "archived"] as const) {
      if (!(key in input)) continue;
      if (["1", "true", "on", "yes"].includes(input[key].toLowerCase())) payload[key] = true;
      else if (["0", "false", "off", "no"].includes(input[key].toLowerCase())) payload[key] = false;
      else throw new Error("validation_failed");
    }
    return transformedMutation(request, upstreamPath, "preferences", JSON.stringify(payload));
  } catch (error) {
    return invalidPayload(error);
  }
}

export async function proxyLegacyMessagingSend(request: NextRequest, upstreamPath: string) {
  try {
    const input = await fields(request);
    const payload: { body?: string; reply_to_public_id?: string; reply_to_legacy_id?: number } = { body: input.body };
    if (input.reply_to_public_id) payload.reply_to_public_id = input.reply_to_public_id;
    if (input.reply_to_id) {
      const legacyID = Number(input.reply_to_id);
      if (!Number.isSafeInteger(legacyID) || legacyID < 1) throw new Error("validation_failed");
      payload.reply_to_legacy_id = legacyID;
    }
    return transformedMutation(request, upstreamPath, "send", JSON.stringify(payload));
  } catch (error) {
    return invalidPayload(error);
  }
}
