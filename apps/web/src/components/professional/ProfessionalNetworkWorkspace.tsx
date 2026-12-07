"use client";

import Image from "next/image";
import Link from "next/link";
import type { Route } from "next";
import { useMemo, useState, type ReactNode } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { ProfessionalNetworkPerson, ProfessionalNetworkWorkspaceData, RelationshipEnvelope } from "@/lib/relationship-types";

type Tab = "connections" | "invitations" | "following" | "suggestions" | "blocked";
const tabs: { key: Tab; label: string; icon: IconName }[] = [
  { key: "connections", label: "Relations", icon: "people" },
  { key: "invitations", label: "Invitations", icon: "user-add" },
  { key: "following", label: "Abonnements", icon: "eye" },
  { key: "suggestions", label: "Suggestions", icon: "magic-star" },
  { key: "blocked", label: "Bloqués", icon: "shield-security" },
];

export function ProfessionalNetworkWorkspace({ initial }: { initial: ProfessionalNetworkWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [active, setActive] = useState<Tab>(initial.incoming.length ? "invitations" : "connections");
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const invitations = useMemo(() => [...workspace.incoming, ...workspace.outgoing], [workspace]);
  const items = active === "invitations" ? invitations : active === "suggestions" ? workspace.suggestions : workspace[active];

  const refresh = async () => {
    const response = await fetch("/api/v3/me/network", { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
    const payload = await response.json() as RelationshipEnvelope<ProfessionalNetworkWorkspaceData>;
    if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Actualisation impossible.");
    setWorkspace(payload.data);
  };
  const mutate = async (key: string, url: string, method: "POST" | "DELETE", body?: unknown, success = "Action enregistrée.") => {
    if (busy) return;
    setBusy(key); setMessage("");
    try {
      const response = await fetch(url, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": crypto.randomUUID() }, body: method === "POST" ? JSON.stringify(body ?? {}) : undefined });
      const payload = await response.json() as RelationshipEnvelope<unknown>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Action impossible.");
      await refresh(); setMessage(success);
    } catch (error) { setMessage(error instanceof Error ? error.message : "Action impossible."); }
    finally { setBusy(""); }
  };

  return <main className="network-workspace" aria-busy={Boolean(busy)}>
    <header className="network-workspace__hero bg-white rounded-24 p-24">
      <span><Icon name="profile-2user" size={29}/></span>
      <div><small>RÉSEAU PROFESSIONNEL</small><h1>Mes relations</h1><p>Construisez un réseau utile autour de vos compétences, projets et objectifs.</p></div>
      <Link className="btn btn-outline-primary" href="/portfolios"><Icon name="search-normal" size={17}/>Explorer les profils</Link>
    </header>
    <section className="network-workspace__metrics mt-16" aria-label="Résumé du réseau">
      <Metric icon="people" label="Relations" value={workspace.counts.connections}/><Metric icon="user-add" label="À traiter" value={workspace.counts.incoming}/><Metric icon="eye" label="Abonnements" value={workspace.counts.following}/><Metric icon="shield-security" label="Bloqués" value={workspace.counts.blocked}/>
    </section>
    <section className="network-workspace__panel bg-white rounded-20 mt-16">
      <nav className="network-workspace__tabs" aria-label="Espaces du réseau">{tabs.map(tab => <button aria-current={active === tab.key ? "page" : undefined} className={active === tab.key ? "is-active" : ""} key={tab.key} onClick={() => setActive(tab.key)} type="button"><Icon name={tab.icon} size={18}/><span>{tab.label}</span>{tab.key === "invitations" && workspace.counts.incoming ? <b>{workspace.counts.incoming}</b> : null}</button>)}</nav>
      {message ? <p className="network-workspace__notice" role="status">{message}</p> : null}
      <div className="network-workspace__list">{items.map(item => {
        const relationship = "person" in item ? item : undefined;
        const person = relationship ? relationship.person : item as ProfessionalNetworkPerson;
        const incoming = relationship ? workspace.incoming.some(entry => entry.public_id === relationship.public_id) : false;
        const outgoing = relationship ? workspace.outgoing.some(entry => entry.public_id === relationship.public_id) : false;
        return <PersonCard key={`${active}-${relationship?.public_id ?? person.public_id}`} person={person}>
          {active === "connections" && relationship ? <><Link className="btn btn-sm btn-primary" href="/panel/professional/messages"><Icon name="message" size={16}/>Discuter</Link><Action busy={busy} icon="trash" id={`remove-${relationship.public_id}`} label="Retirer" onClick={() => void mutate(`remove-${relationship.public_id}`, `/api/v3/me/network/connections/${relationship.public_id}`, "DELETE", undefined, "Relation retirée.")}/></> : null}
          {active === "invitations" && incoming && relationship ? <><Action busy={busy} icon="tick-circle" id={`accept-${relationship.public_id}`} label="Accepter" primary onClick={() => void mutate(`accept-${relationship.public_id}`, `/api/v3/me/network/connections/${relationship.public_id}/respond`, "POST", { action: "accept" }, "Invitation acceptée.")}/><Action busy={busy} icon="close-circle" id={`decline-${relationship.public_id}`} label="Refuser" onClick={() => void mutate(`decline-${relationship.public_id}`, `/api/v3/me/network/connections/${relationship.public_id}/respond`, "POST", { action: "decline" }, "Invitation refusée.")}/></> : null}
          {active === "invitations" && outgoing && relationship ? <Action busy={busy} icon="close-circle" id={`cancel-${relationship.public_id}`} label="Annuler" onClick={() => void mutate(`cancel-${relationship.public_id}`, `/api/v3/me/network/connections/${relationship.public_id}`, "DELETE", undefined, "Invitation annulée.")}/> : null}
          {active === "following" ? <Action busy={busy} icon="eye-slash" id={`follow-${person.public_id}`} label="Ne plus suivre" onClick={() => void mutate(`follow-${person.public_id}`, `/api/v3/me/network/follows/${person.public_id}`, "POST", {}, "Abonnement retiré.")}/> : null}
          {active === "suggestions" ? <><Action busy={busy} icon="user-add" id={`connect-${person.public_id}`} label="Se connecter" primary onClick={() => void mutate(`connect-${person.public_id}`, `/api/v3/me/network/connections/${person.public_id}`, "POST", {}, "Invitation envoyée.")}/><Action busy={busy} icon="eye" id={`follow-${person.public_id}`} label="Suivre" onClick={() => void mutate(`follow-${person.public_id}`, `/api/v3/me/network/follows/${person.public_id}`, "POST", {}, "Profil suivi.")}/></> : null}
          {active === "blocked" ? <Action busy={busy} icon="shield-tick" id={`unblock-${person.public_id}`} label="Débloquer" onClick={() => void mutate(`unblock-${person.public_id}`, `/api/v3/me/network/blocks/${person.public_id}`, "DELETE", undefined, "Compte débloqué.")}/> : null}
        </PersonCard>;
      })}</div>
      {!items.length ? <div className="network-workspace__empty"><Icon name={tabs.find(tab => tab.key === active)?.icon ?? "people"} size={38}/><strong>Aucun élément ici.</strong><span>Les nouvelles relations apparaîtront automatiquement dans cet espace.</span></div> : null}
    </section>
  </main>;
}

function Metric({ icon, label, value }: { icon: IconName; label: string; value: number }) { return <article className="bg-white rounded-16"><Icon name={icon} size={22}/><div><strong>{value}</strong><span>{label}</span></div></article>; }
function Action({ busy, icon, id, label, onClick, primary = false }: { busy: string; icon: IconName; id: string; label: string; onClick: () => void; primary?: boolean }) { return <button className={`btn btn-sm ${primary ? "btn-primary" : "btn-outline-primary"}`} disabled={Boolean(busy)} onClick={onClick} type="button"><Icon name={busy === id ? "refresh-2" : icon} size={16}/>{busy === id ? "Patientez…" : label}</button>; }
function PersonCard({ person, children }: { person: ProfessionalNetworkPerson; children: ReactNode }) {
  const href = person.profile_slug ? `/portfolio/${person.profile_slug}` : `/portfolios?search=${encodeURIComponent(person.display_name)}`;
  const [failed, setFailed] = useState(false);
  const avatar = person.avatar ? `/${person.avatar.replace(/^\/+/, "")}` : "";
  return <article className="network-person"><Link className="network-person__identity" href={href as Route}><span className="network-person__avatar">{avatar && !failed ? <Image alt="" fill onError={() => setFailed(true)} sizes="54px" src={avatar} unoptimized/> : <Icon name="profile-circle" size={30}/>}</span><span><strong>{person.display_name}{person.contact_verified ? <Icon name="tick-circle" size={14}/> : null}</strong><small>{person.professional_title || "Profil professionnel"}</small></span></Link><div className="network-person__actions">{children}</div></article>;
}
function csrfToken() { const raw = document.cookie.split(";").map(value => value.trim()).find(value => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
