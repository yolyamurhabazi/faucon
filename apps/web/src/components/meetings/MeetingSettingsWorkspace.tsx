"use client";

import { FormEvent, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { MeetingAvailabilitySlot, MeetingDay, MeetingSettings, MeetingSettingsEnvelope, MeetingSettingsMutationResult, MeetingSettingsWorkspaceData, MeetingSlotType } from "@/lib/meeting-settings-types";

const dayLabels: Record<MeetingDay, string> = { monday: "Lundi", tuesday: "Mardi", wednesday: "Mercredi", thursday: "Jeudi", friday: "Vendredi", saturday: "Samedi", sunday: "Dimanche" };
const dayOrder = Object.keys(dayLabels) as MeetingDay[];

interface SettingsForm {
  enabled: boolean;
  currency: string;
  online_amount: string;
  discount_percent: string;
  in_person: boolean;
  in_person_amount: string;
  group_meeting: boolean;
  online_group_min_students: string;
  online_group_max_students: string;
  online_group_amount: string;
  in_person_group_min_students: string;
  in_person_group_max_students: string;
  in_person_group_amount: string;
  packages_enabled: boolean;
}

const initialSlot = { day: "monday" as MeetingDay, meeting_type: "online" as MeetingSlotType, start_time: "09:00", end_time: "10:00", description: "" };

export function MeetingSettingsWorkspace({ initial }: { initial: MeetingSettingsWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [form, setForm] = useState<SettingsForm>(() => settingsForm(initial.settings));
  const [slot, setSlot] = useState(initialSlot);
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const settingsKey = useRef(crypto.randomUUID());
  const slotKey = useRef(crypto.randomUUID());
  const deleteKeys = useRef<Record<string, string>>({});

  const saveSettings = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    setBusy("settings"); setError(""); setNotice("");
    try {
      const result = await mutate("/api/v3/me/meeting-settings", "PATCH", settingsPayload(form), settingsKey.current);
      settingsKey.current = crypto.randomUUID();
      setWorkspace(result.workspace); setForm(settingsForm(result.workspace.settings));
      setNotice(result.reused ? "Cette configuration était déjà enregistrée." : "La configuration des rendez-vous est enregistrée.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  const addSlot = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy) return;
    setBusy("slot"); setError(""); setNotice("");
    try {
      const result = await mutate("/api/v3/me/meeting-settings/slots", "POST", slot, slotKey.current);
      slotKey.current = crypto.randomUUID();
      setWorkspace(result.workspace); setSlot((current) => ({ ...initialSlot, day: current.day, meeting_type: current.meeting_type }));
      setNotice(result.reused ? "Ce créneau était déjà enregistré." : "La disponibilité a été ajoutée.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  const deleteSlot = async (item: MeetingAvailabilitySlot) => {
    if (busy || !confirm(`Supprimer la disponibilité du ${dayLabels[item.day]} de ${item.start_time} à ${item.end_time} ?`)) return;
    const operation = `delete:${item.public_id}`;
    deleteKeys.current[item.public_id] ??= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    try {
      const result = await mutate(`/api/v3/me/meeting-settings/slots/${encodeURIComponent(item.public_id)}`, "DELETE", undefined, deleteKeys.current[item.public_id]);
      delete deleteKeys.current[item.public_id];
      setWorkspace(result.workspace); setNotice(result.reused ? "Cette suppression était déjà enregistrée." : "La disponibilité a été supprimée.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  return <main className="meeting-settings">
    <header className="meeting-settings__hero bg-white rounded-24 p-24">
      <span><Icon name="setting" size={29}/></span>
      <div><small>ESPACE FORMATEUR</small><h1>Configuration des rendez-vous</h1><p>Définissez vos formats, tarifs et disponibilités hebdomadaires.</p></div>
      <span className={`meeting-settings__state ${workspace.settings.enabled ? "is-enabled" : ""}`}><Icon name={workspace.settings.enabled ? "tick-circle" : "close-circle"} size={17}/>{workspace.settings.enabled ? "Réservations ouvertes" : "Réservations fermées"}</span>
    </header>

    <section className="meeting-settings__summary mt-16" aria-label="Résumé des disponibilités">
      <Summary icon="calendar" label="Créneaux" value={workspace.summary.slot_count}/>
      <Summary icon="clock-1" label="Heures / semaine" value={formatHours(workspace.summary.weekly_minutes)}/>
      <Summary icon="video" label="En ligne" value={workspace.summary.online_slots}/>
      <Summary icon="location" label="Présentiel" value={workspace.summary.in_person_slots}/>
    </section>

    {notice ? <p className="meeting-settings__feedback is-success mt-12" role="status"><Icon name="tick-circle" size={17}/>{notice}</p> : null}
    {error ? <p className="meeting-settings__feedback is-danger mt-12" role="alert"><Icon name="danger" size={17}/>{error}</p> : null}

    <form className="meeting-settings__form bg-white rounded-24 p-24 mt-16" onSubmit={saveSettings}>
      <div className="meeting-settings__section-heading"><div><h2>Paramètres essentiels</h2><p>Les montants sont enregistrés précisément dans la devise sélectionnée.</p></div><label className="meeting-settings__switch"><input checked={form.enabled} onChange={(event) => setForm((current) => ({ ...current, enabled: event.target.checked }))} type="checkbox"/><span>Autoriser les réservations</span></label></div>
      <div className="meeting-settings__grid">
        <Field label="Devise"><input maxLength={3} onChange={(event) => setForm((current) => ({ ...current, currency: event.target.value.toUpperCase() }))} pattern="[A-Z]{3}" required value={form.currency}/></Field>
        <Field label="Tarif en ligne"><input min="0" onChange={(event) => setForm((current) => ({ ...current, online_amount: event.target.value }))} required step="0.01" type="number" value={form.online_amount}/></Field>
        <Field label="Remise (%)"><input max="100" min="0" onChange={(event) => setForm((current) => ({ ...current, discount_percent: event.target.value }))} step="1" type="number" value={form.discount_percent}/></Field>
      </div>

      <div className="meeting-settings__option mt-18">
        <label className="meeting-settings__switch"><input checked={form.in_person} onChange={(event) => setForm((current) => ({ ...current, in_person: event.target.checked }))} type="checkbox"/><span>Proposer des rendez-vous en présentiel</span></label>
        {form.in_person ? <Field label="Tarif présentiel"><input min="0" onChange={(event) => setForm((current) => ({ ...current, in_person_amount: event.target.value }))} required step="0.01" type="number" value={form.in_person_amount}/></Field> : null}
      </div>

      <div className="meeting-settings__option mt-12">
        <label className="meeting-settings__switch"><input checked={form.group_meeting} onChange={(event) => setForm((current) => ({ ...current, group_meeting: event.target.checked }))} type="checkbox"/><span>Autoriser les séances de groupe</span></label>
        {form.group_meeting ? <div className="meeting-settings__grid is-group"><Field label="Groupe en ligne — minimum"><input min="1" onChange={(event) => setForm((current) => ({ ...current, online_group_min_students: event.target.value }))} required type="number" value={form.online_group_min_students}/></Field><Field label="Maximum"><input min="1" onChange={(event) => setForm((current) => ({ ...current, online_group_max_students: event.target.value }))} required type="number" value={form.online_group_max_students}/></Field><Field label="Tarif par personne"><input min="0" onChange={(event) => setForm((current) => ({ ...current, online_group_amount: event.target.value }))} required step="0.01" type="number" value={form.online_group_amount}/></Field></div> : null}
        {form.group_meeting && form.in_person ? <div className="meeting-settings__grid is-group"><Field label="Groupe présentiel — minimum"><input min="1" onChange={(event) => setForm((current) => ({ ...current, in_person_group_min_students: event.target.value }))} required type="number" value={form.in_person_group_min_students}/></Field><Field label="Maximum"><input min="1" onChange={(event) => setForm((current) => ({ ...current, in_person_group_max_students: event.target.value }))} required type="number" value={form.in_person_group_max_students}/></Field><Field label="Tarif par personne"><input min="0" onChange={(event) => setForm((current) => ({ ...current, in_person_group_amount: event.target.value }))} required step="0.01" type="number" value={form.in_person_group_amount}/></Field></div> : null}
      </div>
      <label className="meeting-settings__switch mt-14"><input checked={form.packages_enabled} onChange={(event) => setForm((current) => ({ ...current, packages_enabled: event.target.checked }))} type="checkbox"/><span>Autoriser les forfaits de rendez-vous lorsqu’ils sont disponibles</span></label>
      <button className="btn btn-primary mt-18" disabled={Boolean(busy)} type="submit"><Icon name={busy === "settings" ? "refresh-2" : "tick-circle"} size={18}/>{busy === "settings" ? "Enregistrement…" : "Enregistrer les paramètres"}</button>
    </form>

    <section className="meeting-settings__availability bg-white rounded-24 p-24 mt-16">
      <div className="meeting-settings__section-heading"><div><h2>Disponibilités hebdomadaires</h2><p>Les chevauchements sont refusés côté serveur, quel que soit le format.</p></div></div>
      <form className="meeting-settings__slot-form" onSubmit={addSlot}>
        <Field label="Jour"><select onChange={(event) => setSlot((current) => ({ ...current, day: event.target.value as MeetingDay }))} value={slot.day}>{dayOrder.map((day) => <option key={day} value={day}>{dayLabels[day]}</option>)}</select></Field>
        <Field label="Format"><select onChange={(event) => setSlot((current) => ({ ...current, meeting_type: event.target.value as MeetingSlotType }))} value={slot.meeting_type}><option value="online">En ligne</option><option value="in_person">Présentiel</option><option value="all">Les deux</option></select></Field>
        <Field label="Début"><input onChange={(event) => setSlot((current) => ({ ...current, start_time: event.target.value }))} required type="time" value={slot.start_time}/></Field>
        <Field label="Fin"><input onChange={(event) => setSlot((current) => ({ ...current, end_time: event.target.value }))} required type="time" value={slot.end_time}/></Field>
        <Field className="is-description" label="Description"><input maxLength={500} onChange={(event) => setSlot((current) => ({ ...current, description: event.target.value }))} placeholder="Facultatif" value={slot.description}/></Field>
        <button className="btn btn-primary" disabled={Boolean(busy) || !workspace.settings.configured} title={workspace.settings.configured ? "Ajouter le créneau" : "Enregistrez d’abord les paramètres"} type="submit"><Icon name={busy === "slot" ? "refresh-2" : "add"} size={18}/><span>{busy === "slot" ? "Ajout…" : "Ajouter"}</span></button>
      </form>

      <div className="meeting-settings__slots mt-18">
        {dayOrder.map((day) => {
          const items = workspace.slots.filter((item) => item.day === day);
          return items.length ? <section className="meeting-settings__day" key={day}><h3>{dayLabels[day]}<span>{items.length}</span></h3><div>{items.map((item) => <article key={item.public_id}><span className="meeting-settings__slot-icon"><Icon name={item.meeting_type === "online" ? "video" : item.meeting_type === "in_person" ? "location" : "calendar"} size={20}/></span><div><strong>{item.start_time} – {item.end_time}</strong><small>{slotTypeLabel(item.meeting_type)}{item.description ? ` · ${item.description}` : ""}</small></div><button aria-label={`Supprimer le créneau du ${dayLabels[item.day]} à ${item.start_time}`} disabled={Boolean(busy)} onClick={() => void deleteSlot(item)} title="Supprimer" type="button"><Icon name={busy === `delete:${item.public_id}` ? "refresh-2" : "trash"} size={19}/></button></article>)}</div></section> : null;
        })}
        {!workspace.slots.length ? <div className="meeting-settings__empty"><Icon name="calendar-edit" size={42}/><h3>Aucune disponibilité</h3><p>Enregistrez vos paramètres, puis ajoutez votre premier créneau.</p></div> : null}
      </div>
    </section>
  </main>;
}

function Summary({ icon, label, value }: { icon: "calendar" | "clock-1" | "video" | "location"; label: string; value: string | number }) { return <article className="bg-white rounded-16 p-16"><Icon name={icon} size={22}/><div><strong>{value}</strong><span>{label}</span></div></article>; }
function Field({ label, className = "", children }: { label: string; className?: string; children: React.ReactNode }) { return <label className={className}><span>{label}</span>{children}</label>; }
function formatHours(minutes: number) { return new Intl.NumberFormat("fr-FR", { maximumFractionDigits: 1 }).format(minutes / 60); }
function slotTypeLabel(value: MeetingSlotType) { return value === "online" ? "En ligne" : value === "in_person" ? "Présentiel" : "En ligne et présentiel"; }
function majorAmount(value?: number) { return value === undefined ? "" : (value / 100).toFixed(2); }
function minorAmount(value: string) { const parsed = Number(value); return Number.isFinite(parsed) && parsed >= 0 ? Math.round(parsed * 100) : null; }
function optionalInteger(value: string) { return value.trim() === "" ? null : Number(value); }
function settingsForm(settings: MeetingSettings): SettingsForm { return { enabled: settings.enabled, currency: settings.currency || "USD", online_amount: majorAmount(settings.online_amount_minor), discount_percent: settings.discount_percent?.toString() ?? "", in_person: settings.in_person, in_person_amount: majorAmount(settings.in_person_amount_minor), group_meeting: settings.group_meeting, online_group_min_students: settings.online_group_min_students?.toString() ?? "", online_group_max_students: settings.online_group_max_students?.toString() ?? "", online_group_amount: majorAmount(settings.online_group_amount_minor), in_person_group_min_students: settings.in_person_group_min_students?.toString() ?? "", in_person_group_max_students: settings.in_person_group_max_students?.toString() ?? "", in_person_group_amount: majorAmount(settings.in_person_group_amount_minor), packages_enabled: settings.packages_enabled }; }
function settingsPayload(form: SettingsForm) { return { enabled: form.enabled, currency: form.currency.trim().toUpperCase(), online_amount_minor: minorAmount(form.online_amount), discount_percent: optionalInteger(form.discount_percent), in_person: form.in_person, in_person_amount_minor: form.in_person ? minorAmount(form.in_person_amount) : null, group_meeting: form.group_meeting, online_group_min_students: form.group_meeting ? optionalInteger(form.online_group_min_students) : null, online_group_max_students: form.group_meeting ? optionalInteger(form.online_group_max_students) : null, online_group_amount_minor: form.group_meeting ? minorAmount(form.online_group_amount) : null, in_person_group_min_students: form.group_meeting && form.in_person ? optionalInteger(form.in_person_group_min_students) : null, in_person_group_max_students: form.group_meeting && form.in_person ? optionalInteger(form.in_person_group_max_students) : null, in_person_group_amount_minor: form.group_meeting && form.in_person ? minorAmount(form.in_person_group_amount) : null, packages_enabled: form.packages_enabled }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
async function mutate(url: string, method: "PATCH" | "POST" | "DELETE", body: unknown, key: string): Promise<MeetingSettingsMutationResult> { const response = await fetch(url, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...(body === undefined ? {} : { "Content-Type": "application/json" }), "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }, body: body === undefined ? undefined : JSON.stringify(body) }); const payload = await response.json() as MeetingSettingsEnvelope<MeetingSettingsMutationResult>; if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname } })); if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "La modification n’a pas pu être enregistrée."); return payload.data; }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "La modification n’a pas pu être enregistrée."; }
