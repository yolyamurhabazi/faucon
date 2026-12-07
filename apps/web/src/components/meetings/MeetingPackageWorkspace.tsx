"use client";

import { FormEvent, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { MeetingPackage, MeetingPackageDurationUnit, MeetingPackageEnvelope, MeetingPackageInput, MeetingPackageMutationResult, MeetingPackageWorkspaceData } from "@/lib/meeting-packages-types";

type FormState = { title: string; duration_quantity: string; duration_unit: MeetingPackageDurationUnit; session_count: string; session_duration_minutes: string; currency: string; price: string; discount_percent: string; enabled: boolean };
const emptyForm: FormState = { title: "", duration_quantity: "1", duration_unit: "month", session_count: "4", session_duration_minutes: "60", currency: "USD", price: "", discount_percent: "", enabled: true };
const durationLabels: Record<MeetingPackageDurationUnit, string> = { day: "jour(s)", week: "semaine(s)", month: "mois", year: "année(s)" };

export function MeetingPackageWorkspace({ initial }: { initial: MeetingPackageWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [form, setForm] = useState<FormState>(emptyForm);
  const [editing, setEditing] = useState<string | null>(null);
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const mutationKey = useRef(crypto.randomUUID());
  const deleteKeys = useRef<Record<string, string>>({});

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    setBusy("save"); setNotice(""); setError("");
    try {
      const result = await mutate(editing ? `/api/v3/me/meeting-packages/${encodeURIComponent(editing)}` : "/api/v3/me/meeting-packages", editing ? "PATCH" : "POST", payload(form), mutationKey.current);
      mutationKey.current = crypto.randomUUID();
      if (!result.package) throw new Error("La réponse du serveur est incomplète.");
      setWorkspace((current) => withPackage(current, result.package!));
      setEditing(null); setForm(emptyForm);
      setNotice(result.reused ? "Cette opération était déjà enregistrée." : editing ? "Le forfait a été modifié." : "Le forfait a été créé.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  const edit = (item: MeetingPackage) => {
    if (busy) return;
    setEditing(item.public_id); setForm(formFrom(item)); setNotice(""); setError("");
    document.getElementById("meeting-package-editor")?.scrollIntoView({ behavior: "smooth", block: "start" });
  };

  const remove = async (item: MeetingPackage) => {
    if (busy || !confirm(`Supprimer le forfait « ${item.title} » ?`)) return;
    const operation = `delete:${item.public_id}`;
    deleteKeys.current[item.public_id] ??= crypto.randomUUID();
    setBusy(operation); setNotice(""); setError("");
    try {
      const result = await mutate(`/api/v3/me/meeting-packages/${encodeURIComponent(item.public_id)}`, "DELETE", undefined, deleteKeys.current[item.public_id]);
      delete deleteKeys.current[item.public_id];
      setWorkspace((current) => withoutPackage(current, item.public_id));
      if (editing === item.public_id) { setEditing(null); setForm(emptyForm); }
      setNotice(result.reused ? "Cette suppression était déjà enregistrée." : "Le forfait a été supprimé.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  return <main className="meeting-packages">
    <header className="meeting-settings__hero bg-white rounded-24 p-24">
      <span><Icon name="calendar-tick" size={29}/></span>
      <div><small>ESPACE FORMATEUR</small><h1>Forfaits de rendez-vous</h1><p>Regroupez plusieurs séances dans une offre claire, tarifée et limitée dans le temps.</p></div>
      <span className="meeting-settings__state is-enabled"><Icon name="shield-tick" size={17}/>Gestion sécurisée</span>
    </header>

    <section className="meeting-settings__summary mt-16" aria-label="Résumé des forfaits">
      <Summary icon="calendar" label="Forfaits" value={workspace.summary.total}/>
      <Summary icon="tick-circle" label="Actifs" value={workspace.summary.enabled}/>
      <Summary icon="shopping-bag" label="Ventes" value={workspace.summary.total_sales}/>
      <Summary icon="clock-1" label="Séances prévues" value={workspace.summary.total_sessions}/>
    </section>

    {notice ? <p className="meeting-settings__feedback is-success mt-12" role="status"><Icon name="tick-circle" size={17}/>{notice}</p> : null}
    {error ? <p className="meeting-settings__feedback is-danger mt-12" role="alert"><Icon name="danger" size={17}/>{error}</p> : null}

    <form className="meeting-settings__form bg-white rounded-24 p-24 mt-16" id="meeting-package-editor" onSubmit={submit}>
      <div className="meeting-settings__section-heading"><div><h2>{editing ? "Modifier le forfait" : "Créer un forfait"}</h2><p>Le prix est transmis au serveur en unités monétaires mineures, sans erreur d’arrondi.</p></div>{editing ? <button className="btn btn-outline-primary" onClick={() => { setEditing(null); setForm(emptyForm); mutationKey.current = crypto.randomUUID(); }} type="button"><Icon name="close-circle" size={18}/>Annuler</button> : null}</div>
      <div className="meeting-settings__grid meeting-packages__form-grid">
        <Field className="is-wide" label="Titre"><input maxLength={255} onChange={(event) => setForm((current) => ({ ...current, title: event.target.value }))} placeholder="Ex. Coaching carrière" required value={form.title}/></Field>
        <Field label="Durée"><input max="3650" min="1" onChange={(event) => setForm((current) => ({ ...current, duration_quantity: event.target.value }))} required type="number" value={form.duration_quantity}/></Field>
        <Field label="Unité"><select onChange={(event) => setForm((current) => ({ ...current, duration_unit: event.target.value as MeetingPackageDurationUnit }))} value={form.duration_unit}>{Object.entries(durationLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></Field>
        <Field label="Nombre de séances"><input max="365" min="1" onChange={(event) => setForm((current) => ({ ...current, session_count: event.target.value }))} required type="number" value={form.session_count}/></Field>
        <Field label="Minutes par séance"><input max="1440" min="5" onChange={(event) => setForm((current) => ({ ...current, session_duration_minutes: event.target.value }))} required type="number" value={form.session_duration_minutes}/></Field>
        <Field label="Devise"><input maxLength={3} onChange={(event) => setForm((current) => ({ ...current, currency: event.target.value.toUpperCase() }))} pattern="[A-Z]{3}" required value={form.currency}/></Field>
        <Field label="Prix"><input min="0" onChange={(event) => setForm((current) => ({ ...current, price: event.target.value }))} placeholder="Sur devis" step="0.01" type="number" value={form.price}/></Field>
        <Field label="Remise (%)"><input max="100" min="0" onChange={(event) => setForm((current) => ({ ...current, discount_percent: event.target.value }))} type="number" value={form.discount_percent}/></Field>
      </div>
      <label className="meeting-settings__switch mt-14"><input checked={form.enabled} onChange={(event) => setForm((current) => ({ ...current, enabled: event.target.checked }))} type="checkbox"/><span>Rendre ce forfait disponible</span></label>
      <button className="btn btn-primary mt-18" disabled={Boolean(busy)} type="submit"><Icon name={busy === "save" ? "refresh-2" : editing ? "edit-2" : "add-square"} size={18}/>{busy === "save" ? "Enregistrement…" : editing ? "Enregistrer les modifications" : "Créer le forfait"}</button>
    </form>

    <section className="meeting-packages__list mt-16" aria-label="Forfaits existants">
      {workspace.items.map((item) => <article className="bg-white rounded-24 p-20" key={item.public_id}>
        <span className="meeting-packages__icon"><Icon name="calendar-tick" size={24}/></span>
        <div className="meeting-packages__body"><div><h2>{item.title}</h2><span className={`meeting-packages__status ${item.enabled ? "is-enabled" : ""}`}>{item.enabled ? "Actif" : "Masqué"}</span></div><p>{item.session_count} séance{item.session_count > 1 ? "s" : ""} de {item.session_duration_minutes} min · valable {item.duration_quantity} {durationLabels[item.duration_unit]}</p><small>{item.sales_count} vente{item.sales_count > 1 ? "s" : ""} · {formatMoney(item.discounted_price_minor ?? item.price_minor, item.currency)}{item.discount_percent ? ` · remise ${item.discount_percent} %` : ""}</small></div>
        <div className="meeting-packages__actions"><button aria-label={`Modifier ${item.title}`} disabled={Boolean(busy)} onClick={() => edit(item)} title="Modifier" type="button"><Icon name="edit-2" size={19}/></button><button aria-label={`Supprimer ${item.title}`} className="is-danger" disabled={Boolean(busy) || item.sales_count > 0} onClick={() => void remove(item)} title={item.sales_count > 0 ? "Une offre vendue ne peut pas être supprimée" : "Supprimer"} type="button"><Icon name={busy === `delete:${item.public_id}` ? "refresh-2" : "trash"} size={19}/></button></div>
      </article>)}
      {!workspace.items.length ? <div className="meeting-settings__empty bg-white rounded-24 p-24"><Icon name="calendar-edit" size={42}/><h3>Aucun forfait</h3><p>Créez votre première offre de séances depuis le formulaire ci-dessus.</p></div> : null}
    </section>
  </main>;
}

function Summary({ icon, label, value }: { icon: "calendar" | "tick-circle" | "shopping-bag" | "clock-1"; label: string; value: number }) { return <article className="bg-white rounded-16 p-16"><Icon name={icon} size={22}/><div><strong>{value}</strong><span>{label}</span></div></article>; }
function Field({ label, className = "", children }: { label: string; className?: string; children: React.ReactNode }) { return <label className={className}><span>{label}</span>{children}</label>; }
function formFrom(item: MeetingPackage): FormState { return { title: item.title, duration_quantity: String(item.duration_quantity), duration_unit: item.duration_unit, session_count: String(item.session_count), session_duration_minutes: String(item.session_duration_minutes), currency: item.currency, price: item.price_minor === undefined ? "" : (item.price_minor / 100).toFixed(2), discount_percent: item.discount_percent?.toString() ?? "", enabled: item.enabled }; }
function payload(form: FormState): MeetingPackageInput { return { locale: "fr", title: form.title.trim(), icon_path: "", duration_quantity: Number(form.duration_quantity), duration_unit: form.duration_unit, session_count: Number(form.session_count), session_duration_minutes: Number(form.session_duration_minutes), currency: form.currency.trim().toUpperCase(), price_minor: form.price.trim() === "" ? null : Math.round(Number(form.price) * 100), discount_percent: form.discount_percent.trim() === "" ? null : Number(form.discount_percent), enabled: form.enabled }; }
function withPackage(workspace: MeetingPackageWorkspaceData, item: MeetingPackage): MeetingPackageWorkspaceData { const exists = workspace.items.some((value) => value.public_id === item.public_id); const items = exists ? workspace.items.map((value) => value.public_id === item.public_id ? item : value) : [item, ...workspace.items]; return { items, summary: calculateSummary(items) }; }
function withoutPackage(workspace: MeetingPackageWorkspaceData, publicID: string): MeetingPackageWorkspaceData { const items = workspace.items.filter((item) => item.public_id !== publicID); return { items, summary: calculateSummary(items) }; }
function calculateSummary(items: MeetingPackage[]) { return { total: items.length, enabled: items.filter((item) => item.enabled).length, total_sales: items.reduce((total, item) => total + item.sales_count, 0), total_sessions: items.reduce((total, item) => total + item.session_count, 0) }; }
function formatMoney(value: number | undefined, currency: string) { if (value === undefined) return "Sur devis"; try { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(value / 100); } catch { return `${currency} ${(value / 100).toFixed(2)}`; } }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
async function mutate(url: string, method: "POST" | "PATCH" | "DELETE", body: MeetingPackageInput | undefined, key: string): Promise<MeetingPackageMutationResult> { const response = await fetch(url, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...(body ? { "Content-Type": "application/json" } : {}), "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }, body: body ? JSON.stringify(body) : undefined }); const result = await response.json() as MeetingPackageEnvelope<MeetingPackageMutationResult>; if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname } })); if (!response.ok || !result.success || !result.data) throw new Error(result.error?.message ?? "La modification n’a pas pu être enregistrée."); return result.data; }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "La modification n’a pas pu être enregistrée."; }
