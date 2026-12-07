"use client";

import { useCallback, useEffect, useState } from "react";
import { Icon } from "@/components/theme/Icon";
import type { LiveSessionOverview } from "@/lib/learning-session-api";

interface Envelope<T> { success: boolean; data?: T; error?: { message?: string }; }

export function LiveSessionPanel({ courseSlug, sessionID }: { courseSlug: string; sessionID: string }) {
  const [session, setSession] = useState<LiveSessionOverview | null>(null);
  const [loading, setLoading] = useState(true);
  const [joining, setJoining] = useState(false);
  const [message, setMessage] = useState("");

  const load = useCallback(async (quiet = false) => {
    if (!quiet) setLoading(true);
    try {
      const response = await fetch(`/api/v3/learning/course/${encodeURIComponent(courseSlug)}/sessions/${sessionID}`, { cache: "no-store", credentials: "same-origin" });
      const payload = await response.json() as Envelope<LiveSessionOverview>;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Session indisponible.");
      setSession(payload.data); setMessage("");
    } catch (error) { setMessage(error instanceof Error ? error.message : "Session indisponible."); }
    finally { if (!quiet) setLoading(false); }
  }, [courseSlug, sessionID]);

  useEffect(() => {
    const initial = window.setTimeout(() => { void load(); }, 0);
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") void load(true); }, 60_000);
    return () => { window.clearTimeout(initial); window.clearInterval(timer); };
  }, [load]);

  async function join() {
    if (!session?.joinable || joining) return;
    setJoining(true); setMessage("");
    const csrf = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
    try {
      const response = await fetch(`/api/v3/learning/course/${encodeURIComponent(courseSlug)}/sessions/${sessionID}/join`, { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": decodeURIComponent(csrf) }, body: "{}" });
      const payload = await response.json() as Envelope<{ redirect_url: string; attendance_recorded: boolean }>;
      if (!response.ok || !payload.success || !payload.data?.redirect_url) throw new Error(payload.error?.message ?? "Accès à la session impossible.");
      window.location.assign(payload.data.redirect_url);
    } catch (error) { setMessage(error instanceof Error ? error.message : "Accès à la session impossible."); setJoining(false); }
  }

  if (loading) return <section className="bg-gray-100 rounded-16 p-24 mt-24 text-center" aria-live="polite">Chargement de la session…</section>;
  if (!session) return <section className="alert alert-danger mt-24">{message || "Session indisponible."}</section>;
  const schedule = session.scheduled_at ? new Intl.DateTimeFormat("fr-FR", { dateStyle: "long", timeStyle: "short" }).format(new Date(session.scheduled_at)) : "Date à confirmer";
  return <section className="bg-gray-100 rounded-16 p-24 mt-24">
    <div className="d-flex align-items-start gap-12">
      <span className="d-flex-center size-56 rounded-circle bg-primary-20 text-primary"><Icon name="video-play" size={28} /></span>
      <div className="flex-grow-1"><h2 className="font-18 font-weight-bold mb-4">{session.title}</h2><p className="font-13 text-gray-500 mb-0">{schedule} · {session.duration_minutes} min{session.provider ? ` · ${session.provider}` : ""}</p></div>
      <span className={`badge ${session.joinable ? "badge-success" : "badge-secondary"}`}>{statusLabel(session.status)}</span>
    </div>
    {session.description ? <p className="font-14 text-gray-600 mt-16 mb-0">{session.description}</p> : null}
    {session.attendance_status ? <p className="font-13 text-success mt-12 mb-0"><Icon name="shield-tick" size={17} /> <span className="ml-4">Présence enregistrée : {session.attendance_status}</span></p> : null}
    {message ? <div className="alert alert-danger mt-16 mb-0">{message}</div> : null}
    <div className="d-flex justify-content-end mt-20"><button className="btn btn-primary" disabled={!session.joinable || joining} onClick={join} type="button"><Icon name="video-play" size={19} /><span className="ml-6">{joining ? "Ouverture…" : session.joinable ? "Rejoindre la session" : statusHelp(session.status)}</span></button></div>
  </section>;
}

function statusLabel(status: LiveSessionOverview["status"]) { return ({ locked: "Verrouillée", unscheduled: "À planifier", scheduled: "Programmée", joinable: "Ouverte", ended: "Terminée", unavailable: "Indisponible" })[status]; }
function statusHelp(status: LiveSessionOverview["status"]) { return ({ locked: "Accès différé", unscheduled: "Date à confirmer", scheduled: "Ouverture prochaine", joinable: "Rejoindre la session", ended: "Session terminée", unavailable: "Lien indisponible" })[status]; }
