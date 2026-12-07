"use client";

import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { LearningCalendar, LearningCalendarEvent, LearningCalendarEventType } from "@/lib/learning-session-api";

const labels: Record<LearningCalendarEventType, string> = {
  course_start: "Début du cours",
  course_access_expiry: "Fin d’accès",
  live_session: "Session en direct",
  quiz_expiry: "Quiz à terminer",
  assignment_deadline: "Devoir à rendre",
};
const icons: Record<LearningCalendarEventType, IconName> = {
  course_start: "calendar-tick",
  course_access_expiry: "clock-1",
  live_session: "video-play",
  quiz_expiry: "message-question",
  assignment_deadline: "document",
};
const weekdays = ["Lun", "Mar", "Mer", "Jeu", "Ven", "Sam", "Dim"];

interface Props { initial: LearningCalendar; initialMonth: string; }

export function LearningCalendarWorkspace({ initial, initialMonth }: Props) {
  const [calendar, setCalendar] = useState(initial);
  const [month, setMonth] = useState(initialMonth);
  const [timezone, setTimezone] = useState(initial.timezone);
  const [selected, setSelected] = useState(`${initialMonth}-01`);
  const [enabled, setEnabled] = useState<Set<LearningCalendarEventType>>(() => new Set(Object.keys(labels) as LearningCalendarEventType[]));
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const initialRender = useRef(true);

  useEffect(() => {
    const detected = Intl.DateTimeFormat().resolvedOptions().timeZone;
    if (detected && detected !== initial.timezone) queueMicrotask(() => setTimezone(detected));
  }, [initial.timezone]);

  useEffect(() => {
    if (initialRender.current && month === initialMonth && timezone === initial.timezone) {
      initialRender.current = false;
      return;
    }
    initialRender.current = false;
    const controller = new AbortController();
    const { from, to } = monthRange(month);
    setLoading(true);
    setError("");
    void fetch(`/api/v3/me/calendar?${new URLSearchParams({ from, to, timezone })}`, { credentials: "same-origin", cache: "no-store", signal: controller.signal, headers: { Accept: "application/json" } })
      .then(async (response) => {
        const payload = await response.json() as { success?: boolean; data?: LearningCalendar; error?: { message?: string } };
        if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Le calendrier est indisponible.");
        setCalendar(payload.data);
      })
      .catch((reason: unknown) => {
        if (!(reason instanceof DOMException && reason.name === "AbortError")) setError(reason instanceof Error ? reason.message : "Le calendrier est indisponible.");
      })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [initial, initialMonth, month, timezone]);

  const visibleEvents = useMemo(() => calendar.events.filter((event) => enabled.has(event.type)), [calendar.events, enabled]);
  const eventsByDay = useMemo(() => {
    const grouped = new Map<string, LearningCalendarEvent[]>();
    for (const event of visibleEvents) {
      const key = localDateKey(event.starts_at, timezone);
      grouped.set(key, [...(grouped.get(key) ?? []), event]);
    }
    return grouped;
  }, [visibleEvents, timezone]);
  const days = useMemo(() => calendarDays(month), [month]);
  const selectedEvents = eventsByDay.get(selected) ?? [];

  const moveMonth = (delta: number) => {
    const [year, value] = month.split("-").map(Number);
    const date = new Date(Date.UTC(year, value - 1 + delta, 1));
    const next = `${date.getUTCFullYear()}-${pad(date.getUTCMonth() + 1)}`;
    setMonth(next);
    setSelected(`${next}-01`);
  };
  const toggle = (type: LearningCalendarEventType) => setEnabled((current) => {
    const next = new Set(current);
    if (next.has(type)) next.delete(type); else next.add(type);
    return next;
  });

  return <section className="learning-calendar" aria-busy={loading}>
    <header className="learning-calendar__hero bg-white rounded-16 p-24">
      <div className="learning-calendar__hero-copy">
        <span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="calendar" size={27} /></span>
        <div><span className="font-12 text-gray-500 text-uppercase">Organisation pédagogique</span><h1 className="font-24 font-weight-bold mb-0">Mon calendrier</h1></div>
      </div>
      <p className="font-14 text-gray-500 mt-12 mb-0">Vos cours, sessions en direct, quiz et devoirs sont réunis ici sans dupliquer les données pédagogiques.</p>
    </header>

    <div className="learning-calendar__filters bg-white rounded-16 p-16 mt-16" aria-label="Types d’échéances">
      {(Object.keys(labels) as LearningCalendarEventType[]).map((type) => <button aria-pressed={enabled.has(type)} className={`learning-calendar__filter ${enabled.has(type) ? "is-active" : ""}`} data-event-type={type} key={type} onClick={() => toggle(type)} type="button"><Icon name={icons[type]} size={17} /><span>{labels[type]}</span></button>)}
    </div>

    <div className="learning-calendar__layout mt-16">
      <div className="learning-calendar__month bg-white rounded-16 p-16">
        <div className="learning-calendar__toolbar">
          <button aria-label="Mois précédent" className="learning-calendar__icon-button" onClick={() => moveMonth(-1)} type="button"><Icon name="arrow-right-3" size={20} /></button>
          <h2>{monthLabel(month)}</h2>
          <div className="d-flex align-items-center gap-8">
            <button className="btn btn-outline-primary btn-sm" onClick={() => { const now = new Date(); const current = `${now.getFullYear()}-${pad(now.getMonth() + 1)}`; setMonth(current); setSelected(`${current}-${pad(now.getDate())}`); }} type="button">Aujourd’hui</button>
            <button aria-label="Mois suivant" className="learning-calendar__icon-button" onClick={() => moveMonth(1)} type="button"><Icon name="arrow-right-3" size={20} /></button>
          </div>
        </div>
        {error ? <div className="learning-calendar__error" role="alert">{error}</div> : null}
        <div className="learning-calendar__weekdays" aria-hidden="true">{weekdays.map((day) => <span key={day}>{day}</span>)}</div>
        <div className="learning-calendar__grid" role="grid" aria-label={monthLabel(month)}>
          {days.map((day) => {
            const dayEvents = eventsByDay.get(day.key) ?? [];
            return <button aria-label={`${day.label}, ${dayEvents.length} événement${dayEvents.length > 1 ? "s" : ""}`} aria-selected={selected === day.key} className={`learning-calendar__day ${day.inMonth ? "" : "is-outside"} ${selected === day.key ? "is-selected" : ""}`} key={day.key} onClick={() => setSelected(day.key)} role="gridcell" type="button">
              <span>{day.number}</span><span className="learning-calendar__dots">{dayEvents.slice(0, 3).map((event) => <i data-event-type={event.type} key={event.public_id} />)}</span>
            </button>;
          })}
        </div>
      </div>

      <aside className="learning-calendar__agenda bg-white rounded-16 p-16" aria-live="polite">
        <div className="learning-calendar__agenda-title"><div><span className="font-11 text-gray-500 text-uppercase">Échéances</span><h2>{longDate(selected)}</h2></div><span className="learning-calendar__count">{selectedEvents.length}</span></div>
        {selectedEvents.length ? <div className="learning-calendar__events">{selectedEvents.map((event) => <CalendarEventCard event={event} key={event.public_id} timezone={timezone} />)}</div> : <div className="learning-calendar__empty"><Icon name="calendar-tick" size={38} /><strong>Aucune échéance ce jour</strong><span>Sélectionnez une date marquée dans le calendrier.</span></div>}
      </aside>
    </div>
    <p className="font-11 text-gray-500 mt-12 mb-0">Fuseau horaire : {timezone} · {calendar.total} échéance{calendar.total > 1 ? "s" : ""} sur la période.</p>
  </section>;
}

function CalendarEventCard({ event, timezone }: { event: LearningCalendarEvent; timezone: string }) {
  const time = event.all_day ? "Toute la journée" : new Intl.DateTimeFormat("fr-FR", { timeZone: timezone, hour: "2-digit", minute: "2-digit" }).format(new Date(event.starts_at));
  return <Link className={`learning-calendar__event ${event.completed ? "is-completed" : ""}`} data-event-type={event.type} href={event.action_path as `/course/${string}/learning`}>
    <span className="learning-calendar__event-icon"><Icon name={icons[event.type]} size={20} /></span>
    <span className="learning-calendar__event-copy"><small>{labels[event.type]} · {time}</small><strong>{event.title}</strong><span>{event.course_title}</span></span>
    <Icon name="arrow-right-3" size={17} />
  </Link>;
}

function monthRange(month: string) { const [year, value] = month.split("-").map(Number); const next = new Date(Date.UTC(year, value, 1)); return { from: `${month}-01`, to: `${next.getUTCFullYear()}-${pad(next.getUTCMonth() + 1)}-01` }; }
function monthLabel(month: string) { const [year, value] = month.split("-").map(Number); const label = new Intl.DateTimeFormat("fr-FR", { month: "long", year: "numeric", timeZone: "UTC" }).format(new Date(Date.UTC(year, value - 1, 1))); return label.charAt(0).toUpperCase() + label.slice(1); }
function longDate(value: string) { const [year, month, day] = value.split("-").map(Number); return new Intl.DateTimeFormat("fr-FR", { weekday: "long", day: "numeric", month: "long" }).format(new Date(Date.UTC(year, month - 1, day))); }
function pad(value: number) { return String(value).padStart(2, "0"); }
function localDateKey(value: string, timezone: string) { const parts = new Intl.DateTimeFormat("en-CA", { timeZone: timezone, year: "numeric", month: "2-digit", day: "2-digit" }).formatToParts(new Date(value)); const get = (type: string) => parts.find((part) => part.type === type)?.value ?? ""; return `${get("year")}-${get("month")}-${get("day")}`; }
function calendarDays(month: string) { const [year, value] = month.split("-").map(Number); const first = new Date(Date.UTC(year, value - 1, 1)); const mondayOffset = (first.getUTCDay() + 6) % 7; const start = new Date(first); start.setUTCDate(1 - mondayOffset); return Array.from({ length: 42 }, (_, index) => { const date = new Date(start); date.setUTCDate(start.getUTCDate() + index); const key = `${date.getUTCFullYear()}-${pad(date.getUTCMonth() + 1)}-${pad(date.getUTCDate())}`; return { key, number: date.getUTCDate(), inMonth: date.getUTCMonth() === value - 1, label: longDate(key) }; }); }
