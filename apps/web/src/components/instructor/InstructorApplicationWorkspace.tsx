"use client";

import Link from "next/link";
import { FormEvent, useMemo, useRef, useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { InstructorApplication, InstructorApplicationEnvelope, InstructorApplicationMutation, InstructorApplicationWorkspaceData, InstructorDocumentPurpose, InstructorRequestedRole } from "@/lib/instructor-application-types";

const steps = [
  { icon: "teacher" as IconName, label: "Profil" },
  { icon: "category-2" as IconName, label: "Expertise" },
  { icon: "document-upload" as IconName, label: "Documents" },
  { icon: "shield-tick" as IconName, label: "Vérification" },
];

export function InstructorApplicationWorkspace({ initial }: { initial: InstructorApplicationWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [step, setStep] = useState(0);
  const [role, setRole] = useState<InstructorRequestedRole>(initial.application?.requested_role ?? "teacher");
  const [description, setDescription] = useState(initial.application?.description ?? "");
  const [categories, setCategories] = useState<string[]>(initial.application?.category_ids ?? []);
  const [busy, setBusy] = useState("");
  const [notice, setNotice] = useState("");
  const [error, setError] = useState("");
  const draftKey = useRef(crypto.randomUUID());
  const uploadKeys = useRef<Record<InstructorDocumentPurpose, string>>({ identity_scan: crypto.randomUUID(), certificate: crypto.randomUUID() });
  const deleteKeys = useRef<Record<string, string>>({});
  const submitKey = useRef(crypto.randomUUID());
  const application = workspace.application;
  const locked = application ? ["pending", "pending_pay_package", "accepted", "withdrawn"].includes(application.status) : false;
  const identityFile = application?.files.find((file) => file.purpose === "identity_scan");
  const certificateFile = application?.files.find((file) => file.purpose === "certificate");
  const selectedCategories = useMemo(() => workspace.categories.filter((item) => categories.includes(item.public_id)), [categories, workspace.categories]);

  if (locked && application) return <ApplicationStatus application={application} packagesEnabled={workspace.packages_enabled}/>;

  const changeStep = (next: number) => {
    setError(""); setNotice("");
    if (next > 0 && !role) { setError("Choisissez le type de compte professionnel."); return; }
    if (next > 2 && (!identityFile || categories.length === 0)) { setError("Ajoutez au moins un domaine et une pièce d’identité avant la vérification."); return; }
    setStep(Math.max(0, Math.min(3, next)));
  };

  const saveDraft = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (busy || categories.length === 0) { if (!categories.length) setError("Sélectionnez au moins un domaine d’expertise."); return; }
    setBusy("draft"); setError(""); setNotice("");
    try {
      const result = await mutateJSON("/api/v3/me/instructor-application", "PUT", { requested_role: role, description, category_ids: categories }, draftKey.current);
      draftKey.current = crypto.randomUUID();
      updateApplication(result.application);
      setNotice(result.reused ? "Ce brouillon était déjà enregistré." : "Votre brouillon est enregistré en toute sécurité.");
      setStep(2);
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  const upload = async (purpose: InstructorDocumentPurpose, file: File | null) => {
    if (!file || busy) return;
    const operation = `upload:${purpose}`;
    setBusy(operation); setError(""); setNotice("");
    try {
      const data = new FormData(); data.set("purpose", purpose); data.set("file", file);
      const result = await mutateForm("/api/v3/me/instructor-application/files", data, uploadKeys.current[purpose]);
      uploadKeys.current[purpose] = crypto.randomUUID();
      updateApplication(result.application);
      setNotice(purpose === "identity_scan" ? "La pièce d’identité privée est enregistrée." : "Le justificatif de compétence est enregistré.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  const removeFile = async (fileID: string) => {
    if (busy || !confirm("Retirer ce document de la candidature ?")) return;
    deleteKeys.current[fileID] ??= crypto.randomUUID();
    setBusy(`delete:${fileID}`); setError(""); setNotice("");
    try {
      const result = await mutateJSON(`/api/v3/me/instructor-application/files/${encodeURIComponent(fileID)}`, "DELETE", undefined, deleteKeys.current[fileID]);
      delete deleteKeys.current[fileID]; updateApplication(result.application); setNotice("Le document a été retiré.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  const submit = async () => {
    if (busy || !confirm("Soumettre cette candidature ? Elle sera verrouillée pendant la vérification.")) return;
    setBusy("submit"); setError(""); setNotice("");
    try {
      const result = await mutateJSON("/api/v3/me/instructor-application/submit", "POST", {}, submitKey.current);
      submitKey.current = crypto.randomUUID(); updateApplication(result.application); setNotice("Votre candidature a été transmise à la modération.");
    } catch (caught) { setError(errorMessage(caught)); }
    finally { setBusy(""); }
  };

  function updateApplication(next: InstructorApplication) { setWorkspace((current) => ({ ...current, application: next })); }

  return <main className="instructor-application">
    <header className="instructor-application__hero bg-white rounded-24 p-24">
      <span><Icon name="teacher" size={29}/></span>
      <div><small>ÉVOLUTION PROFESSIONNELLE</small><h1>Devenir formateur ou organisation</h1><p>Présentez votre expertise et transmettez des documents privés pour vérification.</p></div>
      <span className="instructor-application__secure"><Icon name="shield-security" size={18}/>Dossier protégé</span>
    </header>

    {application && ["changes_requested", "rejected"].includes(application.status) ? <div className="instructor-application__review mt-14" role="status"><Icon name="message-question" size={19}/><div><strong>{application.status === "rejected" ? "Candidature à corriger" : "Informations complémentaires demandées"}</strong><p>{application.review_note || "Vous pouvez modifier le dossier et le soumettre à nouveau."}</p></div></div> : null}

    <nav aria-label="Étapes de la candidature" className="instructor-application__steps mt-16">
      {steps.map((item, index) => <button aria-current={step === index ? "step" : undefined} className={step === index ? "is-active" : index < step ? "is-complete" : ""} key={item.label} onClick={() => changeStep(index)} type="button"><span><Icon name={index < step ? "tick-circle" : item.icon} size={19}/></span><small>Étape {index + 1}</small><strong>{item.label}</strong></button>)}
    </nav>

    {notice ? <p className="instructor-application__feedback is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    {error ? <p className="instructor-application__feedback is-danger mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}

    {step === 0 ? <section className="instructor-application__panel bg-white rounded-24 p-24 mt-16"><SectionTitle icon="profile-circle" title="Quel espace souhaitez-vous créer ?" text="Ce choix adapte le dossier et les outils disponibles après validation."/><div className="instructor-application__roles mt-18"><RoleCard active={role === "teacher"} icon="teacher" label="Formateur" text="Publier des cours, proposer des rendez-vous et accompagner des apprenants." onClick={() => setRole("teacher")}/><RoleCard active={role === "organization"} icon="building-4" label="Organisation" text="Gérer une équipe de formateurs, des programmes et une présence institutionnelle." onClick={() => setRole("organization")}/></div><div className="instructor-application__actions mt-20"><span/><button className="btn btn-primary" onClick={() => changeStep(1)} type="button">Continuer<Icon name="arrow-right" size={18}/></button></div></section> : null}

    {step === 1 ? <form className="instructor-application__panel bg-white rounded-24 p-24 mt-16" onSubmit={saveDraft}><SectionTitle icon="category-2" title="Domaines d’expertise" text="Choisissez les sujets que vous êtes réellement en mesure d’enseigner ou d’organiser."/><div className="instructor-application__categories mt-18">{workspace.categories.map((item) => <label className={categories.includes(item.public_id) ? "is-selected" : ""} key={item.public_id}><input checked={categories.includes(item.public_id)} onChange={(event) => setCategories((current) => event.target.checked ? [...current, item.public_id] : current.filter((value) => value !== item.public_id))} type="checkbox"/><Icon name="book-1" size={18}/><span>{item.title}</span></label>)}</div><label className="instructor-application__description mt-18"><span>Présentation professionnelle <small>facultative</small></span><textarea maxLength={4000} onChange={(event) => setDescription(event.target.value)} placeholder="Décrivez votre expérience, votre méthode et les publics que vous accompagnez…" value={description}/><small>{description.length} / 4 000</small></label><div className="instructor-application__actions mt-20"><button className="btn btn-outline-primary" onClick={() => changeStep(0)} type="button"><Icon name="arrow-left" size={18}/>Retour</button><button className="btn btn-primary" disabled={busy === "draft"} type="submit"><Icon name={busy === "draft" ? "refresh-2" : "document"} size={18}/>{busy === "draft" ? "Enregistrement…" : "Enregistrer et continuer"}</button></div></form> : null}

    {step === 2 ? <section className="instructor-application__panel bg-white rounded-24 p-24 mt-16"><SectionTitle icon="document-upload" title="Documents de vérification" text={`PDF, JPG ou PNG · ${formatBytes(workspace.file_policy.maximum_bytes)} maximum par document.`}/><div className="instructor-application__privacy mt-16"><Icon name="shield-tick" size={20}/><div><strong>Stockage privé</strong><p>Ces fichiers ne seront jamais affichés dans votre profil public. Les coordonnées de paiement seront demandées séparément après validation.</p></div></div><div className="instructor-application__documents mt-16"><DocumentField busy={busy} file={identityFile} icon="profile-circle" label="Pièce d’identité" onRemove={removeFile} onUpload={(file) => upload("identity_scan", file)} required/><DocumentField busy={busy} file={certificateFile} icon="award" label="Certificat ou justificatif" onRemove={removeFile} onUpload={(file) => upload("certificate", file)}/></div><div className="instructor-application__actions mt-20"><button className="btn btn-outline-primary" onClick={() => changeStep(1)} type="button"><Icon name="arrow-left" size={18}/>Retour</button><button className="btn btn-primary" disabled={!identityFile} onClick={() => changeStep(3)} type="button">Vérifier le dossier<Icon name="arrow-right" size={18}/></button></div></section> : null}

    {step === 3 ? <section className="instructor-application__panel bg-white rounded-24 p-24 mt-16"><SectionTitle icon="shield-tick" title="Vérifiez avant l’envoi" text="La soumission verrouille temporairement les modifications pendant le contrôle documentaire."/><div className="instructor-application__summary mt-18"><SummaryRow icon={role === "teacher" ? "teacher" : "building-4"} label="Type de compte" value={role === "teacher" ? "Formateur" : "Organisation"}/><SummaryRow icon="category-2" label="Domaines" value={selectedCategories.map((item) => item.title).join(", ")}/><SummaryRow icon="document" label="Pièce d’identité" value={identityFile?.original_name ?? "Manquante"}/><SummaryRow icon="award" label="Justificatif" value={certificateFile?.original_name ?? "Non fourni"}/></div>{workspace.packages_enabled ? <Link className="instructor-application__packages mt-16" href="/become-instructor/packages"><Icon name="card" size={20}/><span><strong>Consulter les forfaits disponibles</strong><small>Les offres actives sont adaptées au rôle sélectionné.</small></span><Icon name="arrow-right" size={18}/></Link> : <div className="instructor-application__no-package mt-16"><Icon name="tick-circle" size={19}/><span><strong>Aucun forfait obligatoire</strong><small>La source actuelle ne contient aucune offre d’inscription active.</small></span></div>}<div className="instructor-application__actions mt-20"><button className="btn btn-outline-primary" onClick={() => changeStep(2)} type="button"><Icon name="arrow-left" size={18}/>Retour</button><button className="btn btn-primary" disabled={busy === "submit"} onClick={() => void submit()} type="button"><Icon name={busy === "submit" ? "refresh-2" : "send-2"} size={18}/>{busy === "submit" ? "Transmission…" : "Soumettre la candidature"}</button></div></section> : null}
  </main>;
}

function SectionTitle({ icon, title, text }: { icon: IconName; title: string; text: string }) { return <div className="instructor-application__title"><span><Icon name={icon} size={21}/></span><div><h2>{title}</h2><p>{text}</p></div></div>; }
function RoleCard({ active, icon, label, text, onClick }: { active: boolean; icon: IconName; label: string; text: string; onClick: () => void }) { return <button aria-pressed={active} className={active ? "is-selected" : ""} onClick={onClick} type="button"><span><Icon name={icon} size={27}/></span><div><strong>{label}</strong><p>{text}</p></div><Icon name={active ? "tick-circle" : "arrow-right"} size={20}/></button>; }
function DocumentField({ busy, file, icon, label, required = false, onUpload, onRemove }: { busy: string; file?: InstructorApplication["files"][number]; icon: IconName; label: string; required?: boolean; onUpload: (file: File | null) => void; onRemove: (fileID: string) => void }) { return <article className={file ? "is-complete" : ""}><span><Icon name={icon} size={23}/></span><div><strong>{label}{required ? <b>Obligatoire</b> : <b>Facultatif</b>}</strong>{file ? <><p>{file.original_name}</p><small>{formatBytes(file.size_bytes)} · {file.scan_status === "pending" ? "Analyse en cours" : "Contrôlé"}</small></> : <><p>Aucun document sélectionné</p><small>Le contenu réel du fichier sera vérifié.</small></>}</div>{file ? <button aria-label={`Retirer ${label}`} disabled={Boolean(busy)} onClick={() => void onRemove(file.public_id)} title="Retirer" type="button"><Icon name={busy === `delete:${file.public_id}` ? "refresh-2" : "trash"} size={19}/></button> : <label className="btn btn-outline-primary"><Icon name={busy === `upload:${required ? "identity_scan" : "certificate"}` ? "refresh-2" : "document-upload"} size={18}/><span>{busy.startsWith("upload:") ? "Envoi…" : "Choisir"}</span><input accept=".pdf,.jpg,.jpeg,.png" disabled={Boolean(busy)} onChange={(event) => { onUpload(event.target.files?.[0] ?? null); event.currentTarget.value = ""; }} type="file"/></label>}</article>; }
function SummaryRow({ icon, label, value }: { icon: IconName; label: string; value: string }) { return <article><Icon name={icon} size={21}/><div><small>{label}</small><strong>{value}</strong></div></article>; }
function ApplicationStatus({ application, packagesEnabled }: { application: InstructorApplication; packagesEnabled: boolean }) { const accepted = application.status === "accepted"; return <main className="instructor-application"><section className={`instructor-application__status bg-white rounded-24 p-32 ${accepted ? "is-accepted" : ""}`}><span><Icon name={accepted ? "award" : application.status === "pending_pay_package" ? "card" : "clock-1"} size={42}/></span><small>CANDIDATURE {accepted ? "VALIDÉE" : "EN COURS"}</small><h1>{accepted ? "Votre espace professionnel est validé" : application.status === "pending_pay_package" ? "Une étape de forfait reste à finaliser" : "Votre dossier est en vérification"}</h1><p>{accepted ? "Vous pouvez maintenant accéder aux outils réservés à votre nouveau rôle." : "Les documents sont verrouillés pendant le contrôle. Vous recevrez une notification dès qu’une décision sera enregistrée."}</p>{packagesEnabled && application.status === "pending_pay_package" ? <Link className="btn btn-primary" href="/become-instructor/packages"><Icon name="card" size={18}/>Voir les forfaits</Link> : null}<dl><div><dt>Rôle demandé</dt><dd>{application.requested_role === "teacher" ? "Formateur" : "Organisation"}</dd></div><div><dt>Documents</dt><dd>{application.files.length}</dd></div><div><dt>Soumise le</dt><dd>{application.submitted_at ? new Intl.DateTimeFormat("fr-FR", { dateStyle: "long", timeStyle: "short" }).format(new Date(application.submitted_at)) : "—"}</dd></div></dl></section></main>; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
async function mutateJSON(url: string, method: "PUT" | "POST" | "DELETE", body: unknown, key: string) { const response = await fetch(url, { method, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...(body === undefined ? {} : { "Content-Type": "application/json" }), "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }, body: body === undefined ? undefined : JSON.stringify(body) }); return mutationPayload(response); }
async function mutateForm(url: string, body: FormData, key: string) { const response = await fetch(url, { method: "POST", credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }, body }); return mutationPayload(response); }
async function mutationPayload(response: Response) { const payload = await response.json() as InstructorApplicationEnvelope<InstructorApplicationMutation>; if (response.status === 401) window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: location.pathname } })); if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "La candidature n’a pas pu être enregistrée."); return payload.data; }
function formatBytes(bytes: number) { return bytes >= 1024 * 1024 ? `${new Intl.NumberFormat("fr-FR", { maximumFractionDigits: 1 }).format(bytes / 1024 / 1024)} Mo` : `${Math.ceil(bytes / 1024)} Ko`; }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "La candidature n’a pas pu être enregistrée."; }
