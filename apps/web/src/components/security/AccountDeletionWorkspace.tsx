"use client";

import { useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AccountDeletionRequest } from "@/lib/account-deletion-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

export function AccountDeletionWorkspace({ initial }: { initial: AccountDeletionRequest | null }) {
  const [request, setRequest] = useState(initial), [busy, setBusy] = useState(false), [notice, setNotice] = useState(""), [error, setError] = useState("");
  const pending = request?.status === "pending";

  async function mutate(method: "POST" | "DELETE") {
    if (method === "POST" && !window.confirm("Envoyer votre demande de suppression de compte ? Votre accès restera actif jusqu’à sa validation.")) return;
    if (method === "DELETE" && !window.confirm("Annuler cette demande de suppression ?")) return;
    setBusy(true); setNotice(""); setError("");
    try {
      const csrf = readCookie("lms_csrf_v3");
      const response = await fetch("/api/v3/me/account-deletion-request", { method, credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrf, "Idempotency-Key": crypto.randomUUID() }, body: method === "DELETE" ? JSON.stringify({ version: request?.version }) : "{}" });
      const payload = await response.json() as Envelope<{ request: AccountDeletionRequest }>;
      if (!response.ok || !payload.success || !payload.data?.request) throw new Error(payload.error?.message ?? "La demande n’a pas été enregistrée.");
      setRequest(payload.data.request);
      setNotice(method === "POST" ? "Votre demande a été transmise à l’équipe de sécurité." : "Votre demande a été annulée.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La demande n’a pas été enregistrée."); }
    finally { setBusy(false); }
  }

  return <main className="account-deletion">
    <header className="account-deletion__hero bg-white rounded-24 p-24"><span><Icon name="shield-security" size={28}/></span><div><small>CONFIDENTIALITÉ ET COMPTE</small><h1>Suppression du compte</h1><p>Une procédure contrôlée protège votre identité tout en conservant uniquement les écritures que la loi ou la comptabilité imposent.</p></div></header>
    {notice ? <p className="account-deletion__notice" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    {error ? <p className="account-deletion__notice is-error" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    <section className="account-deletion__card bg-white rounded-20 p-24">
      <div className="account-deletion__heading"><span><Icon name="trash" size={23}/></span><div><h2>Zone sensible</h2><p>La validation désactive le compte, révoque toutes les sessions et retire l’accès au contenu.</p></div>{request ? <strong className={`is-${request.status}`}>{statusLabel(request.status)}</strong> : null}</div>
      <ul><li><Icon name="shield-tick" size={17}/>Vos jetons de session sont révoqués immédiatement après approbation.</li><li><Icon name="document" size={17}/>Les factures, paiements, contrats et journaux d’audit légalement requis ne sont pas effacés.</li><li><Icon name="message-question" size={17}/>L’équipe peut rejeter la demande avec un motif visible ici.</li></ul>
      {request ? <div className="account-deletion__state"><div><span>Demandée le</span><strong>{formatDate(request.requested_at)}</strong></div><div><span>Version</span><strong>{request.version}</strong></div>{request.reviewed_at ? <div><span>Décision le</span><strong>{formatDate(request.reviewed_at)}</strong></div> : null}{request.decision_reason ? <p><Icon name="message-text" size={17}/>{request.decision_reason}</p> : null}</div> : null}
      <div className="account-deletion__actions">{pending ? <button className="btn btn-outline-danger" disabled={busy} onClick={() => void mutate("DELETE")} type="button"><Icon name={busy ? "refresh-2" : "close-circle"} size={18}/>Annuler la demande</button> : request?.status === "approved" ? <span className="account-deletion__locked"><Icon name="shield-tick" size={18}/>Suppression approuvée</span> : <button className="btn btn-danger" disabled={busy} onClick={() => void mutate("POST")} type="button"><Icon name={busy ? "refresh-2" : "trash"} size={18}/>{request ? "Soumettre une nouvelle demande" : "Demander la suppression"}</button>}</div>
    </section>
  </main>;
}

function statusLabel(status: AccountDeletionRequest["status"]) { return { pending: "En attente", approved: "Approuvée", rejected: "Rejetée", canceled: "Annulée" }[status]; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function readCookie(name: string) { const prefix = `${name}=`; const value = document.cookie.split(";").map(item => item.trim()).find(item => item.startsWith(prefix)); return value ? decodeURIComponent(value.slice(prefix.length)) : ""; }
