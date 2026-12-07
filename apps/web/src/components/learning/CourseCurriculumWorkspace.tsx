"use client";

import { useRef, useState, type FormEvent, type ReactNode } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CourseCurriculum, CurriculumAssignmentResource, CurriculumChapter, CurriculumItem, CurriculumMutation, CurriculumQuizQuestion } from "@/lib/learning-session-api";

interface Envelope { success?: boolean; data?: CurriculumMutation; error?: { message?: string }; }

export function CourseCurriculumWorkspace({ initial }: { initial: CourseCurriculum }) {
  const [curriculum, setCurriculum] = useState(initial);
  const [chapterEditor, setChapterEditor] = useState<"new" | string | null>(null);
  const [itemEditor, setItemEditor] = useState<{ chapterID: string; type: CurriculumItem["type"]; item?: CurriculumItem } | null>(null);
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const keys = useRef<Record<string, string>>({});
  const base = `/api/v3/instructor/courses/${encodeURIComponent(curriculum.course_public_id)}/authoring`;

  const run = async (operation: string, path: string, method: "POST" | "PATCH" | "DELETE", body?: object) => {
    if (busy || !curriculum.can_edit) return null;
    keys.current[operation] ||= crypto.randomUUID();
    setBusy(operation); setNotice(""); setError("");
    try {
      const response = await fetch(`${base}${path}`, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...(body ? { "Content-Type": "application/json" } : {}), "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] }, body: body ? JSON.stringify(body) : undefined });
      const payload = await response.json() as Envelope;
      if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname } }));
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Le programme n’a pas pu être modifié.");
      delete keys.current[operation];
      setCurriculum(payload.data.curriculum);
      setNotice(payload.data.reused ? "Cette modification avait déjà été confirmée." : "Le programme a été mis à jour.");
      return payload.data.curriculum;
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le programme n’a pas pu être modifié."); return null; }
    finally { setBusy(""); }
  };

  const runUpload = async (operation: string, path: string, body: FormData, successMessage = "Le fichier privé a été ajouté au cours.") => {
    if (busy || !curriculum.can_edit) return null;
    keys.current[operation] ||= crypto.randomUUID();
    setBusy(operation); setNotice(""); setError("");
    try {
      const response = await fetch(`${base}${path}`, { method: "POST", credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": keys.current[operation] }, body });
      const payload = await response.json() as Envelope;
      if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname } }));
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "Le fichier n’a pas pu être envoyé.");
      delete keys.current[operation];
      setCurriculum(payload.data.curriculum);
      setNotice(payload.data.reused ? "Ce fichier avait déjà été confirmé." : successMessage);
      return payload.data.curriculum;
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le fichier n’a pas pu être envoyé."); return null; }
    finally { setBusy(""); }
  };

  const saveChapter = async (event: FormEvent<HTMLFormElement>, chapter?: CurriculumChapter) => {
    event.preventDefault(); const data = new FormData(event.currentTarget);
    const path = chapter ? `/chapters/${chapter.public_id}` : "/chapters";
    if (await run(`chapter:${chapter?.public_id ?? "new"}`, path, chapter ? "PATCH" : "POST", { title: String(data.get("title") ?? "").trim(), require_all_contents: data.has("require_all_contents") })) setChapterEditor(null);
  };
  const saveLesson = async (event: FormEvent<HTMLFormElement>, chapterID: string, item?: CurriculumItem) => {
    event.preventDefault(); const data = new FormData(event.currentTarget); const study = String(data.get("study_time_minutes") ?? "").trim();
    const input = { title: String(data.get("title") ?? "").trim(), summary: String(data.get("summary") ?? "").trim(), content: String(data.get("content") ?? "").trim(), accessibility: String(data.get("accessibility") ?? "paid"), study_time_minutes: study ? Number(study) : null, access_after_days: Number(data.get("access_after_days") ?? 0), check_previous_parts: data.has("check_previous_parts"), image: String(data.get("image") ?? "").trim() };
    const path = item ? `/items/${item.public_id}/text-lesson` : `/chapters/${chapterID}/text-lessons`;
    if (await run(`lesson:${item?.public_id ?? chapterID}`, path, item ? "PATCH" : "POST", input)) setItemEditor(null);
  };
  const saveCourseFile = async (event: FormEvent<HTMLFormElement>, chapterID: string, item?: CurriculumItem) => {
    event.preventDefault(); const data = new FormData(event.currentTarget); const source = textValue(data, "source_kind");
    if (!item && source === "upload") {
      const selected = data.get("file");
      if (!(selected instanceof File) || selected.size < 1) { setError("Sélectionnez un fichier pédagogique pris en charge."); return; }
      if (await runUpload(`file-upload:${chapterID}`, `/chapters/${chapterID}/file-uploads`, data)) setItemEditor(null);
      return;
    }
    const input = { title: textValue(data, "title"), description: textValue(data, "description"), accessibility: textValue(data, "accessibility") || "paid", downloadable: data.has("downloadable"), online_viewer: data.has("online_viewer"), access_after_days: numberValue(data, "access_after_days", 0), check_previous_parts: data.has("check_previous_parts") };
    const uploaded = Boolean(item && item.source_kind !== "external_link");
    const path = item ? `/items/${item.public_id}/${uploaded ? "uploaded-file" : "file"}` : `/chapters/${chapterID}/files`;
    const body = uploaded ? input : { ...input, external_url: textValue(data, "external_url") };
    if (await run(`file:${item?.public_id ?? chapterID}`, path, item ? "PATCH" : "POST", body)) setItemEditor(null);
  };
  const saveActivity = async (event: FormEvent<HTMLFormElement>, chapterID: string, type: Exclude<CurriculumItem["type"], "text_lesson">, item?: CurriculumItem) => {
    event.preventDefault();
    const data = new FormData(event.currentTarget);
    const input = activityPayload(type, data);
    const plural = { file: "files", session: "sessions", quiz: "quizzes", assignment: "assignments" }[type];
    const path = item ? `/items/${item.public_id}/${type}` : `/chapters/${chapterID}/${plural}`;
    if (await run(`${type}:${item?.public_id ?? chapterID}`, path, item ? "PATCH" : "POST", input)) setItemEditor(null);
  };
  const saveQuestion = async (event: FormEvent<HTMLFormElement>, quizID: string, question?: CurriculumQuizQuestion) => {
    event.preventDefault(); const data = new FormData(event.currentTarget);
    let answers: unknown[] = [];
    try { answers = JSON.parse(textValue(data, "answers_json") || "[]") as unknown[]; } catch { setError("Les réponses du quiz sont invalides."); return false; }
    const input = { type: textValue(data, "type"), title: textValue(data, "title"), correct_text: textValue(data, "correct_text"), grade: numberValue(data, "grade", 0), negative_grade: numberValue(data, "negative_grade", 0), image: textValue(data, "image"), video: textValue(data, "video"), answers };
    const path = question ? `/items/${quizID}/questions/${question.public_id}` : `/items/${quizID}/questions`;
    const next = await run(`question:${question?.public_id ?? quizID}`, path, question ? "PATCH" : "POST", input);
    if (next) { refreshQuizEditor(next, quizID); return true; }
    return false;
  };
  const archiveQuestion = async (quizID: string, questionID: string) => {
    if (!window.confirm("Voulez-vous supprimer cette question avant publication du quiz ?")) return;
    const next = await run(`question-archive:${questionID}`, `/items/${quizID}/questions/${questionID}`, "DELETE");
    if (next) refreshQuizEditor(next, quizID);
  };
  const reorderQuestion = async (quizID: string, questionID: string, direction: "up" | "down") => { const next = await run(`question-order:${questionID}:${direction}`, `/items/${quizID}/questions/reorder`, "POST", { question_id: questionID, direction }); if (next) refreshQuizEditor(next, quizID); };
  const refreshQuizEditor = (next: CourseCurriculum, quizID: string) => {
    for (const chapter of next.chapters) { const item = chapter.items.find((candidate) => candidate.public_id === quizID); if (item) { setItemEditor({ chapterID: chapter.public_id, type: "quiz", item }); return; } }
  };
  const uploadAssignmentResource = async (event: FormEvent<HTMLFormElement>, assignmentID: string) => {
    event.preventDefault(); const data = new FormData(event.currentTarget); const selected = data.get("file");
    if (!(selected instanceof File) || selected.size < 1) { setError("Sélectionnez un document de consigne pris en charge."); return false; }
    const next = await runUpload(`assignment-resource:${assignmentID}`, `/items/${assignmentID}/assignment-resources`, data, "La ressource privée du devoir a été ajoutée.");
    if (next) { refreshAssignmentEditor(next, assignmentID); return true; }
    return false;
  };
  const renameAssignmentResource = async (assignmentID: string, resourceID: string, title: string) => { const next = await run(`assignment-resource-title:${resourceID}`, `/items/${assignmentID}/assignment-resources/${resourceID}`, "PATCH", { title }); if (next) refreshAssignmentEditor(next, assignmentID); return Boolean(next); };
  const archiveAssignmentResource = async (assignmentID: string, resourceID: string) => { if (!window.confirm("Voulez-vous archiver cette ressource privée du devoir ?")) return; const next = await run(`assignment-resource-archive:${resourceID}`, `/items/${assignmentID}/assignment-resources/${resourceID}`, "DELETE"); if (next) refreshAssignmentEditor(next, assignmentID); };
  const reorderAssignmentResource = async (assignmentID: string, resourceID: string, direction: "up" | "down") => { const next = await run(`assignment-resource-order:${resourceID}:${direction}`, `/items/${assignmentID}/assignment-resources/${resourceID}/move`, "POST", { direction }); if (next) refreshAssignmentEditor(next, assignmentID); };
  const refreshAssignmentEditor = (next: CourseCurriculum, assignmentID: string) => {
    for (const chapter of next.chapters) { const item = chapter.items.find((candidate) => candidate.public_id === assignmentID); if (item) { setItemEditor({ chapterID: chapter.public_id, type: "assignment", item }); return; } }
  };
  const archive = async (kind: "chapter" | "lesson" | "file" | "session" | "quiz" | "assignment", id: string) => {
    const label = kind === "chapter" ? "ce chapitre et le masquer du programme" : "ce contenu";
    if (!window.confirm(`Voulez-vous archiver ${label} ?`)) return;
    const path = kind === "chapter" ? `/chapters/${id}` : `/items/${id}/${kind === "lesson" ? "text-lesson" : kind}`;
    await run(`archive:${id}`, path, "DELETE");
  };
  const reorder = async (resourceType: "chapter" | "item", resourceID: string, direction: "up" | "down") => { await run(`order:${resourceID}:${direction}`, "/curriculum/reorder", "POST", { resource_type: resourceType, resource_id: resourceID, direction }); };

  return <section className="course-curriculum mt-16" aria-busy={Boolean(busy)}>
    <header className="course-curriculum__header bg-white rounded-16 p-20">
      <div><span className="course-curriculum__icon"><Icon name="book-1" size={23} /></span><div><h2>Programme du cours</h2><p>Organisez les chapitres et contenus dans l’ordre suivi par les apprenants.</p></div></div>
      <button className="btn btn-primary btn-sm" disabled={!curriculum.can_edit || Boolean(busy)} onClick={() => setChapterEditor("new")} type="button"><Icon name="add" size={17} /><span className="ml-6">Ajouter un chapitre</span></button>
    </header>
    {!curriculum.can_edit ? <div className="course-authoring__alert is-warning mt-12"><Icon name="clock-1" size={19} /><span>Le programme est verrouillé pendant la validation du cours.</span></div> : null}
    {notice ? <div className="course-authoring__alert is-success mt-12" aria-live="polite"><Icon name="tick-circle" size={19} /><span>{notice}</span></div> : null}
    {error ? <div className="course-authoring__alert is-danger mt-12" aria-live="assertive"><Icon name="close-circle" size={19} /><span>{error}</span></div> : null}
    {chapterEditor === "new" ? <ChapterForm busy={Boolean(busy)} onCancel={() => setChapterEditor(null)} onSubmit={(event) => void saveChapter(event)} /> : null}
    <div className="course-curriculum__chapters mt-12">
      {curriculum.chapters.map((chapter, chapterIndex) => <article className="course-curriculum__chapter bg-white rounded-16" key={chapter.public_id}>
        <header className="course-curriculum__chapter-head">
          <span className="course-curriculum__number">{chapterIndex + 1}</span><div><h3>{chapter.title}</h3><p>{chapter.items.length} contenu{chapter.items.length > 1 ? "s" : ""}{chapter.require_all_contents ? " · progression séquentielle" : ""}</p></div>
          <div className="course-curriculum__compact-actions">
            <IconButton disabled={!curriculum.can_edit || chapterIndex === 0 || Boolean(busy)} icon="arrow-up" label="Monter le chapitre" onClick={() => void reorder("chapter", chapter.public_id, "up")} />
            <IconButton disabled={!curriculum.can_edit || chapterIndex === curriculum.chapters.length - 1 || Boolean(busy)} icon="arrow-down" label="Descendre le chapitre" onClick={() => void reorder("chapter", chapter.public_id, "down")} />
            <IconButton disabled={!curriculum.can_edit || Boolean(busy)} icon="edit-2" label="Modifier le chapitre" onClick={() => setChapterEditor(chapter.public_id)} />
            <IconButton danger disabled={!curriculum.can_edit || Boolean(busy)} icon="trash" label="Archiver le chapitre" onClick={() => void archive("chapter", chapter.public_id)} />
          </div>
        </header>
        {chapterEditor === chapter.public_id ? <ChapterForm busy={Boolean(busy)} chapter={chapter} onCancel={() => setChapterEditor(null)} onSubmit={(event) => void saveChapter(event, chapter)} /> : null}
        <div className="course-curriculum__items">
          {chapter.items.map((item, itemIndex) => <div className="course-curriculum__item" key={item.public_id}>
            <span className="course-curriculum__item-icon"><Icon name={itemIcon(item.type)} size={19} /></span><div><strong>{item.title || typeLabel(item.type)}</strong><small>{typeLabel(item.type)}{item.type === "text_lesson" ? ` · ${item.accessibility === "free" ? "accès libre" : "accès inscrit"}${item.study_time_minutes ? ` · ${item.study_time_minutes} min` : ""}` : " · édition dans son module dédié"}</small></div>
            <div className="course-curriculum__compact-actions">
              <IconButton disabled={!curriculum.can_edit || itemIndex === 0 || Boolean(busy)} icon="arrow-up" label="Monter le contenu" onClick={() => void reorder("item", item.public_id, "up")} />
              <IconButton disabled={!curriculum.can_edit || itemIndex === chapter.items.length - 1 || Boolean(busy)} icon="arrow-down" label="Descendre le contenu" onClick={() => void reorder("item", item.public_id, "down")} />
              {item.editable ? <><IconButton disabled={!curriculum.can_edit || Boolean(busy)} icon="edit-2" label={`Modifier : ${item.title}`} onClick={() => setItemEditor({ chapterID: chapter.public_id, type: item.type, item })} /><IconButton danger disabled={!curriculum.can_edit || Boolean(busy)} icon="trash" label={`Archiver : ${item.title}`} onClick={() => void archive(item.type === "text_lesson" ? "lesson" : item.type, item.public_id)} /></> : null}
            </div>
          </div>)}
          {!chapter.items.length ? <div className="course-curriculum__empty">Ce chapitre ne contient encore aucun élément.</div> : null}
        </div>
        {itemEditor?.chapterID === chapter.public_id ? <ItemEditor busy={Boolean(busy)} editor={itemEditor} onArchiveAssignmentResource={archiveAssignmentResource} onArchiveQuestion={archiveQuestion} onCancel={() => setItemEditor(null)} onRenameAssignmentResource={renameAssignmentResource} onReorderAssignmentResource={reorderAssignmentResource} onReorderQuestion={reorderQuestion} onSaveActivity={saveActivity} onSaveCourseFile={saveCourseFile} onSaveLesson={saveLesson} onSaveQuestion={saveQuestion} onUploadAssignmentResource={uploadAssignmentResource} /> : <div className="course-curriculum__add-types">
          {(["text_lesson", "file", "session", "quiz", "assignment"] as const).map((type) => <button disabled={!curriculum.can_edit || Boolean(busy)} key={type} onClick={() => setItemEditor({ chapterID: chapter.public_id, type })} type="button"><Icon name={itemIcon(type)} size={17} /><span>{addLabel(type)}</span></button>)}
        </div>}
      </article>)}
      {!curriculum.chapters.length ? <div className="course-curriculum__empty-card bg-white rounded-16 p-40 text-center"><Icon name="book-1" size={42} /><h3>Commencez par un chapitre</h3><p>Les leçons, fichiers, directs, quiz et devoirs seront organisés à l’intérieur.</p></div> : null}
    </div>
  </section>;
}

function ChapterForm({ chapter, busy, onCancel, onSubmit }: { chapter?: CurriculumChapter; busy: boolean; onCancel: () => void; onSubmit: (event: FormEvent<HTMLFormElement>) => void }) { return <form className="course-curriculum__inline-form" onSubmit={onSubmit}><label><span>Titre du chapitre</span><input defaultValue={chapter?.title ?? ""} maxLength={255} minLength={2} name="title" required /></label><label className="course-authoring__check"><input defaultChecked={chapter?.require_all_contents} name="require_all_contents" type="checkbox" /><span>Suivre tous les contenus dans l’ordre</span></label><div><button className="btn btn-primary btn-sm" disabled={busy} type="submit">Enregistrer</button><button className="btn btn-outline-primary btn-sm" disabled={busy} onClick={onCancel} type="button">Annuler</button></div></form>; }

function LessonForm({ item, busy, onCancel, onSubmit }: { item?: CurriculumItem; busy: boolean; onCancel: () => void; onSubmit: (event: FormEvent<HTMLFormElement>) => void }) { return <form className="course-curriculum__lesson-form" onSubmit={onSubmit}><h4>{item ? "Modifier la leçon" : "Nouvelle leçon texte"}</h4><div className="course-authoring__fields"><label className="is-wide"><span>Titre</span><input defaultValue={item?.title ?? ""} maxLength={255} minLength={3} name="title" required /></label><label className="is-wide"><span>Résumé</span><textarea defaultValue={item?.summary ?? ""} maxLength={1000} name="summary" rows={2} /></label><label className="is-wide"><span>Contenu</span><textarea defaultValue={item?.content ?? ""} maxLength={100000} name="content" placeholder="Le texte reste inerte et sécurisé lors de l’affichage." rows={8} /></label><label><span>Accès</span><select defaultValue={item?.accessibility ?? "paid"} name="accessibility"><option value="paid">Apprenants inscrits</option><option value="free">Accès libre</option></select></label><label><span>Temps d’étude (minutes)</span><input defaultValue={item?.study_time_minutes ?? ""} max={10080} min={1} name="study_time_minutes" type="number" /></label><label><span>Disponible après (jours)</span><input defaultValue={item?.access_after_days ?? 0} max={36500} min={0} name="access_after_days" type="number" /></label><label><span>Image</span><input defaultValue={item?.image ?? ""} maxLength={500} name="image" placeholder="https://… ou /store/…" /></label></div><label className="course-authoring__check mt-12"><input defaultChecked={item?.check_previous_parts} name="check_previous_parts" type="checkbox" /><span>Exiger les contenus précédents</span></label><div className="course-curriculum__form-actions"><button className="btn btn-primary btn-sm" disabled={busy} type="submit"><Icon name="document" size={16} /><span className="ml-6">Enregistrer la leçon</span></button><button className="btn btn-outline-primary btn-sm" disabled={busy} onClick={onCancel} type="button">Annuler</button></div></form>; }

function ItemEditor({ editor, busy, onCancel, onSaveLesson, onSaveCourseFile, onSaveActivity, onSaveQuestion, onArchiveQuestion, onReorderQuestion, onUploadAssignmentResource, onRenameAssignmentResource, onArchiveAssignmentResource, onReorderAssignmentResource }: {
  editor: { chapterID: string; type: CurriculumItem["type"]; item?: CurriculumItem };
  busy: boolean;
  onCancel: () => void;
  onSaveLesson: (event: FormEvent<HTMLFormElement>, chapterID: string, item?: CurriculumItem) => Promise<void>;
  onSaveCourseFile: (event: FormEvent<HTMLFormElement>, chapterID: string, item?: CurriculumItem) => Promise<void>;
  onSaveActivity: (event: FormEvent<HTMLFormElement>, chapterID: string, type: Exclude<CurriculumItem["type"], "text_lesson">, item?: CurriculumItem) => Promise<void>;
  onSaveQuestion: (event: FormEvent<HTMLFormElement>, quizID: string, question?: CurriculumQuizQuestion) => Promise<boolean>;
  onArchiveQuestion: (quizID: string, questionID: string) => Promise<void>;
  onReorderQuestion: (quizID: string, questionID: string, direction: "up" | "down") => Promise<void>;
  onUploadAssignmentResource: (event: FormEvent<HTMLFormElement>, assignmentID: string) => Promise<boolean>;
  onRenameAssignmentResource: (assignmentID: string, resourceID: string, title: string) => Promise<boolean>;
  onArchiveAssignmentResource: (assignmentID: string, resourceID: string) => Promise<void>;
  onReorderAssignmentResource: (assignmentID: string, resourceID: string, direction: "up" | "down") => Promise<void>;
}) {
  if (editor.type === "text_lesson") return <LessonForm busy={busy} item={editor.item} onCancel={onCancel} onSubmit={(event) => void onSaveLesson(event, editor.chapterID, editor.item)} />;
  const type = editor.type;
  const submit = (event: FormEvent<HTMLFormElement>) => void onSaveActivity(event, editor.chapterID, type, editor.item);
  if (editor.type === "file") return <CourseFileForm busy={busy} item={editor.item} onCancel={onCancel} onSubmit={(event) => void onSaveCourseFile(event, editor.chapterID, editor.item)} />;
  if (editor.type === "session") return <LiveSessionForm busy={busy} item={editor.item} onCancel={onCancel} onSubmit={submit} />;
  if (editor.type === "quiz") return <QuizForm busy={busy} item={editor.item} onArchiveQuestion={onArchiveQuestion} onCancel={onCancel} onReorderQuestion={onReorderQuestion} onSaveQuestion={onSaveQuestion} onSubmit={submit} />;
  return <AssignmentForm busy={busy} item={editor.item} onArchiveResource={onArchiveAssignmentResource} onCancel={onCancel} onRenameResource={onRenameAssignmentResource} onReorderResource={onReorderAssignmentResource} onSubmit={submit} onUploadResource={onUploadAssignmentResource} />;
}

interface ActivityFormProps { item?: CurriculumItem; busy: boolean; onCancel: () => void; onSubmit: (event: FormEvent<HTMLFormElement>) => void; }

function CourseFileForm({ item, busy, onCancel, onSubmit }: ActivityFormProps) {
  const existingSource = item ? (item.source_kind === "external_link" ? "external_link" : "upload") : null;
  const [source, setSource] = useState<"external_link" | "upload">(existingSource ?? "external_link");
  const uploaded = source === "upload";
  return <ActivityForm icon="document-download" item={item} title={item ? "Modifier la ressource" : "Nouvelle ressource pédagogique"} busy={busy} onCancel={onCancel} onSubmit={onSubmit}>
    <input name="source_kind" type="hidden" value={source}/>
    {!item ? <label className="is-wide"><span>Source</span><select onChange={(event) => setSource(event.target.value as "external_link" | "upload")} value={source}><option value="external_link">Lien externe sécurisé</option><option value="upload">Fichier privé à déposer</option></select></label> : null}
    <label className="is-wide"><span>Titre</span><input defaultValue={item?.title ?? ""} maxLength={255} minLength={3} name="title" required /></label>
    <label className="is-wide"><span>Description</span><textarea defaultValue={item?.summary ?? ""} maxLength={5000} name="description" rows={3} /></label>
    {uploaded && !item ? <label className="is-wide"><span>Fichier privé · 25 Mo maximum</span><input accept=".pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.zip,.png,.jpg,.jpeg,.webp" name="file" required type="file"/><small>Le type réel, la taille et l’empreinte du fichier sont contrôlés avant enregistrement.</small></label> : null}
    {uploaded && item ? <div className="course-curriculum__uploaded-file is-wide"><Icon name="document-download" size={20}/><div><strong>{item.original_name || "Fichier privé"}</strong><small>{item.mime_type || "Type vérifié"}{item.size_bytes ? ` · ${formatBytes(item.size_bytes)}` : ""} · {item.scan_status === "ready" ? "prêt" : "en contrôle"}</small></div></div> : null}
    {!uploaded ? <label className="is-wide"><span>Lien sécurisé</span><input defaultValue={item?.external_url ?? ""} maxLength={2000} name="external_url" placeholder="https://…" required type="url" /></label> : null}
    <label><span>Accès</span><select defaultValue={item?.accessibility ?? "paid"} name="accessibility"><option value="paid">Apprenants inscrits</option><option value="free">Accès libre</option></select></label>
    <label><span>Disponible après (jours)</span><input defaultValue={item?.access_after_days ?? 0} max={36500} min={0} name="access_after_days" type="number" /></label>
    <label className="course-authoring__check"><input defaultChecked={item?.downloadable ?? true} name="downloadable" type="checkbox" /><span>Autoriser l’ouverture</span></label>
    <label className="course-authoring__check"><input defaultChecked={item?.online_viewer} name="online_viewer" type="checkbox" /><span>Lecteur intégré</span></label>
    <label className="course-authoring__check"><input defaultChecked={item?.check_previous_parts} name="check_previous_parts" type="checkbox" /><span>Exiger les contenus précédents</span></label>
  </ActivityForm>;
}

function LiveSessionForm({ item, busy, onCancel, onSubmit }: ActivityFormProps) { return <ActivityForm icon="video-play" item={item} title={item ? "Modifier la session" : "Nouvelle session en direct"} busy={busy} onCancel={onCancel} onSubmit={onSubmit}><label className="is-wide"><span>Titre</span><input defaultValue={item?.title ?? ""} maxLength={255} minLength={3} name="title" required /></label><label className="is-wide"><span>Description</span><textarea defaultValue={item?.summary ?? ""} maxLength={5000} name="description" rows={3} /></label><label><span>Fournisseur</span><input defaultValue={item?.provider ?? "custom"} maxLength={32} name="provider" pattern="[a-z0-9][a-z0-9_-]{0,31}" placeholder="zoom, jitsi, custom" /></label><label><span>Date et heure</span><input defaultValue={dateTimeLocal(item?.scheduled_at)} name="scheduled_at" type="datetime-local" /></label><label><span>Durée (minutes)</span><input defaultValue={item?.duration_minutes ?? 60} max={1440} min={1} name="duration_minutes" type="number" /></label><label><span>Ouverture avant (minutes)</span><input defaultValue={item?.join_before_minutes ?? 15} max={240} min={0} name="join_before_minutes" type="number" /></label><label><span>Tolérance après (minutes)</span><input defaultValue={item?.extra_join_minutes ?? 0} max={240} min={0} name="extra_join_minutes" type="number" /></label><label><span>Disponible après (jours)</span><input defaultValue={item?.access_after_days ?? 0} max={36500} min={0} name="access_after_days" type="number" /></label><label className="is-wide"><span>Lien privé de réunion</span><input defaultValue={item?.join_url ?? ""} maxLength={2000} name="join_url" placeholder="https://…" type="url" /></label><label className="course-authoring__check"><input defaultChecked={item?.attendance_enabled} name="attendance_enabled" type="checkbox" /><span>Enregistrer la présence</span></label><label className="course-authoring__check"><input defaultChecked={item?.check_previous_parts} name="check_previous_parts" type="checkbox" /><span>Exiger les contenus précédents</span></label>{item?.join_url ? <label className="course-authoring__check"><input name="remove_join_url" type="checkbox" /><span>Supprimer le lien actuel</span></label> : null}</ActivityForm>; }

function QuizForm({ item, busy, onCancel, onSubmit, onSaveQuestion, onArchiveQuestion, onReorderQuestion }: ActivityFormProps & {
  onSaveQuestion: (event: FormEvent<HTMLFormElement>, quizID: string, question?: CurriculumQuizQuestion) => Promise<boolean>;
  onArchiveQuestion: (quizID: string, questionID: string) => Promise<void>;
  onReorderQuestion: (quizID: string, questionID: string, direction: "up" | "down") => Promise<void>;
}) { return <><ActivityForm icon="message-question" item={item} title={item ? "Modifier le quiz" : "Nouveau quiz"} busy={busy} onCancel={onCancel} onSubmit={onSubmit}><label className="is-wide"><span>Titre</span><input defaultValue={item?.title ?? ""} maxLength={255} minLength={3} name="title" required /></label><label className="is-wide"><span>Description</span><textarea defaultValue={item?.summary ?? ""} maxLength={5000} name="description" rows={3} /></label><label><span>Durée limite (minutes)</span><input defaultValue={item?.time_limit_minutes ?? ""} max={1440} min={1} name="time_limit_minutes" type="number" /></label><label><span>Nombre de tentatives</span><input defaultValue={item?.attempt_limit ?? ""} max={1000} min={1} name="attempt_limit" type="number" /></label><label><span>Note totale calculée</span><input defaultValue={item?.total_mark ?? 0} name="total_mark" readOnly step="0.01" type="number" /></label><label><span>Note de réussite</span><input defaultValue={item?.pass_mark ?? 0} max={1000000} min={0} name="pass_mark" required step="0.01" type="number" /></label><label><span>Expiration (jours)</span><input defaultValue={item?.expiry_days ?? ""} max={36500} min={1} name="expiry_days" type="number" /></label><label><span>Questions affichées</span><input defaultValue={item?.display_question_count ?? ""} max={10000} min={1} name="display_question_count" type="number" /></label><label className="course-authoring__check"><input defaultChecked={item?.certificate_enabled} name="certificate_enabled" type="checkbox" /><span>Certificat après réussite</span></label><label className="course-authoring__check"><input defaultChecked={item?.randomize_questions} name="randomize_questions" type="checkbox" /><span>Mélanger les questions</span></label><label className="course-authoring__check"><input defaultChecked={item?.display_limited_questions} name="display_limited_questions" type="checkbox" /><span>Limiter les questions affichées</span></label>{item ? <p className="course-curriculum__form-note">La note totale est recalculée depuis les {item.question_count ?? 0} question(s).</p> : null}</ActivityForm>{item ? <QuizQuestionManager busy={busy} item={item} onArchive={onArchiveQuestion} onReorder={onReorderQuestion} onSave={onSaveQuestion} /> : null}</>; }

function QuizQuestionManager({ item, busy, onSave, onArchive, onReorder }: { item: CurriculumItem; busy: boolean; onSave: (event: FormEvent<HTMLFormElement>, quizID: string, question?: CurriculumQuizQuestion) => Promise<boolean>; onArchive: (quizID: string, questionID: string) => Promise<void>; onReorder: (quizID: string, questionID: string, direction: "up" | "down") => Promise<void> }) {
  const [editing, setEditing] = useState<"new" | CurriculumQuizQuestion | null>(null);
  const questions = item.questions ?? [];
  const save = async (event: FormEvent<HTMLFormElement>) => { if (await onSave(event, item.public_id, editing === "new" ? undefined : editing ?? undefined)) setEditing(null); };
  return <section className="quiz-question-manager"><header><div><Icon name="message-question" size={19}/><div><strong>Questions du quiz</strong><small>{questions.length} question(s) · {item.total_mark ?? 0} point(s)</small></div></div><button className="btn btn-outline-primary btn-sm" disabled={busy} onClick={() => setEditing("new")} type="button"><Icon name="add" size={16}/><span className="ml-6">Ajouter</span></button></header>{questions.map((question, index) => <div className="quiz-question-row" key={question.public_id}><span>{index + 1}</span><div><strong>{question.title}</strong><small>{questionTypeLabel(question.type)} · {question.grade} point(s) · {question.answers.length} réponse(s)</small></div><div className="course-curriculum__compact-actions"><IconButton disabled={busy || index === 0} icon="arrow-up" label="Monter la question" onClick={() => void onReorder(item.public_id, question.public_id, "up")} /><IconButton disabled={busy || index === questions.length - 1} icon="arrow-down" label="Descendre la question" onClick={() => void onReorder(item.public_id, question.public_id, "down")} /><IconButton disabled={busy} icon="edit-2" label="Modifier la question" onClick={() => setEditing(question)} /><IconButton danger disabled={busy} icon="trash" label="Supprimer la question" onClick={() => void onArchive(item.public_id, question.public_id)} /></div></div>)}{!questions.length ? <div className="course-curriculum__empty">Ajoutez au moins une question avant de publier ce quiz.</div> : null}{editing ? <QuizQuestionForm busy={busy} onCancel={() => setEditing(null)} onSubmit={(event) => void save(event)} question={editing === "new" ? undefined : editing} /> : null}</section>;
}

function QuizQuestionForm({ question, busy, onCancel, onSubmit }: { question?: CurriculumQuizQuestion; busy: boolean; onCancel: () => void; onSubmit: (event: FormEvent<HTMLFormElement>) => void }) {
  const [type, setType] = useState<CurriculumQuizQuestion["type"]>(question?.type ?? "multiple");
  const initial = question?.answers.length ? question.answers.map((answer) => ({ title: answer.title, correct: answer.correct })) : [{ title: type === "true_false" ? "Vrai" : "", correct: true }, { title: type === "true_false" ? "Faux" : "", correct: false }];
  const [answers, setAnswers] = useState(initial);
  const changeType = (next: CurriculumQuizQuestion["type"]) => { setType(next); if (next === "descriptive") setAnswers([]); else if (next === "true_false") setAnswers([{ title: "Vrai", correct: true }, { title: "Faux", correct: false }]); else if (answers.length < 2) setAnswers([{ title: "", correct: true }, { title: "", correct: false }]); };
  const setCorrect = (selected: number) => setAnswers(answers.map((answer, index) => ({ ...answer, correct: index === selected })));
  return <form className="quiz-question-form" onSubmit={onSubmit}><h5>{question ? "Modifier la question" : "Nouvelle question"}</h5><div className="course-authoring__fields"><label><span>Type</span><select name="type" onChange={(event) => changeType(event.target.value as CurriculumQuizQuestion["type"])} value={type}><option value="multiple">Choix unique</option><option value="true_false">Vrai / Faux</option><option value="descriptive">Réponse descriptive</option></select></label><label><span>Points</span><input defaultValue={question?.grade ?? 1} max={1000000} min={0.01} name="grade" required step="0.01" type="number" /></label><label><span>Pénalité</span><input defaultValue={question?.negative_grade ?? 0} max={1000000} min={0} name="negative_grade" step="0.01" type="number" /></label><label className="is-wide"><span>Question</span><textarea defaultValue={question?.title ?? ""} maxLength={5000} minLength={3} name="title" required rows={3} /></label><label><span>Image</span><input defaultValue={question?.image ?? ""} maxLength={500} name="image" placeholder="https://…" /></label><label><span>Vidéo</span><input defaultValue={question?.video ?? ""} maxLength={500} name="video" placeholder="https://…" /></label>{type === "descriptive" ? <label className="is-wide"><span>Réponse indicative</span><textarea defaultValue={question?.correct_text ?? ""} maxLength={5000} name="correct_text" rows={3} /></label> : <><input name="correct_text" type="hidden" value=""/><input name="answers_json" type="hidden" value={JSON.stringify(answers.map((answer) => ({ ...answer, image: "" })))}/><div className="quiz-question-answers is-wide">{answers.map((answer, index) => <div key={index}><input aria-label={`Réponse correcte ${index + 1}`} checked={answer.correct} name="correct_choice" onChange={() => setCorrect(index)} type="radio"/><input aria-label={`Réponse ${index + 1}`} maxLength={1000} onChange={(event) => setAnswers(answers.map((value, answerIndex) => answerIndex === index ? { ...value, title: event.target.value } : value))} required value={answer.title}/>{type === "multiple" && answers.length > 2 ? <button aria-label="Retirer cette réponse" onClick={() => setAnswers(answers.filter((_, answerIndex) => answerIndex !== index).map((value, answerIndex) => ({ ...value, correct: value.correct || answerIndex === 0 && !answers.some((candidate, candidateIndex) => candidateIndex !== index && candidate.correct) })))} type="button"><Icon name="trash" size={15}/></button> : null}</div>)}</div>{type === "multiple" && answers.length < 20 ? <button className="quiz-question-form__add" onClick={() => setAnswers([...answers, { title: "", correct: false }])} type="button"><Icon name="add" size={15}/>Ajouter une réponse</button> : null}</>}</div>{type === "descriptive" ? <input name="answers_json" type="hidden" value="[]"/> : null}<div className="course-curriculum__form-actions"><button className="btn btn-primary btn-sm" disabled={busy} type="submit">Enregistrer la question</button><button className="btn btn-outline-primary btn-sm" disabled={busy} onClick={onCancel} type="button">Annuler</button></div></form>;
}

function AssignmentForm({ item, busy, onCancel, onSubmit, onUploadResource, onRenameResource, onArchiveResource, onReorderResource }: ActivityFormProps & {
  onUploadResource: (event: FormEvent<HTMLFormElement>, assignmentID: string) => Promise<boolean>;
  onRenameResource: (assignmentID: string, resourceID: string, title: string) => Promise<boolean>;
  onArchiveResource: (assignmentID: string, resourceID: string) => Promise<void>;
  onReorderResource: (assignmentID: string, resourceID: string, direction: "up" | "down") => Promise<void>;
}) { return <><ActivityForm icon="task-square" item={item} title={item ? "Modifier le devoir" : "Nouveau devoir"} busy={busy} onCancel={onCancel} onSubmit={onSubmit}><label className="is-wide"><span>Titre</span><input defaultValue={item?.title ?? ""} maxLength={255} minLength={3} name="title" required /></label><label className="is-wide"><span>Consignes</span><textarea defaultValue={item?.summary ?? ""} maxLength={5000} name="description" rows={5} /></label><label><span>Note totale</span><input defaultValue={item?.grade ?? 20} max={1000000} min={0.01} name="grade" required step="0.01" type="number" /></label><label><span>Note de réussite</span><input defaultValue={item?.pass_grade ?? 10} max={1000000} min={0} name="pass_grade" required step="0.01" type="number" /></label><label><span>Nombre de tentatives</span><input defaultValue={item?.attempt_limit ?? ""} max={1000} min={1} name="attempt_limit" type="number" /></label><label><span>Délai après inscription (jours)</span><input defaultValue={item?.deadline_days ?? ""} max={36500} min={0} name="deadline_days" type="number" /></label><label><span>Disponible après (jours)</span><input defaultValue={item?.access_after_days ?? 0} max={36500} min={0} name="access_after_days" type="number" /></label><label className="course-authoring__check"><input defaultChecked={item?.check_previous_parts} name="check_previous_parts" type="checkbox" /><span>Exiger les contenus précédents</span></label></ActivityForm>{item ? <AssignmentResourceManager busy={busy} item={item} onArchive={onArchiveResource} onRename={onRenameResource} onReorder={onReorderResource} onUpload={onUploadResource} /> : null}</>; }

function AssignmentResourceManager({ item, busy, onUpload, onRename, onArchive, onReorder }: { item: CurriculumItem; busy: boolean; onUpload: (event: FormEvent<HTMLFormElement>, assignmentID: string) => Promise<boolean>; onRename: (assignmentID: string, resourceID: string, title: string) => Promise<boolean>; onArchive: (assignmentID: string, resourceID: string) => Promise<void>; onReorder: (assignmentID: string, resourceID: string, direction: "up" | "down") => Promise<void> }) {
  const [editing, setEditing] = useState<CurriculumAssignmentResource | null>(null);
  const resources = item.assignment_resources ?? [];
  const upload = async (event: FormEvent<HTMLFormElement>) => { const form = event.currentTarget; if (await onUpload(event, item.public_id)) form.reset(); };
  const rename = async (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); if (!editing) return; const title = textValue(new FormData(event.currentTarget), "title"); if (title && await onRename(item.public_id, editing.public_id, title)) setEditing(null); };
  return <section className="assignment-resource-manager"><header><div><Icon name="document-download" size={19}/><div><strong>Documents du devoir</strong><small>{resources.length} ressource(s) privée(s), accessibles uniquement aux participants autorisés.</small></div></div></header>{resources.map((resource, index) => <div className="assignment-resource-row" key={resource.public_id}><span><Icon name="document" size={18}/></span><div><strong>{resource.title}</strong><small>{resource.original_name}{resource.size_bytes ? ` · ${formatBytes(resource.size_bytes)}` : ""} · {resource.scan_status === "ready" ? "prêt" : "en contrôle"}</small></div><div className="course-curriculum__compact-actions"><IconButton disabled={busy || index === 0} icon="arrow-up" label="Monter la ressource" onClick={() => void onReorder(item.public_id, resource.public_id, "up")} /><IconButton disabled={busy || index === resources.length - 1} icon="arrow-down" label="Descendre la ressource" onClick={() => void onReorder(item.public_id, resource.public_id, "down")} /><IconButton disabled={busy} icon="edit-2" label="Renommer la ressource" onClick={() => setEditing(resource)} /><IconButton danger disabled={busy} icon="trash" label="Archiver la ressource" onClick={() => void onArchive(item.public_id, resource.public_id)} /></div></div>)}{editing ? <form className="assignment-resource-manager__rename" onSubmit={(event) => void rename(event)}><label><span>Nouveau titre</span><input defaultValue={editing.title} maxLength={255} minLength={1} name="title" required /></label><button className="btn btn-primary btn-sm" disabled={busy} type="submit">Enregistrer</button><button className="btn btn-outline-primary btn-sm" disabled={busy} onClick={() => setEditing(null)} type="button">Annuler</button></form> : null}<form className="assignment-resource-manager__upload" encType="multipart/form-data" onSubmit={(event) => void upload(event)}><label><span>Titre du document</span><input maxLength={255} name="title" placeholder="Cahier des charges, données…" required /></label><label><span>Fichier privé · 25 Mo maximum</span><input accept=".pdf,.txt,.csv,.doc,.docx,.xls,.xlsx,.ppt,.pptx,.zip,.png,.jpg,.jpeg,.webp" name="file" required type="file" /></label><button className="btn btn-outline-primary btn-sm" disabled={busy} type="submit"><Icon name="document-download" size={16}/><span className="ml-6">Ajouter le document</span></button></form></section>;
}

function ActivityForm({ title, icon, busy, onCancel, onSubmit, children }: ActivityFormProps & { title: string; icon: "document-download" | "video-play" | "message-question" | "task-square"; children: ReactNode }) { return <form className="course-curriculum__lesson-form" onSubmit={onSubmit}><h4><Icon name={icon} size={18} />{title}</h4><div className="course-authoring__fields">{children}</div><div className="course-curriculum__form-actions"><button className="btn btn-primary btn-sm" disabled={busy} type="submit"><Icon name="tick-circle" size={16} /><span className="ml-6">Enregistrer</span></button><button className="btn btn-outline-primary btn-sm" disabled={busy} onClick={onCancel} type="button">Annuler</button></div></form>; }

function activityPayload(type: Exclude<CurriculumItem["type"], "text_lesson">, data: FormData): Record<string, unknown> {
  const base = { title: textValue(data, "title"), description: textValue(data, "description") };
  if (type === "file") return { ...base, external_url: textValue(data, "external_url"), accessibility: textValue(data, "accessibility") || "paid", downloadable: data.has("downloadable"), online_viewer: data.has("online_viewer"), access_after_days: numberValue(data, "access_after_days", 0), check_previous_parts: data.has("check_previous_parts") };
  if (type === "session") { const scheduled = textValue(data, "scheduled_at"); return { ...base, provider: textValue(data, "provider"), scheduled_at: scheduled ? new Date(scheduled).toISOString() : null, duration_minutes: optionalNumber(data, "duration_minutes"), access_after_days: numberValue(data, "access_after_days", 0), check_previous_parts: data.has("check_previous_parts"), attendance_enabled: data.has("attendance_enabled"), extra_join_minutes: numberValue(data, "extra_join_minutes", 0), join_before_minutes: numberValue(data, "join_before_minutes", 15), join_url: textValue(data, "join_url"), remove_join_url: data.has("remove_join_url") }; }
  if (type === "quiz") return { ...base, time_limit_minutes: optionalNumber(data, "time_limit_minutes"), attempt_limit: optionalNumber(data, "attempt_limit"), pass_mark: numberValue(data, "pass_mark", 0), total_mark: numberValue(data, "total_mark", 0), expiry_days: optionalNumber(data, "expiry_days"), certificate_enabled: data.has("certificate_enabled"), randomize_questions: data.has("randomize_questions"), display_question_count: optionalNumber(data, "display_question_count"), display_limited_questions: data.has("display_limited_questions") };
  return { ...base, grade: numberValue(data, "grade", 0), pass_grade: numberValue(data, "pass_grade", 0), attempt_limit: optionalNumber(data, "attempt_limit"), deadline_days: optionalNumber(data, "deadline_days"), access_after_days: numberValue(data, "access_after_days", 0), check_previous_parts: data.has("check_previous_parts") };
}

function IconButton({ icon, label, onClick, disabled = false, danger = false }: { icon: "arrow-up" | "arrow-down" | "edit-2" | "trash"; label: string; onClick: () => void; disabled?: boolean; danger?: boolean }) { return <button aria-label={label} className={danger ? "is-danger" : ""} disabled={disabled} onClick={onClick} title={label} type="button"><Icon name={icon} size={17} /></button>; }
function itemIcon(type: CurriculumItem["type"]): "document" | "video-play" | "message-question" | "task-square" | "document-download" {
  const icons = { text_lesson: "document", session: "video-play", quiz: "message-question", assignment: "task-square", file: "document-download" } as const;
  return icons[type];
}
function typeLabel(type: CurriculumItem["type"]) { return { text_lesson:"Leçon texte",session:"Session en direct",quiz:"Quiz",assignment:"Devoir",file:"Fichier" }[type]; }
function questionTypeLabel(type: CurriculumQuizQuestion["type"]) { return { multiple: "Choix unique", true_false: "Vrai / Faux", descriptive: "Réponse descriptive" }[type]; }
function addLabel(type: CurriculumItem["type"]) { return { text_lesson: "Leçon", file: "Ressource", session: "Direct", quiz: "Quiz", assignment: "Devoir" }[type]; }
function textValue(data: FormData, name: string) { return String(data.get(name) ?? "").trim(); }
function numberValue(data: FormData, name: string, fallback: number) { const value = Number(textValue(data, name)); return Number.isFinite(value) ? value : fallback; }
function optionalNumber(data: FormData, name: string) { const raw = textValue(data, name); if (!raw) return null; const value = Number(raw); return Number.isFinite(value) ? value : null; }
function formatBytes(value: number) { if (value < 1024) return `${value} o`; if (value < 1024 * 1024) return `${Math.round(value / 1024)} Ko`; return `${(value / (1024 * 1024)).toFixed(1)} Mo`; }
function dateTimeLocal(value?: string) { if (!value) return ""; const date = new Date(value); if (Number.isNaN(date.getTime())) return ""; return new Date(date.getTime() - date.getTimezoneOffset() * 60_000).toISOString().slice(0, 16); }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
