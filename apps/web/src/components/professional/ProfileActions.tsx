"use client";

import Link from "next/link";
import { useEffect, useMemo, useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { ProfessionalNetworkWorkspaceData, ProfessionalRelationship, RelationshipEnvelope } from "@/lib/relationship-types";

interface Props { accountPublicID: string; profilePublicID: string; profilePath: string }

export function ProfileActions({ accountPublicID, profilePublicID, profilePath }: Props) {
  const [authenticated, setAuthenticated] = useState<boolean | null>(null);
  const [principalID, setPrincipalID] = useState("");
  const [network, setNetwork] = useState<ProfessionalNetworkWorkspaceData | null>(null);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const relationship = useMemo(() => findRelationship(network, accountPublicID), [network, accountPublicID]);
  const following = Boolean(network?.following.some(item => item.person.public_id === accountPublicID));
  const blocked = Boolean(network?.blocked.some(item => item.person.public_id === accountPublicID));
  const isSelf = principalID === accountPublicID;

  const loadNetwork = async () => {
    const response = await fetch("/api/v3/me/network", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
    if (!response.ok) return;
    const payload = await response.json() as RelationshipEnvelope<ProfessionalNetworkWorkspaceData>;
    if (payload.success && payload.data) setNetwork(payload.data);
  };
  useEffect(() => {
    const controller = new AbortController();
    void fetch("/api/v3/auth/me", { credentials: "same-origin", cache: "no-store", signal: controller.signal })
      .then(async response => {
        setAuthenticated(response.ok);
        if (!response.ok) return;
        const payload = await response.json() as { data?: { id?: string } };
        setPrincipalID(payload.data?.id ?? "");
        await loadNetwork();
      }).catch(() => setAuthenticated(false));
    return () => controller.abort();
  }, []);

  const mutate = async (action: string, url: string, method: "POST" | "DELETE", body?: unknown) => {
    if (busy) return;
    setBusy(action); setMessage("");
    try {
      const response = await fetch(url, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": crypto.randomUUID() }, body: method === "POST" ? JSON.stringify(body ?? {}) : undefined });
      const payload = await response.json() as RelationshipEnvelope<unknown>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Action impossible.");
      await loadNetwork();
    } catch (error) { setMessage(error instanceof Error ? error.message : "Action impossible."); }
    finally { setBusy(""); }
  };

  if (authenticated === null) return <div aria-busy="true" className="professional-profile-actions__loading" />;
  if (!authenticated) return <button className="btn btn-primary btn-block" onClick={() => window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: profilePath } }))} type="button"><Icon name="user-add" size={18}/><span>Se connecter pour interagir</span></button>;
  if (isSelf) return <div className="professional-profile-actions"><Link className="btn btn-primary btn-block" href="/panel/professional/portfolio"><Icon name="edit-2" size={18}/><span>Modifier mon portfolio</span></Link><Link className="btn btn-outline-primary btn-block mt-8" href="/panel/professional/network"><Icon name="people" size={18}/><span>Gérer mon réseau</span></Link></div>;

  const relationAction = relationship?.kind === "incoming" ? { label: "Accepter", icon: "tick-circle" as IconName, url: `/api/v3/me/network/connections/${relationship.item.public_id}/respond`, method: "POST" as const, body: { action: "accept" } }
    : relationship ? { label: relationship.kind === "connected" ? "Retirer la relation" : "Annuler l’invitation", icon: relationship.kind === "connected" ? "people" as IconName : "close-circle" as IconName, url: `/api/v3/me/network/connections/${relationship.item.public_id}`, method: "DELETE" as const, body: undefined }
    : { label: "Se connecter", icon: "user-add" as IconName, url: `/api/v3/me/network/connections/${accountPublicID}`, method: "POST" as const, body: {} };

  return <div className="professional-profile-actions">
    {!blocked ? <button className="btn btn-primary btn-block" disabled={Boolean(busy)} onClick={() => void mutate("connection", relationAction.url, relationAction.method, relationAction.body)} type="button"><Icon name={busy === "connection" ? "refresh-2" : relationAction.icon} size={18}/><span>{relationAction.label}</span></button> : null}
    {!blocked ? <button className="btn btn-outline-primary btn-block mt-8" disabled={Boolean(busy)} onClick={() => void mutate("follow", `/api/v3/me/network/follows/${accountPublicID}`, "POST", {})} type="button"><Icon name={busy === "follow" ? "refresh-2" : following ? "eye-slash" : "eye"} size={18}/><span>{following ? "Ne plus suivre" : "Suivre"}</span></button> : null}
    {!blocked ? <Link className="btn btn-outline-primary btn-block mt-8" href="/panel/professional/messages"><Icon name="messages" size={18}/><span>Discuter</span></Link> : null}
    {!blocked ? <a className="btn btn-outline-primary btn-block mt-8" href={`/panel/freelance?freelancer=${encodeURIComponent(profilePublicID)}`}><Icon name="send-2" size={18}/><span>Proposer une mission</span></a> : null}
    <button className="professional-profile-actions__safety mt-8" disabled={Boolean(busy)} onClick={() => { if (blocked || window.confirm("Bloquer ce profil coupera les relations et les interactions. Continuer ?")) void mutate("block", `/api/v3/me/network/blocks/${accountPublicID}`, blocked ? "DELETE" : "POST", blocked ? undefined : { reason: "Bloqué depuis le portfolio" }); }} type="button"><Icon name={blocked ? "shield-tick" : "shield-security"} size={16}/>{blocked ? "Débloquer ce profil" : "Bloquer ce profil"}</button>
    {message ? <small className="professional-profile-actions__message" role="status">{message}</small> : null}
  </div>;
}

function findRelationship(network: ProfessionalNetworkWorkspaceData | null, accountID: string): { kind: "incoming" | "outgoing" | "connected"; item: ProfessionalRelationship } | null {
  if (!network) return null;
  for (const [kind, items] of [["incoming", network.incoming], ["outgoing", network.outgoing], ["connected", network.connections]] as const) {
    const item = items.find(entry => entry.person.public_id === accountID);
    if (item) return { kind, item };
  }
  return null;
}

function csrfToken() { const raw = document.cookie.split(";").map(value => value.trim()).find(value => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
