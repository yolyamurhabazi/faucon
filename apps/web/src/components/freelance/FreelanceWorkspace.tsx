"use client";

import { useState, type FormEvent, type ReactNode } from "react";

import { Icon } from "@/components/theme/Icon";
import type { FreelanceContract, FreelanceEnvelope, FreelanceMilestone, FreelanceMission, FreelanceMutation, FreelanceProposal, FreelanceWorkspaceData } from "@/lib/freelance-types";

type Tab = "missions" | "mine" | "services" | "proposals" | "contracts";
const emptyMission = { title: "", description: "", budget_min: "", budget_max: "", currency: "USD", budget_type: "fixed", deadline: "", visibility: "public" };
const emptyService = { title: "", description: "", cover_path: "", tier: "basic", package_title: "", package_description: "", price: "", currency: "USD", delivery_days: "7", revisions: "1", deliverables: "" };

function csrfToken() { const value = document.cookie.split("; ").find((item) => item.startsWith("lms_csrf_v3=")); return value ? decodeURIComponent(value.slice(value.indexOf("=") + 1)) : ""; }

async function api<T>(path: string, init: RequestInit = {}) {
  const headers = new Headers(init.headers); headers.set("Accept", "application/json");
  if (init.method === "POST") { headers.set("Content-Type", "application/json"); headers.set("X-CSRF-Token", csrfToken()); headers.set("Idempotency-Key", crypto.randomUUID()); }
  const response = await fetch(path, { ...init, headers, credentials: "same-origin", cache: "no-store" });
  const payload = await response.json() as FreelanceEnvelope<T>;
  if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname + location.search } }));
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "Action impossible pour le moment.");
  return payload.data;
}

export function FreelanceWorkspace({ initial }: { initial: FreelanceWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [tab, setTab] = useState<Tab>("missions");
  const [mission, setMission] = useState(emptyMission);
  const [service, setService] = useState(emptyService);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");

  const refresh = async (page = workspace.pagination.current_page) => setWorkspace(await api<FreelanceWorkspaceData>(`/api/v3/me/freelance?page=${page}&per_page=12`));
  const mutate = async (key: string, path: string, body: Record<string, unknown> = {}) => {
    if (busy) return false;
    setBusy(key); setMessage("");
    try { await api<FreelanceMutation>(path, { method: "POST", body: JSON.stringify(body) }); await refresh(); return true; }
    catch (error) { setMessage(error instanceof Error ? error.message : "Action impossible."); return false; }
    finally { setBusy(""); }
  };

  const createMission = async (event: FormEvent) => {
    event.preventDefault();
    const success = await mutate("mission-create", "/api/v3/me/freelance/missions", {
      title: mission.title, description: mission.description,
      budget_min_minor: optionalMinor(mission.budget_min, mission.currency), budget_max_minor: optionalMinor(mission.budget_max, mission.currency),
      currency: mission.currency.toUpperCase(), budget_type: mission.budget_type, deadline: mission.deadline, visibility: mission.visibility,
    });
    if (success) { setMission(emptyMission); setMessage("La mission est publiée."); }
  };

  const createService = async (event: FormEvent) => {
    event.preventDefault();
    const success = await mutate("service-create", "/api/v3/me/freelance/services", {
      title: service.title, description: service.description, cover_path: service.cover_path, tier: service.tier,
      package_title: service.package_title, package_description: service.package_description, price_minor: toMinor(service.price, service.currency),
      currency: service.currency.toUpperCase(), delivery_days: Number(service.delivery_days), revisions: Number(service.revisions),
      deliverables: service.deliverables.split("\n").map((value) => value.trim()).filter(Boolean),
    });
    if (success) { setService(emptyService); setMessage("Le service et son forfait sont publiés."); }
  };

  const loadPage = async (page: number) => {
    if (busy || page < 1 || page > workspace.pagination.last_page) return;
    setBusy("page"); setMessage("");
    try { await refresh(page); history.pushState({ freelancePage: page }, "", page === 1 ? "/panel/freelance" : `/panel/freelance?page=${page}`); document.querySelector("#freelance-title")?.scrollIntoView({ behavior: "smooth" }); }
    catch (error) { setMessage(error instanceof Error ? error.message : "Chargement impossible."); }
    finally { setBusy(""); }
  };

  const tabs: Array<[Tab, string, number]> = [
    ["missions", "Missions", workspace.pagination.total], ["mine", "Mes missions", workspace.my_missions.length],
    ["services", "Services", workspace.my_services.length], ["proposals", "Propositions", workspace.my_proposals.length + workspace.received_proposals.length],
    ["contracts", "Contrats", workspace.contracts.length],
  ];

  return <section aria-busy={Boolean(busy)} className="freelance-workspace">
    <header className="freelance-workspace__heading"><div><span>MARKETPLACE PROFESSIONNELLE</span><h1 id="freelance-title"><Icon name="briefcase" size={27}/>Espace freelance</h1><p>Publiez, négociez et livrez sans quitter votre tableau de bord.</p></div><a className="btn btn-outline-primary" href="/freelancers"><Icon name="people" size={18}/>Explorer les talents</a></header>
    <nav aria-label="Sections freelance" className="freelance-tabs">{tabs.map(([key, label, count]) => <button className={tab === key ? "is-active" : ""} key={key} onClick={() => setTab(key)} type="button"><span>{label}</span><b>{count}</b></button>)}</nav>
    {message ? <p className="freelance-notice" role="status">{message}</p> : null}

    {tab === "missions" ? <div className="freelance-two-column">
      <div className="freelance-card-list">
        {workspace.missions.map((item) => <MissionCard busy={busy} key={item.public_id} mission={item} mutate={mutate}/>) }
        {!workspace.missions.length ? <Empty icon="briefcase" text="Aucune mission publiée pour le moment."/> : null}
        {workspace.pagination.last_page > 1 ? <nav className="freelance-pagination"><button disabled={workspace.pagination.current_page <= 1 || Boolean(busy)} onClick={() => void loadPage(workspace.pagination.current_page - 1)} type="button">‹</button><span>{workspace.pagination.current_page}/{workspace.pagination.last_page}</span><button disabled={workspace.pagination.current_page >= workspace.pagination.last_page || Boolean(busy)} onClick={() => void loadPage(workspace.pagination.current_page + 1)} type="button">›</button></nav> : null}
      </div>
      <form className="freelance-editor" onSubmit={createMission}><EditorTitle icon="add-square" title="Publier une mission" text="Décrivez clairement le besoin, le budget et l’échéance."/><Field label="Titre *"><input maxLength={160} onChange={(event) => setMission({ ...mission, title: event.target.value })} required value={mission.title}/></Field><Field label="Cahier des charges *"><textarea maxLength={20000} onChange={(event) => setMission({ ...mission, description: event.target.value })} required rows={6} value={mission.description}/></Field><div className="freelance-form-row"><Field label="Budget minimum"><input min="0" onChange={(event) => setMission({ ...mission, budget_min: event.target.value })} step="0.01" type="number" value={mission.budget_min}/></Field><Field label="Budget maximum"><input min="0" onChange={(event) => setMission({ ...mission, budget_max: event.target.value })} step="0.01" type="number" value={mission.budget_max}/></Field><Field label="Devise"><input maxLength={3} onChange={(event) => setMission({ ...mission, currency: event.target.value.toUpperCase() })} value={mission.currency}/></Field></div><div className="freelance-form-row"><Field label="Type"><select onChange={(event) => setMission({ ...mission, budget_type: event.target.value })} value={mission.budget_type}><option value="fixed">Forfait</option><option value="hourly">Horaire</option><option value="negotiable">Négociable</option></select></Field><Field label="Visibilité"><select onChange={(event) => setMission({ ...mission, visibility: event.target.value })} value={mission.visibility}><option value="public">Public</option><option value="connections">Connexions</option><option value="invited">Invités</option></select></Field><Field label="Échéance"><input onChange={(event) => setMission({ ...mission, deadline: event.target.value })} type="date" value={mission.deadline}/></Field></div><button className="btn btn-primary" disabled={busy === "mission-create" || !mission.title.trim() || !mission.description.trim()} type="submit"><Icon name="send-2" size={17}/>{busy === "mission-create" ? "Publication…" : "Publier la mission"}</button></form>
    </div> : null}

    {tab === "mine" ? <div className="freelance-card-grid">{workspace.my_missions.map((item) => <MissionCard busy={busy} key={item.public_id} mission={item} mutate={mutate}/>)}{!workspace.my_missions.length ? <Empty icon="briefcase" text="Vous n’avez encore publié aucune mission."/> : null}</div> : null}

    {tab === "services" ? <div className="freelance-two-column"><div className="freelance-card-grid">{workspace.my_services.map((item) => <article className="freelance-card" key={item.public_id}><CardBadge value={item.status}/><h2>{item.title}</h2><Clamp>{item.description}</Clamp>{item.packages.map((pack) => <div className="freelance-package" key={pack.public_id}><div><strong>{pack.title}</strong><small>{pack.tier} · {pack.delivery_days} jours · {pack.revisions} révision(s)</small></div><b>{pack.price.currency} {pack.price.formatted}</b></div>)}</article>)}{!workspace.my_services.length ? <Empty icon="people" text="Publiez votre premier service et son forfait."/> : null}</div><form className="freelance-editor" onSubmit={createService}><EditorTitle icon="add-square" title="Créer un service" text="Commencez par un forfait clair et mesurable."/><Field label="Titre *"><input maxLength={160} onChange={(event) => setService({ ...service, title: event.target.value })} required value={service.title}/></Field><Field label="Description *"><textarea maxLength={20000} onChange={(event) => setService({ ...service, description: event.target.value })} required rows={5} value={service.description}/></Field><Field label="Image de couverture"><input maxLength={500} onChange={(event) => setService({ ...service, cover_path: event.target.value })} placeholder="https://… ou /store/…" value={service.cover_path}/></Field><div className="freelance-form-row"><Field label="Niveau"><select onChange={(event) => setService({ ...service, tier: event.target.value })} value={service.tier}><option value="basic">Basic</option><option value="standard">Standard</option><option value="premium">Premium</option></select></Field><Field label="Nom du forfait *"><input maxLength={120} onChange={(event) => setService({ ...service, package_title: event.target.value })} required value={service.package_title}/></Field></div><Field label="Contenu du forfait"><textarea maxLength={5000} onChange={(event) => setService({ ...service, package_description: event.target.value })} rows={3} value={service.package_description}/></Field><div className="freelance-form-row"><Field label="Prix"><input min="0" onChange={(event) => setService({ ...service, price: event.target.value })} required step="0.01" type="number" value={service.price}/></Field><Field label="Devise"><input maxLength={3} onChange={(event) => setService({ ...service, currency: event.target.value.toUpperCase() })} value={service.currency}/></Field><Field label="Délai (jours)"><input min="1" onChange={(event) => setService({ ...service, delivery_days: event.target.value })} type="number" value={service.delivery_days}/></Field></div><div className="freelance-form-row"><Field label="Révisions"><input min="0" onChange={(event) => setService({ ...service, revisions: event.target.value })} type="number" value={service.revisions}/></Field><Field label="Livrables (une ligne chacun)"><textarea onChange={(event) => setService({ ...service, deliverables: event.target.value })} rows={3} value={service.deliverables}/></Field></div><button className="btn btn-primary" disabled={busy === "service-create" || !service.title.trim() || !service.description.trim()} type="submit"><Icon name="send-2" size={17}/>{busy === "service-create" ? "Publication…" : "Publier le service"}</button></form></div> : null}

    {tab === "proposals" ? <div className="freelance-proposal-sections"><ProposalSection busy={busy} proposals={workspace.received_proposals} received mutate={mutate}/><ProposalSection busy={busy} proposals={workspace.my_proposals} mutate={mutate}/></div> : null}
    {tab === "contracts" ? <div className="freelance-contracts"><div className="freelance-payment-note"><Icon name="shield-tick" size={20}/><div><strong>Contrats non financiers</strong><span>Aucun fonds n’est libéré ici. Le paiement marketplace sera activé uniquement avec un prestataire agréé.</span></div></div>{workspace.contracts.map((contract) => <ContractCard busy={busy} contract={contract} key={contract.public_id} mutate={mutate}/>)}{!workspace.contracts.length ? <Empty icon="document" text="Les contrats acceptés apparaîtront ici."/> : null}</div> : null}
  </section>;
}

function MissionCard({ mission, mutate, busy }: { mission: FreelanceMission; mutate: (key: string, path: string, body?: Record<string, unknown>) => Promise<boolean>; busy: string }) {
  const [open, setOpen] = useState(false); const [amount, setAmount] = useState(""); const [days, setDays] = useState("7"); const [letter, setLetter] = useState("");
  const submit = async (event: FormEvent) => { event.preventDefault(); const success = await mutate(`proposal-${mission.public_id}`, `/api/v3/me/freelance/missions/${mission.public_id}/proposals`, { amount_minor: toMinor(amount, mission.budget_min?.currency ?? mission.budget_max?.currency ?? "USD"), delivery_days: Number(days), cover_letter: letter }); if (success) { setOpen(false); setAmount(""); setLetter(""); } };
  return <article className="freelance-card freelance-mission-card"><header><CardBadge value={mission.status}/><span><Icon name="document" size={14}/>{mission.proposals_count} proposition(s)</span></header><h2>{mission.title}</h2><small>{mission.client.name} · {budgetLabel(mission.budget_type)}</small><Clamp>{mission.description}</Clamp><div className="freelance-budget"><strong>{mission.budget_min ? `${mission.budget_min.currency} ${mission.budget_min.formatted}` : "Sur devis"}{mission.budget_max ? ` – ${mission.budget_max.formatted}` : ""}</strong>{mission.deadline ? <span>Avant le {formatDate(mission.deadline)}</span> : null}</div>{!mission.mine ? <>{!open ? <button className="btn btn-outline-primary" onClick={() => setOpen(true)} type="button"><Icon name="send-2" size={16}/>Proposer mes services</button> : <form className="freelance-inline-form" onSubmit={submit}><div className="freelance-form-row"><Field label="Montant"><input min="0" onChange={(event) => setAmount(event.target.value)} required step="0.01" type="number" value={amount}/></Field><Field label="Délai (jours)"><input min="1" onChange={(event) => setDays(event.target.value)} required type="number" value={days}/></Field></div><Field label="Message"><textarea maxLength={10000} onChange={(event) => setLetter(event.target.value)} required rows={3} value={letter}/></Field><div className="freelance-inline-actions"><button onClick={() => setOpen(false)} type="button">Annuler</button><button className="btn btn-primary" disabled={busy === `proposal-${mission.public_id}`} type="submit"><Icon name="send-2" size={15}/>Envoyer</button></div></form>}</> : null}</article>;
}

function ProposalSection({ proposals, received = false, mutate, busy }: { proposals: FreelanceProposal[]; received?: boolean; mutate: (key: string, path: string, body?: Record<string, unknown>) => Promise<boolean>; busy: string }) {
  return <section><div className="freelance-section-title"><div><span>{received ? "CLIENT" : "FREELANCE"}</span><h2>{received ? "Propositions reçues" : "Mes propositions"}</h2></div><b>{proposals.length}</b></div><div className="freelance-card-grid">{proposals.map((proposal) => <article className="freelance-card" key={proposal.public_id}><header><CardBadge value={proposal.status}/><span>{proposal.delivery_days} jours</span></header><h2>{proposal.mission.title}</h2>{proposal.freelancer ? <small>Par {proposal.freelancer.name}</small> : null}<Clamp>{proposal.cover_letter}</Clamp><div className="freelance-budget"><strong>{proposal.amount.currency} {proposal.amount.formatted}</strong></div>{received && proposal.status === "submitted" ? <button className="btn btn-primary" disabled={busy === `accept-${proposal.public_id}`} onClick={() => void mutate(`accept-${proposal.public_id}`, `/api/v3/me/freelance/proposals/${proposal.public_id}/accept`)} type="button"><Icon name="tick-circle" size={16}/>Accepter et créer le contrat</button> : null}</article>)}{!proposals.length ? <Empty icon="send-2" text={received ? "Aucune proposition reçue." : "Aucune proposition envoyée."}/> : null}</div></section>;
}

function ContractCard({ contract, mutate, busy }: { contract: FreelanceContract; mutate: (key: string, path: string, body?: Record<string, unknown>) => Promise<boolean>; busy: string }) {
  const [formOpen, setFormOpen] = useState(false); const [title, setTitle] = useState(""); const [description, setDescription] = useState(""); const [amount, setAmount] = useState(""); const [date, setDate] = useState("");
  const add = async (event: FormEvent) => { event.preventDefault(); const success = await mutate(`milestone-${contract.public_id}`, `/api/v3/me/freelance/contracts/${contract.public_id}/milestones`, { title, description, amount_minor: toMinor(amount, contract.total.currency), due_date: date }); if (success) { setFormOpen(false); setTitle(""); setDescription(""); setAmount(""); setDate(""); } };
  return <article className="freelance-contract"><header><div><CardBadge value={contract.status}/><h2>{contract.subject}</h2><small>{contract.client.name} ↔ {contract.freelancer.name}</small></div><strong>{contract.total.currency} {contract.total.formatted}</strong></header>{contract.status === "pending_acceptance" && contract.viewer_role === "freelancer" ? <button className="btn btn-primary" disabled={busy === `contract-${contract.public_id}`} onClick={() => void mutate(`contract-${contract.public_id}`, `/api/v3/me/freelance/contracts/${contract.public_id}/accept`)} type="button"><Icon name="tick-circle" size={16}/>Accepter le contrat</button> : null}<div className="freelance-milestones">{contract.milestones.map((item) => <MilestoneCard busy={busy} contract={contract} item={item} key={item.public_id} mutate={mutate}/>)}</div>{(contract.status === "pending_acceptance" || contract.status === "active") ? <>{!formOpen ? <button className="freelance-add-link" onClick={() => setFormOpen(true)} type="button"><Icon name="add-square" size={16}/>Ajouter un jalon</button> : <form className="freelance-inline-form" onSubmit={add}><h3>Nouveau jalon</h3><div className="freelance-form-row"><Field label="Titre"><input maxLength={160} onChange={(event) => setTitle(event.target.value)} required value={title}/></Field><Field label={`Montant (${contract.total.currency})`}><input min="0.01" onChange={(event) => setAmount(event.target.value)} required step="0.01" type="number" value={amount}/></Field><Field label="Échéance"><input onChange={(event) => setDate(event.target.value)} type="date" value={date}/></Field></div><Field label="Description"><textarea maxLength={5000} onChange={(event) => setDescription(event.target.value)} rows={3} value={description}/></Field><div className="freelance-inline-actions"><button onClick={() => setFormOpen(false)} type="button">Annuler</button><button className="btn btn-primary" disabled={busy === `milestone-${contract.public_id}`} type="submit">Ajouter</button></div></form>}</> : null}</article>;
}

function MilestoneCard({ contract, item, mutate, busy }: { contract: FreelanceContract; item: FreelanceMilestone; mutate: (key: string, path: string, body?: Record<string, unknown>) => Promise<boolean>; busy: string }) {
  const [deliveryOpen, setDeliveryOpen] = useState(false); const [note, setNote] = useState(""); const [url, setURL] = useState("");
  const submit = async (event: FormEvent) => { event.preventDefault(); const success = await mutate(`submit-${item.public_id}`, `/api/v3/me/freelance/contracts/${contract.public_id}/milestones/${item.public_id}/submit`, { delivery_note: note, delivery_url: url }); if (success) setDeliveryOpen(false); };
  return <div className="freelance-milestone"><span className={item.status === "approved" ? "is-complete" : ""}><Icon name={item.status === "approved" ? "tick-circle" : "clock-1"} size={17}/></span><div><div><strong>{item.title}</strong><b>{item.amount.currency} {item.amount.formatted}</b></div>{item.description ? <p>{item.description}</p> : null}<small>{statusLabel(item.status)}{item.due_date ? ` · ${formatDate(item.due_date)}` : ""}</small>{contract.viewer_role === "freelancer" && ["pending", "funded", "revision_requested"].includes(item.status) ? <>{!deliveryOpen ? <button className="freelance-text-button" onClick={() => setDeliveryOpen(true)} type="button">Soumettre le livrable</button> : <form className="freelance-inline-form" onSubmit={submit}><Field label="Note de livraison"><textarea maxLength={10000} onChange={(event) => setNote(event.target.value)} required rows={3} value={note}/></Field><Field label="Lien facultatif"><input onChange={(event) => setURL(event.target.value)} type="url" value={url}/></Field><button className="btn btn-primary" disabled={busy === `submit-${item.public_id}`} type="submit">Envoyer</button></form>}</> : null}{contract.viewer_role === "client" && item.status === "submitted" ? <div className="freelance-review-actions"><button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => void mutate(`approve-${item.public_id}`, `/api/v3/me/freelance/contracts/${contract.public_id}/milestones/${item.public_id}/review`, { action: "approve", note: "" })} type="button">Approuver</button><button disabled={Boolean(busy)} onClick={() => void mutate(`revision-${item.public_id}`, `/api/v3/me/freelance/contracts/${contract.public_id}/milestones/${item.public_id}/review`, { action: "request_revision", note: "Révision demandée" })} type="button">Demander une révision</button></div> : null}</div></div>;
}

function Field({ label, children }: { label: string; children: ReactNode }) { return <label><span>{label}</span>{children}</label>; }
function EditorTitle({ icon, title, text }: { icon: "add-square"; title: string; text: string }) { return <div className="freelance-editor__title"><Icon name={icon} size={23}/><div><strong>{title}</strong><small>{text}</small></div></div>; }
function Empty({ icon, text }: { icon: "briefcase" | "people" | "send-2" | "document"; text: string }) { return <div className="freelance-empty"><Icon name={icon} size={32}/><strong>{text}</strong></div>; }
function CardBadge({ value }: { value: string }) { return <span className={`freelance-badge is-${value}`}>{statusLabel(value)}</span>; }
function Clamp({ children }: { children: string }) { return <p className="freelance-clamp">{children}</p>; }
function budgetLabel(value: string) { return value === "hourly" ? "Horaire" : value === "negotiable" ? "Négociable" : "Forfait"; }
function statusLabel(value: string) { return ({ published: "Publié", submitted: "Soumis", accepted: "Accepté", rejected: "Refusé", pending_acceptance: "À accepter", active: "Actif", pending: "À réaliser", revision_requested: "Révision demandée", approved: "Approuvé", awarded: "Attribué", completed: "Terminé" } as Record<string, string>)[value] ?? value.replaceAll("_", " "); }
function formatDate(value: string) { const date = new Date(value); return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium" }).format(date); }
function optionalMinor(value: string, currency: string) { return value.trim() ? toMinor(value, currency) : null; }
function toMinor(value: string, currency: string) { const zero = new Set(["BIF", "CLP", "DJF", "GNF", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "VND", "VUV", "XAF", "XOF", "XPF"]); const three = new Set(["BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND"]); const decimals = zero.has(currency.toUpperCase()) ? 0 : three.has(currency.toUpperCase()) ? 3 : 2; return Math.round(Number(value || 0) * 10 ** decimals); }
