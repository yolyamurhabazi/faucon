"use client";

import Link from "next/link";
import { useState } from "react";

import { csrfToken, formatDate, request, statusLabel } from "@/components/career/JobApplicationWorkspace";
import { Icon } from "@/components/theme/Icon";
import type { JobApplication, JobApplicationPage, JobInterview } from "@/lib/career-types";

const interviewModeLabel: Record<JobInterview["mode"], string> = {
  video: "Visioconférence",
  phone: "Téléphone",
  on_site: "Sur site",
};

function safeMeetingURL(value?: string) {
  if (!value) return "";
  try {
    const parsed = new URL(value);
    return parsed.protocol === "https:" || parsed.protocol === "http:" ? parsed.toString() : "";
  } catch {
    return "";
  }
}

export function MyApplicationsWorkspace({ initial }: { initial: JobApplicationPage }) {
  const [items, setItems] = useState(initial.items);
  const [message, setMessage] = useState("");

  const withdraw = async (item: JobApplication) => {
    if (!window.confirm("Retirer cette candidature ?")) return;
    try {
      const updated = await request<JobApplication>(`/api/v3/me/job-applications/${item.public_id}/withdraw`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
        body: JSON.stringify({ version: item.version }),
      });
      setItems((values) => values.map((value) => value.public_id === updated.public_id ? updated : value));
      setMessage("Candidature retirée.");
    } catch (error) {
      setMessage((error as Error).message);
    }
  };

  return <main className="career-workspace pb-80">
    <section className="career-workspace__hero bg-white rounded-24 p-24">
      <span><Icon name="briefcase" size={30} /></span>
      <div><small>Carrière</small><h1>Mes candidatures</h1><p>Suivez chaque étape sans exposer vos données privées.</p></div>
      <strong>{initial.pagination.total}</strong>
    </section>
    {message ? <p aria-live="polite" className="career-workspace__message mt-12">{message}</p> : null}
    <section className="career-list mt-14">
      {items.length ? items.map((item) => <article className="career-application-card bg-white rounded-20 p-20" key={item.public_id}>
        <div className="career-application-card__heading">
          <div><span className={`career-status is-${item.status}`}>{statusLabel(item.status)}</span><h2><Link href={`/jobs/${item.job.slug}`}>{item.job.title}</Link></h2><p>Envoyée le {formatDate(item.submitted_at)}</p></div>
          <Icon name="briefcase" size={26} />
        </div>
        {item.cover_letter ? <p className="career-application-card__letter">{item.cover_letter}</p> : null}
        {item.interviews.map((interview) => {
          const meetingURL = interview.mode === "video" ? safeMeetingURL(interview.meeting_url) : "";
          return <div className="career-interview" key={interview.public_id}>
            <Icon name="calendar-tick" size={20} />
            <div>
              <strong>{new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(interview.scheduled_at))}</strong>
              <span>{interview.duration_minutes} minutes · {interviewModeLabel[interview.mode]}</span>
              {interview.location ? <span>{interview.location}</span> : null}
              {interview.candidate_note ? <p>{interview.candidate_note}</p> : null}
              {meetingURL ? <a className="career-interview__link" data-no-shell href={meetingURL} rel="noopener noreferrer" target="_blank"><Icon name="video-play" size={16} />Rejoindre l’entretien</a> : null}
            </div>
          </div>;
        })}
        <div className="career-application-card__actions">
          <Link className="btn btn-outline-primary" href={`/jobs/${item.job.slug}`}><Icon name="eye" size={17} />Voir l’offre</Link>
          {!['accepted', 'rejected', 'withdrawn'].includes(item.status) ? <button className="btn btn-outline-danger" onClick={() => void withdraw(item)} type="button"><Icon name="close-circle" size={17} />Retirer</button> : null}
        </div>
      </article>) : <article className="bg-white rounded-20 p-40 text-center"><Icon name="document" size={36} /><h2>Aucune candidature</h2><p>Les offres auxquelles vous postulez apparaîtront ici.</p><Link className="btn btn-primary mt-12" href="/jobs">Explorer les emplois</Link></article>}
    </section>
  </main>;
}
