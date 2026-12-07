"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useTransition, type FormEvent } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { LearningResult, LearningResultsPage, LearningResultStatus } from "@/lib/learning-session-api";

export interface ResultFilters { kind: string; status: string; search: string; course: string; sort: string; page: number; }
const statusLabels: Record<LearningResultStatus, string> = { passed: "Réussi", failed: "Échoué", pending: "En correction", in_progress: "En cours", expired: "Expiré" };

export function LearningResultsWorkspace({ initial, filters }: { initial: LearningResultsPage; filters: ResultFilters }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const query = new URLSearchParams();
    for (const key of ["kind", "status", "search", "course", "sort"]) {
      const value = String(data.get(key) ?? "").trim();
      if (value && !(key === "sort" && value === "newest")) query.set(key, value);
    }
    startTransition(() => router.push(`/panel/results${query.size ? `?${query}` : ""}`));
  };
  return <section className="learning-results" aria-busy={pending}>
    <header className="learning-results__hero bg-white rounded-16 p-24">
      <div className="d-flex align-items-center gap-12"><span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="medal" size={27} /></span><div><span className="font-12 text-gray-500 text-uppercase">Progression vérifiable</span><h1 className="font-24 font-weight-bold mb-0">Mes résultats</h1></div></div>
      <p className="font-14 text-gray-500 mt-12 mb-0">Quiz et devoirs sont réunis sur une même échelle lisible. La note originale et le seuil de réussite restent toujours visibles.</p>
    </header>

    <div className="learning-results__stats mt-16">
      <StatCard icon="document" label="Résultats" value={initial.stats.total} />
      <StatCard icon="medal" label="Réussis" tone="success" value={initial.stats.passed} />
      <StatCard icon="clock-1" label="À corriger / en cours" tone="warning" value={initial.stats.pending + initial.stats.in_progress} />
      <StatCard icon="star-1" label="Moyenne" tone="primary" value={initial.stats.average_percent === undefined ? "—" : `${formatNumber(initial.stats.average_percent)} %`} />
    </div>

    <form className="learning-results__filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submit}>
      <label><span>Recherche</span><input defaultValue={filters.search} maxLength={255} name="search" placeholder="Quiz, devoir, cours ou formateur" type="search" /></label>
      <label><span>Type</span><select defaultValue={filters.kind} name="kind"><option value="">Tous</option><option value="quiz">Quiz</option><option value="assignment">Devoirs</option></select></label>
      <label><span>Statut</span><select defaultValue={filters.status} name="status"><option value="">Tous</option><option value="passed">Réussis</option><option value="failed">Échoués</option><option value="pending">En correction</option><option value="in_progress">En cours</option><option value="expired">Expirés</option></select></label>
      <label><span>Trier</span><select defaultValue={filters.sort} name="sort"><option value="newest">Plus récents</option><option value="oldest">Plus anciens</option><option value="grade_high">Meilleures notes</option><option value="grade_low">Notes les plus basses</option></select></label>
      <input name="course" type="hidden" value={filters.course} />
      <button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button>
    </form>

    <div className="d-flex align-items-center justify-content-between mt-16 mb-12"><p className="font-13 text-gray-500 mb-0">{initial.pagination.total} résultat{initial.pagination.total > 1 ? "s" : ""}</p>{hasFilters(filters) ? <Link className="font-13 text-primary" href="/panel/results">Réinitialiser</Link> : null}</div>
    {initial.items.length ? <div className="learning-results__list">{initial.items.map((item) => <ResultCard item={item} key={`${item.kind}-${item.public_id}`} />)}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="document" size={44} /><h2 className="font-18 mt-12">Aucun résultat trouvé</h2><p className="font-13 text-gray-500 mb-0">Terminez une évaluation ou modifiez les filtres.</p></div>}
    <ResultsPagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
  </section>;
}

function StatCard({ icon, label, value, tone = "primary" }: { icon: IconName; label: string; value: number | string; tone?: string }) { return <div className="learning-results__stat bg-white rounded-16 p-16"><span className={`learning-results__stat-icon is-${tone}`}><Icon name={icon} size={22} /></span><span>{label}</span><strong>{value}</strong></div>; }

function ResultCard({ item }: { item: LearningResult }) {
  return <article className="learning-result-card bg-white rounded-16 p-16">
    <span className={`learning-result-card__kind is-${item.kind}`}><Icon name={item.kind === "quiz" ? "message-question" : "document"} size={22} /></span>
    <div className="learning-result-card__main"><div className="d-flex align-items-center flex-wrap gap-8"><span className={`learning-result-card__status is-${item.status}`}>{statusLabels[item.status]}</span><small>{item.kind === "quiz" ? `Tentative ${item.attempt_number}` : "Devoir"}</small></div><h2>{item.title}</h2><p>{item.course_title} · {item.instructor_name}</p><time dateTime={item.attempted_at}>{new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(item.attempted_at))}</time></div>
    <div className="learning-result-card__grade"><strong>{item.grade === undefined ? "—" : formatNumber(item.grade)}</strong><span>/ {formatNumber(item.maximum_grade)}</span>{item.grade_percent === undefined ? null : <small>{formatNumber(item.grade_percent)} %</small>}</div>
    <Link aria-label={`Ouvrir ${item.title}`} className="learning-result-card__action" href={item.action_path as `/course/${string}/learning`}><Icon name="arrow-right-3" size={19} /></Link>
  </article>;
}

function ResultsPagination({ filters, page, pages }: { filters: ResultFilters; page: number; pages: number }) {
  if (pages <= 1) return null;
  const href = (target: number) => { const query = new URLSearchParams(); for (const key of ["kind", "status", "search", "course", "sort"] as const) if (filters[key] && !(key === "sort" && filters[key] === "newest")) query.set(key, String(filters[key])); query.set("page", String(target)); return `/panel/results?${query}` as `/panel/results?${string}`; };
  return <nav aria-label="Pagination des résultats" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>;
}

function hasFilters(filters: ResultFilters) { return Boolean(filters.kind || filters.status || filters.search || filters.course || filters.sort !== "newest" || filters.page > 1); }
function formatNumber(value: number) { return new Intl.NumberFormat("fr-FR", { maximumFractionDigits: 2 }).format(value); }
