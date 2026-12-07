"use client";

import type { Route } from "next";
import Link from "next/link";
import { useMemo, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { PublicMeetingAvailability, PublicMeetingSlot } from "@/lib/public-meeting-api";

interface MutationEnvelope { success?: boolean; data?: { booking_public_id: string; cart_item_public_id?: string; amount_minor: number; currency: string; free: boolean; redirect_to: string }; error?: { message?: string } }

export function PublicMeetingReservation({ availability }: { availability: PublicMeetingAvailability }) {
  const [selected, setSelected] = useState("");
  const [meetingType, setMeetingType] = useState<"online" | "in_person">("online");
  const [participants, setParticipants] = useState(1);
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<MutationEnvelope["data"]>();
  const requestID = useRef("");
  const slot = useMemo(() => availability.slots.find((item) => item.public_id === selected), [availability.slots, selected]);
  const estimatedAmount = slot ? reservationPrice(availability, slot, meetingType, participants) : 0;

  const choose = (item: PublicMeetingSlot) => {
    setSelected(item.public_id);
    setMeetingType(item.available_types.includes("online") ? "online" : "in_person");
    setError(""); setResult(undefined); requestID.current = "";
  };

  const reserve = async () => {
    if (!slot || busy) return;
    requestID.current ||= crypto.randomUUID(); setBusy(true); setError("");
    try {
      const response = await fetch(`/api/v3/instructors/${encodeURIComponent(availability.instructor.username)}/meeting-bookings`, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current }, body: JSON.stringify({ slot_public_id: slot.public_id, date: availability.selected_date, meeting_type: meetingType, participant_count: participants, description }) });
      const payload = await response.json() as MutationEnvelope;
      if (response.status === 401 || response.status === 403) { window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: `/users/${availability.instructor.username}/meetings?date=${availability.selected_date}` } })); return; }
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "La réservation n’a pas pu être créée.");
      setResult(payload.data); requestID.current = "";
      if (!payload.data.free) window.dispatchEvent(new CustomEvent("cart:updated"));
    } catch (caught) { setError(caught instanceof Error ? caught.message : "La réservation n’a pas pu être créée."); }
    finally { setBusy(false); }
  };

  return <section className="public-meeting__booking bg-white rounded-20 p-20 mt-16">
    <header><div><small>CRÉNEAUX DISPONIBLES</small><h2>Choisissez votre horaire</h2><p>Heures affichées dans le fuseau {availability.settings.timezone}.</p></div><span>{availability.slots.length} créneau{availability.slots.length > 1 ? "x" : ""}</span></header>
    {availability.slots.length ? <div className="public-meeting__slots">{availability.slots.map((item) => <button aria-pressed={selected === item.public_id} className={selected === item.public_id ? "is-selected" : ""} key={item.public_id} onClick={() => choose(item)} type="button"><Icon name="clock-1" size={20}/><span><strong>{item.start_time} – {item.end_time}</strong><small>{item.duration_minutes} min · {typeLabel(item.available_types)}</small></span><b>{priceLabel(item, availability.settings.currency)}</b></button>)}</div> : <div className="public-meeting__empty"><Icon name="calendar" size={36}/><strong>Aucun créneau ce jour</strong><span>Choisissez une autre date pour afficher les prochaines disponibilités.</span></div>}
    {slot ? <div className="public-meeting__form">
      <label><span>Format</span><select className="form-control" onChange={(event) => setMeetingType(event.target.value as "online" | "in_person")} value={meetingType}>{slot.available_types.includes("online") ? <option value="online">En ligne</option> : null}{slot.available_types.includes("in_person") ? <option value="in_person">En présentiel</option> : null}</select></label>
      {availability.settings.group_meeting ? <label><span>Participants</span><input className="form-control" max={meetingType === "online" ? availability.settings.online_group_max_students ?? 100 : availability.settings.in_person_group_max_students ?? 100} min="1" onChange={(event) => setParticipants(Math.max(1, Number(event.target.value) || 1))} type="number" value={participants}/></label> : null}
      <label className="is-wide"><span>Objectif du rendez-vous (facultatif)</span><textarea className="form-control" maxLength={2000} onChange={(event) => setDescription(event.target.value)} placeholder="Expliquez brièvement votre besoin…" rows={3} value={description}/></label>
      <div className="public-meeting__submit"><span><small>Montant estimé</small><strong>{formatMoney(estimatedAmount, availability.settings.currency)}</strong></span><button className="btn btn-primary" disabled={busy || Boolean(result)} onClick={() => void reserve()} type="button"><Icon name={busy ? "refresh-2" : result ? "tick-circle" : "calendar-tick"} size={19}/><span>{busy ? "Réservation…" : result ? "Réservé" : estimatedAmount === 0 ? "Réserver gratuitement" : "Ajouter au panier"}</span></button></div>
      {error ? <p className="public-meeting__feedback is-error" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
      {result ? <p className="public-meeting__feedback is-success" role="status"><Icon name="tick-circle" size={18}/><span>{result.free ? "Votre rendez-vous est confirmé." : "Le créneau est bloqué pendant 30 minutes et ajouté au panier."}</span><Link href={result.redirect_to as Route}>{result.free ? "Voir mes rendez-vous" : "Ouvrir le panier"}<Icon name="arrow-right-1" size={17}/></Link></p> : null}
    </div> : null}
  </section>;
}

function selectedPrice(slot: PublicMeetingSlot, type: "online" | "in_person") { return type === "online" ? slot.online_price_minor ?? 0 : slot.in_person_price_minor ?? 0; }
function reservationPrice(availability: PublicMeetingAvailability, slot: PublicMeetingSlot, type: "online" | "in_person", participants: number) {
  const settings = availability.settings;
  let amount = selectedPrice(slot, type);
  if (settings.group_meeting && participants > 1) {
    const minimum = type === "online" ? settings.online_group_min_students : settings.in_person_group_min_students;
    const groupAmount = type === "online" ? settings.online_group_amount_minor : settings.in_person_group_amount_minor;
    if (minimum && participants >= minimum && groupAmount !== undefined) {
      amount = Math.floor((groupAmount * participants * slot.duration_minutes + 30) / 60);
      if (settings.discount_percent && settings.discount_percent > 0) amount = Math.max(0, Math.floor(amount * (100 - settings.discount_percent) / 100));
      return amount;
    }
    amount *= participants;
  }
  return amount;
}
function priceLabel(slot: PublicMeetingSlot, currency: string) { const values = slot.available_types.map((type) => selectedPrice(slot, type)); const minimum = Math.min(...values); return minimum === 0 ? "Gratuit" : `Dès ${formatMoney(minimum, currency)}`; }
function typeLabel(types: string[]) { return types.length > 1 ? "En ligne ou présentiel" : types[0] === "in_person" ? "En présentiel" : "En ligne"; }
function formatMoney(value: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(value / 100); }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
