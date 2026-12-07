"use client";

import { useCallback, useMemo, useState } from "react";
import { Icon, type IconName } from "@/components/theme/Icon";
import { QuizPanel } from "@/components/learning/QuizPanel";
import { AssignmentPanel } from "@/components/learning/AssignmentPanel";
import { LiveSessionPanel } from "@/components/learning/LiveSessionPanel";
import { PersonalNotePanel } from "@/components/learning/PersonalNotePanel";
import type { LearningCertificate, LearningItem, LearningView } from "@/lib/learning-session-api";

interface CompletionEnvelope { success: boolean; data?: { completed: boolean; progress_percent: number; completed_items: number; total_items: number; certificates?: LearningCertificate[] }; error?: { message?: string }; }
const itemIcons: Record<LearningItem["type"], IconName> = { file: "document-download", session: "video-play", text_lesson: "note-2", quiz: "message-question", assignment: "document" };

export function LearningWorkspace({ initial, requestedItemID = "" }: { initial: LearningView; requestedItemID?: string }) {
  const [view, setView] = useState(initial);
  const allItems = useMemo(() => view.chapters.flatMap((chapter) => chapter.items), [view.chapters]);
  const initialItem = allItems.find((item) => item.public_id === requestedItemID)
    ?? allItems.find((item) => item.public_id === view.enrollment.last_viewed_item)
    ?? allItems[0];
  const [selectedID, setSelectedID] = useState(initialItem?.public_id ?? "");
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState("");
  const [sidebarOpen, setSidebarOpen] = useState(false);
  const selected = allItems.find((item) => item.public_id === selectedID) ?? initialItem;
  const manuallyCompletable = selected && ["file", "session", "text_lesson"].includes(selected.type);

  async function toggleCompletion() {
    if (!selected || !manuallyCompletable || saving) return;
    setSaving(true); setMessage("");
    const csrf = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
    try {
      const response = await fetch(`/api/v3/learning/course/${encodeURIComponent(view.course.slug)}/items/${selected.public_id}/completion`, { method: "PUT", headers: { "Content-Type": "application/json", "X-CSRF-Token": decodeURIComponent(csrf) }, body: JSON.stringify({ completed: !selected.completed }) });
      const payload = await response.json() as CompletionEnvelope;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Mise à jour impossible.");
      setView((current) => ({ ...current, progress_percent: payload.data!.progress_percent, completed_items: payload.data!.completed_items, total_items: payload.data!.total_items, certificates: payload.data!.certificates ?? current.certificates, chapters: current.chapters.map((chapter) => ({ ...chapter, items: chapter.items.map((item) => item.public_id === selected.public_id ? { ...item, completed: payload.data!.completed } : item) })) }));
    } catch (error) { setMessage(error instanceof Error ? error.message : "Mise à jour impossible."); }
    finally { setSaving(false); }
  }

	const applyEvaluationProgress = useCallback((progress: { completed: boolean; progress_percent: number; completed_items: number; total_items: number; certificates?: LearningCertificate[] }) => {
	if (!selectedID) return;
	setView((current) => ({ ...current, progress_percent: progress.progress_percent, completed_items: progress.completed_items, total_items: progress.total_items, certificates: progress.certificates ?? current.certificates, chapters: current.chapters.map((chapter) => ({ ...chapter, items: chapter.items.map((item) => item.public_id === selectedID ? { ...item, completed: progress.completed } : item) })) }));
  }, [selectedID]);

  return <div className="learning-page d-flex">
    <div className="learning-page__main">
      <header className="learning-page__top-header d-flex align-items-center justify-content-between w-100 bg-white py-16 pl-32 pr-24">
        <div><a className="font-16 font-weight-bold text-dark d-flex" href={`/course/${view.course.slug}`}>{view.course.title}</a><div className="font-12 text-gray-500 mt-4">Espace d’apprentissage sécurisé</div></div>
        <div className="d-flex align-items-center gap-8"><a aria-label="Retour au cours" className="d-flex-center size-48 rounded-circle bg-gray-100" href={`/course/${view.course.slug}`}><Icon name="arrow-right-3" size={22} /></a><button aria-label="Afficher le programme" className="d-flex d-lg-none d-flex-center size-48 rounded-circle bg-gray-100 border-0" onClick={() => setSidebarOpen(true)} type="button"><Icon name="menu-1" size={22} /></button></div>
      </header>
      <main className="learning-page__main-content">
      {view.certificates.length > 0 ? <LearningCertificateNotice certificate={view.certificates[view.certificates.length - 1]} /> : null}
      <div className="bg-white rounded-16 p-24">
        {selected ? <>
          <div className="d-flex align-items-center gap-8"><span className="d-flex-center size-40 rounded-circle bg-primary-20 text-primary"><Icon name={itemIcons[selected.type]} size={22} /></span><div><span className="font-12 text-gray-500 text-uppercase">{labelForType(selected.type)}</span><h1 className="font-24 font-weight-bold">{selected.title}</h1></div></div>
          {selected.summary ? <p className="text-gray-500 mt-20">{selected.summary}</p> : null}
          {selected.type === "quiz" ? <QuizPanel courseSlug={view.course.slug} key={selected.public_id} onProgress={applyEvaluationProgress} quizID={selected.public_id} /> : selected.type === "assignment" ? <AssignmentPanel assignmentID={selected.public_id} courseSlug={view.course.slug} key={selected.public_id} onProgress={applyEvaluationProgress} /> : selected.type === "file" ? <CourseFileCard item={selected} /> : selected.type === "session" ? <LiveSessionPanel courseSlug={view.course.slug} key={selected.public_id} sessionID={selected.public_id} /> : selected.content_text ? <div className="mt-24 font-16 text-dark learning-content-text">{selected.content_text}</div> : <EmptyContent type={selected.type} />}
          <PersonalNotePanel courseSlug={view.course.slug} itemID={selected.public_id} key={`note-${selected.public_id}`} />
          {message ? <div className="alert alert-danger mt-16">{message}</div> : null}
          {selected.type !== "quiz" && selected.type !== "assignment" ? <div className="d-flex justify-content-end mt-24">{manuallyCompletable ? <button className={`btn ${selected.completed ? "btn-outline-primary" : "btn-primary"}`} disabled={saving} onClick={toggleCompletion} type="button"><Icon name={selected.completed ? "refresh-2" : "shield-tick"} size={19} /><span className="ml-6">{saving ? "Enregistrement…" : selected.completed ? "Rouvrir" : "Marquer comme terminé"}</span></button> : <span className="font-12 text-gray-500">La validation dépend du résultat de l’évaluation.</span>}</div> : null}
        </> : <div className="text-center py-40">Aucun contenu disponible.</div>}
      </div></main>
    </div>
    <aside className={`learning-page__sidebar ${sidebarOpen ? "show-drawer" : ""}`}><div className="learning-page__sidebar-header px-16 border-bottom-gray-200"><strong>Programme</strong><button aria-label="Fermer le programme" className="d-flex-center size-40 border-0 bg-transparent" onClick={() => setSidebarOpen(false)} type="button"><Icon name="close-circle" size={25} /></button></div><div className="learning-page__sidebar-content py-12">
      <div className="px-12"><div className="card-with-mask position-relative mb-24"><div className="mask-8-white bg-primary-20" /><div className="position-relative z-index-2 bg-primary p-8 pb-12 rounded-16"><div className="bg-white rounded-12 p-12"><strong className="font-14 text-dark">{view.course.title}</strong><p className="font-12 text-gray-500 mt-2">{view.completed_items} sur {view.total_items} contenus terminés</p></div><div className="learning-progress d-flex align-items-center mt-12 rounded-4 bg-gray-100 p-2"><div className="learning-progress__bar rounded-4 bg-primary" style={{ width: `${view.progress_percent}%` }} /></div><div className="mt-4 font-12 text-white opacity-75">{view.progress_percent}% progression</div></div></div></div>
      <div className="px-12">{view.chapters.map((chapter) => <section className="mb-16" key={chapter.public_id}><h2 className="font-14 font-weight-bold mb-8">{chapter.title}</h2>{chapter.items.map((item) => <button className={`learning-next-item w-100 d-flex align-items-center text-left p-12 mb-8 rounded-12 border-0 ${item.public_id === selected?.public_id ? "bg-primary-20 text-primary" : "bg-gray-100 text-dark"}`} key={item.public_id} onClick={() => { setSelectedID(item.public_id); setSidebarOpen(false); }} type="button"><Icon name={itemIcons[item.type]} size={20} /><span className="flex-grow-1 ml-8 font-13">{item.title}</span>{item.completed ? <Icon name="shield-tick" size={18} /> : null}</button>)}</section>)}</div>
    </div></aside>
  </div>;
}

function labelForType(type: LearningItem["type"]) { return ({ file: "Fichier", session: "Session", text_lesson: "Leçon", quiz: "Quiz", assignment: "Devoir" })[type]; }
function EmptyContent({ type }: { type: LearningItem["type"] }) { return <div className="bg-gray-100 rounded-16 p-24 mt-24 text-center"><Icon name={itemIcons[type]} size={38} /><p className="font-14 text-gray-500 mt-12">{type === "session" ? "Les informations de participation seront disponibles au moment autorisé." : type === "quiz" || type === "assignment" ? "L’interface complète de cette évaluation sera activée dans la prochaine tranche." : "Le contenu sera disponible prochainement."}</p></div>; }

function CourseFileCard({ item }: { item: LearningItem }) {
  const ready = item.metadata?.available === true && typeof item.metadata?.download_path === "string";
  const volume = typeof item.metadata?.volume_label === "string" ? item.metadata.volume_label : "";
  const type = typeof item.metadata?.file_type === "string" ? item.metadata.file_type : "document";
  return <section className="bg-gray-100 rounded-16 p-24 mt-24 text-center">
    <span className="d-flex-center size-64 rounded-circle bg-primary-20 text-primary mx-auto"><Icon name="document-download" size={31} /></span>
    <h2 className="font-17 font-weight-bold mt-12">Ressource {type}</h2>
    {volume ? <p className="font-12 text-gray-500 mt-4 mb-0">Taille annoncée : {volume}</p> : null}
    {ready ? <a className="btn btn-primary mt-16" data-no-shell href={String(item.metadata!.download_path)}><Icon name="document-download" size={19} /><span className="ml-6">Télécharger le fichier</span></a> : <p className="font-13 text-gray-500 mt-16 mb-0">Cette ressource sera disponible à la date autorisée.</p>}
  </section>;
}

function LearningCertificateNotice({ certificate }: { certificate: LearningCertificate }) {
  return <section className="learning-certificate-notice bg-white rounded-16 p-20 mb-16">
    <span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="medal" size={28} /></span>
    <div className="flex-grow-1"><span className="font-12 text-gray-500 text-uppercase">Preuve obtenue</span><h2 className="font-17 mb-0">{certificate.title}</h2><p className="font-12 text-gray-500 mt-4 mb-0">Code permanent : {certificate.verification_code}</p></div>
    <div className="d-flex gap-8 flex-wrap"><a className="btn btn-outline-primary btn-sm" href={certificate.verification_path}><Icon name="shield-tick" size={17} /><span className="ml-6">Vérifier</span></a><a className="btn btn-primary btn-sm" href={certificate.print_path}><Icon name="document-download" size={17} /><span className="ml-6">Certificat</span></a></div>
  </section>;
}
