"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState, type FormEvent, type ReactNode } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CourseAuthoringDraft, CourseAuthoringInput, CourseAuthoringMutation, CourseAuthoringOptions, CourseAuthoringType } from "@/lib/learning-session-api";

interface Envelope { success?: boolean; data?: CourseAuthoringMutation; error?: { message?: string }; }

export function CourseAuthoringWorkspace({ options, initial }: { options: CourseAuthoringOptions; initial?: CourseAuthoringDraft }) {
  const router = useRouter();
  const formRef = useRef<HTMLFormElement>(null);
  const mutationKey = useRef("");
  const submitKey = useRef("");
  const [course, setCourse] = useState(initial);
  const [courseType, setCourseType] = useState<CourseAuthoringType>(initial?.type ?? "course");
  const [dirty, setDirty] = useState(false);
  const [busy, setBusy] = useState<"save" | "submit" | "">("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const locked = course?.can_edit === false;

  const save = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy || locked) return;
    setBusy("save"); setError(""); setNotice("");
    mutationKey.current ||= crypto.randomUUID();
    try {
      const input = formInput(new FormData(event.currentTarget));
      const endpoint = course ? `/api/v3/instructor/courses/${encodeURIComponent(course.public_id)}/editor` : "/api/v3/instructor/courses";
      const payload = await mutate(endpoint, course ? "PATCH" : "POST", input, mutationKey.current);
      mutationKey.current = "";
      setCourse(payload.course);
      setCourseType(payload.course.type);
      setDirty(false);
      setNotice(payload.reused ? "Cet enregistrement avait déjà été confirmé." : "Le cours a été enregistré.");
      if (!course) router.replace(payload.course.editor_path as Route);
      router.refresh();
    } catch (caught) { setError(messageOf(caught)); }
    finally { setBusy(""); }
  };

  const submit = async () => {
    if (!course || busy || dirty || !course.can_submit) return;
    if (!window.confirm("Soumettre ce cours à la validation ? Vous ne pourrez plus le modifier pendant l’examen.")) return;
    setBusy("submit"); setError(""); setNotice("");
    submitKey.current ||= crypto.randomUUID();
    try {
      const payload = await mutate(`/api/v3/instructor/courses/${encodeURIComponent(course.public_id)}/submit`, "POST", {}, submitKey.current);
      submitKey.current = "";
      setCourse(payload.course);
      setNotice("Le cours a été soumis à la validation.");
      router.refresh();
    } catch (caught) { setError(messageOf(caught)); }
    finally { setBusy(""); }
  };

  return <main className="course-authoring pb-80">
    <header className="course-authoring__hero bg-white rounded-16 p-24">
      <div className="course-authoring__heading"><span className="course-authoring__hero-icon"><Icon name="edit-2" size={27} /></span><div><span className="font-12 text-gray-500 text-uppercase">Espace formateur</span><h1 className="font-24 font-weight-bold mb-0">{course ? "Modifier le cours" : "Créer un cours"}</h1></div></div>
      <div className="course-authoring__hero-actions">{course ? <span className={`course-authoring__status is-${course.status}`}>{statusLabel(course.status)}</span> : null}<Link className="btn btn-outline-primary btn-sm" href="/panel/courses"><Icon name="arrow-left" size={17} /><span className="ml-6">Mes cours</span></Link></div>
    </header>
    {locked ? <div className="course-authoring__alert is-warning mt-16" role="status"><Icon name="clock-1" size={20} /><span>Ce cours est en cours de validation. Son contenu est temporairement verrouillé.</span></div> : null}
    {notice ? <div className="course-authoring__alert is-success mt-16" aria-live="polite"><Icon name="tick-circle" size={20} /><span>{notice}</span></div> : null}
    {error ? <div className="course-authoring__alert is-danger mt-16" aria-live="assertive"><Icon name="close-circle" size={20} /><span>{error}</span></div> : null}
    <form className="course-authoring__form mt-16" onChange={() => setDirty(true)} onSubmit={save} ref={formRef}>
      <fieldset disabled={locked || Boolean(busy)}>
        <EditorSection icon="document" title="Informations principales">
          <div className="course-authoring__fields">
            <Field label="Type de cours"><select defaultValue={initial?.type ?? "course"} name="type" onChange={(event) => setCourseType(event.target.value as CourseAuthoringType)} required>{options.types.map((value) => <option key={value} value={value}>{typeLabel(value)}</option>)}</select></Field>
            <Field label="Catégorie"><select defaultValue={initial?.category?.public_id ?? ""} name="category_id"><option value="">Sans catégorie</option>{options.categories.map((category) => <option key={category.public_id} value={category.public_id}>{category.title}</option>)}</select></Field>
            <Field className="is-wide" label="Titre"><input defaultValue={initial?.title ?? ""} maxLength={255} minLength={3} name="title" placeholder="Ex. Développement web moderne" required /></Field>
            <Field className="is-wide" label="Résumé"><textarea defaultValue={initial?.summary ?? ""} maxLength={600} name="summary" placeholder="Présentez le résultat concret du cours en quelques phrases." rows={3} /></Field>
            <Field className="is-wide" label="Description complète"><textarea defaultValue={initial?.description ?? ""} maxLength={30000} name="description" placeholder="Objectifs, public cible, méthode et prérequis." rows={8} /></Field>
            <Field className="is-wide" label="Description SEO"><textarea defaultValue={initial?.seo_description ?? ""} maxLength={320} name="seo_description" rows={2} /></Field>
          </div>
        </EditorSection>
        <EditorSection icon="calendar-tick" title="Organisation et accès">
          <div className="course-authoring__fields">
            <Field label="Durée totale (minutes)"><input defaultValue={initial?.duration_minutes ?? 0} max={525600} min={0} name="duration_minutes" type="number" /></Field>
            <Field label="Fuseau horaire"><input defaultValue={initial?.timezone ?? "UTC"} maxLength={100} name="timezone" placeholder="Africa/Kinshasa" required /></Field>
            <Field label="Capacité"><input defaultValue={initial?.capacity ?? ""} max={1000000} min={1} name="capacity" placeholder="Illimitée" type="number" /></Field>
            <Field label="Durée d’accès (jours)"><input defaultValue={initial?.access_days ?? ""} max={36500} min={1} name="access_days" placeholder="Illimitée" type="number" /></Field>
            {courseType === "webinar" ? <Field className="is-wide" label="Début du direct"><input defaultValue={toLocalDateTime(initial?.starts_at)} name="starts_at" required type="datetime-local" /></Field> : null}
          </div>
        </EditorSection>
        <EditorSection icon="card" title="Tarification">
          <div className="course-authoring__fields">
            <Field label="Prix"><input defaultValue={formatMinor(initial?.price_minor ?? 0)} inputMode="decimal" name="price" pattern="^[0-9]+([.,][0-9]{1,2})?$" placeholder="0,00" /></Field>
            <Field label="Devise"><select defaultValue={initial?.currency ?? "USD"} name="currency">{options.currencies.map((currency) => <option key={currency} value={currency}>{currency}</option>)}</select></Field>
          </div>
        </EditorSection>
        <EditorSection icon="setting" title="Visibilité et fonctionnalités">
          <div className="course-authoring__switches">
            <Check defaultChecked={initial?.private} label="Cours privé" name="private" />
            <Check defaultChecked={initial?.only_for_students} label="Réservé aux apprenants inscrits" name="only_for_students" />
            <Check defaultChecked={initial?.certificate} label="Certificat de réussite" name="certificate" />
            <Check defaultChecked={initial?.support} label="Support formateur" name="support" />
            <Check defaultChecked={initial?.forum} label="Forum du cours" name="forum" />
            <Check defaultChecked={initial?.downloadable} label="Contenus téléchargeables" name="downloadable" />
            <Check defaultChecked={initial?.waitlist} label="Liste d’attente" name="waitlist" />
          </div>
        </EditorSection>
        <EditorSection icon="gallery" title="Médias">
          <div className="course-authoring__fields">
            <Field className="is-wide" hint="URL HTTPS ou fichier déjà stocké dans /store/ ou /assets/." label="Miniature"><input defaultValue={initial?.thumbnail ?? ""} maxLength={500} name="thumbnail" placeholder="https://…" /></Field>
            <Field className="is-wide" label="Image de couverture"><input defaultValue={initial?.cover_image ?? ""} maxLength={500} name="cover_image" placeholder="https://…" /></Field>
          </div>
        </EditorSection>
      </fieldset>
      <div className="course-authoring__actions bg-white rounded-16 p-16">
        <span className="font-12 text-gray-500">{dirty ? "Modifications non enregistrées" : course ? `Mis à jour ${new Date(course.updated_at).toLocaleString("fr-FR")}` : "Le cours sera créé comme brouillon."}</span>
        <div><button className="btn btn-primary" disabled={locked || Boolean(busy)} type="submit"><Icon name={busy === "save" ? "refresh-2" : "document"} size={18} /><span className="ml-6">{busy === "save" ? "Enregistrement…" : "Enregistrer"}</span></button>{course?.can_submit ? <button className="btn btn-outline-primary ml-8" disabled={Boolean(busy) || dirty} onClick={submit} type="button"><Icon name="send-2" size={18} /><span className="ml-6">{busy === "submit" ? "Soumission…" : "Soumettre"}</span></button> : null}</div>
      </div>
    </form>
  </main>;
}

function EditorSection({ icon, title, children }: { icon: "document" | "calendar-tick" | "card" | "setting" | "gallery"; title: string; children: ReactNode }) { return <section className="course-authoring__section bg-white rounded-16 p-20"><h2><Icon name={icon} size={21} /><span>{title}</span></h2>{children}</section>; }
function Field({ label, hint, className = "", children }: { label: string; hint?: string; className?: string; children: ReactNode }) { return <label className={className}><span>{label}</span>{children}{hint ? <small>{hint}</small> : null}</label>; }
function Check({ label, name, defaultChecked = false }: { label: string; name: string; defaultChecked?: boolean }) { return <label className="course-authoring__check"><input defaultChecked={defaultChecked} name={name} type="checkbox" /><span>{label}</span></label>; }

async function mutate(path: string, method: "POST" | "PATCH", body: object, key: string) {
  const response = await fetch(path, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }, body: JSON.stringify(body) });
  const payload = await response.json() as Envelope;
  if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname } }));
  if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "L’action n’a pas pu être enregistrée.");
  return payload.data;
}

function formInput(data: FormData): CourseAuthoringInput {
  const type = String(data.get("type")) as CourseAuthoringType;
  const startsAt = String(data.get("starts_at") ?? "").trim();
  return { type, title: String(data.get("title") ?? "").trim(), summary: String(data.get("summary") ?? "").trim(), description: String(data.get("description") ?? "").trim(), seo_description: String(data.get("seo_description") ?? "").trim(), category_id: String(data.get("category_id") ?? "").trim(), duration_minutes: integer(data, "duration_minutes", 0) ?? 0, capacity: integer(data, "capacity"), access_days: integer(data, "access_days"), timezone: String(data.get("timezone") ?? "UTC").trim() || "UTC", starts_at: type === "webinar" && startsAt ? new Date(startsAt).toISOString() : null, price_minor: parseMinor(String(data.get("price") ?? "0")), currency: String(data.get("currency") ?? "USD").toUpperCase(), thumbnail: String(data.get("thumbnail") ?? "").trim(), cover_image: String(data.get("cover_image") ?? "").trim(), private: data.has("private"), only_for_students: data.has("only_for_students"), certificate: data.has("certificate"), support: data.has("support"), forum: data.has("forum"), downloadable: data.has("downloadable"), waitlist: data.has("waitlist") };
}
function integer(data: FormData, name: string, fallback: number | null = null) { const value = String(data.get(name) ?? "").trim(); if (!value) return fallback; const parsed = Number(value); if (!Number.isSafeInteger(parsed)) throw new Error("Une valeur numérique est invalide."); return parsed; }
function parseMinor(value: string) { const normalized = value.trim().replace(",", "."); if (!/^\d+(\.\d{1,2})?$/.test(normalized)) throw new Error("Le prix doit contenir au maximum deux décimales."); const [whole, decimal = ""] = normalized.split("."); const minor = Number(whole) * 100 + Number(decimal.padEnd(2, "0")); if (!Number.isSafeInteger(minor)) throw new Error("Le prix est trop élevé."); return minor; }
function formatMinor(value: number) { return `${Math.floor(value / 100)}.${String(value % 100).padStart(2, "0")}`; }
function toLocalDateTime(value?: string | null) { if (!value) return ""; const date = new Date(value); const local = new Date(date.getTime() - date.getTimezoneOffset() * 60_000); return local.toISOString().slice(0, 16); }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function statusLabel(status: CourseAuthoringDraft["status"]) { return { active: "Publié", pending: "En validation", is_draft: "Brouillon", inactive: "À corriger" }[status]; }
function typeLabel(type: CourseAuthoringType) { return { course: "Cours", webinar: "Cours en direct", text_lesson: "Cours texte" }[type]; }
function messageOf(error: unknown) { return error instanceof Error ? error.message : "L’action n’a pas pu être enregistrée."; }
