"use client";

import { useEffect, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface ProductFile {
  public_id: string;
  product_public_id: string;
  title: string;
  description?: string;
  file_kind: FileKind;
  original_name: string;
  mime_type: string;
  size_bytes: number;
  online_viewer: boolean;
  scan_status: "pending" | "ready" | "rejected";
  status: "active" | "inactive";
  display_order: number;
  download_path?: string;
}

type FileKind = "pdf" | "powerpoint" | "sound" | "video" | "image" | "archive" | "document" | "project";
interface Envelope<T> { success: boolean; data?: T; error?: { message?: string }; }

const kinds: Array<{ value: FileKind; label: string }> = [
  { value: "pdf", label: "PDF" }, { value: "powerpoint", label: "Présentation" },
  { value: "sound", label: "Audio" }, { value: "video", label: "Vidéo" },
  { value: "image", label: "Image" }, { value: "archive", label: "Archive" },
  { value: "document", label: "Document" }, { value: "project", label: "Projet source" },
];

export function ProductFileManager({ productID, productTitle, onClose, onCountChange }: { productID: string; productTitle: string; onClose: () => void; onCountChange: (count: number) => void }) {
  const [files, setFiles] = useState<ProductFile[]>([]), [selected, setSelected] = useState<File | null>(null);
  const [title, setTitle] = useState(""), [description, setDescription] = useState(""), [kind, setKind] = useState<FileKind>("pdf"), [onlineViewer, setOnlineViewer] = useState(false);
  const [loading, setLoading] = useState(true), [busy, setBusy] = useState(""), [error, setError] = useState(""), [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({}), input = useRef<HTMLInputElement>(null);

  useEffect(() => {
    const controller = new AbortController();
    void fetch(`/api/v3/me/products/${productID}/files`, { credentials: "same-origin", cache: "no-store", signal: controller.signal })
      .then(async (response) => { const payload = await response.json() as Envelope<ProductFile[]>; if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Les fichiers n’ont pas pu être chargés."); return payload.data ?? []; })
      .then((items) => { setFiles(items); onCountChange(activeCount(items)); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(caught instanceof Error ? caught.message : "Les fichiers n’ont pas pu être chargés."); })
      .finally(() => setLoading(false));
    return () => controller.abort();
  }, [onCountChange, productID]);

  const upload = async () => {
    if (!selected || title.trim() === "" || busy) return;
    const operation = `upload:${productID}`; keys.current[operation] ||= crypto.randomUUID();
    setBusy(operation); setError(""); setNotice("");
    const form = new FormData(); form.set("locale", "fr"); form.set("title", title.trim()); form.set("description", description.trim()); form.set("file_kind", kind); form.set("online_viewer", onlineViewer ? "true" : "false"); form.set("status", "active"); form.set("file", selected);
    try {
      const response = await fetch(`/api/v3/me/products/${productID}/files`, { method: "POST", credentials: "same-origin", headers: mutationHeaders(keys.current[operation]), body: form });
      const payload = await response.json() as Envelope<{ file: ProductFile }>;
      if (!response.ok || !payload.success || !payload.data?.file) throw new Error(payload.error?.message ?? "Le fichier n’a pas pu être ajouté.");
      delete keys.current[operation];
      const next = [...files.filter((item) => item.public_id !== payload.data!.file.public_id), payload.data.file].sort((a, b) => a.display_order - b.display_order);
      setFiles(next); onCountChange(activeCount(next)); setSelected(null); setTitle(""); setDescription(""); setOnlineViewer(false); if (input.current) input.current.value = ""; setNotice("Fichier privé ajouté. Le produit peut maintenant être soumis.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le fichier n’a pas pu être ajouté."); } finally { setBusy(""); }
  };

  const toggle = async (file: ProductFile) => {
    if (busy) return;
    const operation = `toggle:${file.public_id}:${file.status}`; keys.current[operation] ||= crypto.randomUUID(); setBusy(operation); setError(""); setNotice("");
    const body = { locale: "fr", title: file.title, description: file.description ?? "", file_kind: file.file_kind, online_viewer: file.online_viewer, status: file.status === "active" ? "inactive" : "active", display_order: file.display_order };
    try {
      const response = await fetch(`/api/v3/me/products/${productID}/files/${file.public_id}`, { method: "PATCH", credentials: "same-origin", headers: { ...mutationHeaders(keys.current[operation]), "Content-Type": "application/json" }, body: JSON.stringify(body) });
      const payload = await response.json() as Envelope<{ file: ProductFile }>;
      if (!response.ok || !payload.success || !payload.data?.file) throw new Error(payload.error?.message ?? "Le statut n’a pas pu être modifié.");
      delete keys.current[operation]; const next = files.map((item) => item.public_id === file.public_id ? payload.data!.file : item); setFiles(next); onCountChange(activeCount(next)); setNotice("Statut du fichier mis à jour. Le produit repasse en brouillon pour contrôle.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le statut n’a pas pu être modifié."); } finally { setBusy(""); }
  };

  const remove = async (file: ProductFile) => {
    if (busy || !window.confirm(`Supprimer « ${file.title} » ?`)) return;
    const operation = `delete:${file.public_id}`; keys.current[operation] ||= crypto.randomUUID(); setBusy(operation); setError(""); setNotice("");
    try {
      const response = await fetch(`/api/v3/me/products/${productID}/files/${file.public_id}`, { method: "DELETE", credentials: "same-origin", headers: { ...mutationHeaders(keys.current[operation]), "Content-Type": "application/json" }, body: "{}" });
      const payload = await response.json() as Envelope<{ deleted: boolean }>;
      if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "Le fichier n’a pas pu être supprimé.");
      delete keys.current[operation]; const next = files.filter((item) => item.public_id !== file.public_id); setFiles(next); onCountChange(activeCount(next)); setNotice("Fichier supprimé. Le produit repasse en brouillon.");
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le fichier n’a pas pu être supprimé."); } finally { setBusy(""); }
  };

  return <section className="store-files bg-white rounded-24 p-24 mt-16">
    <header className="d-flex align-items-start justify-content-between gap-12"><div><span className="font-10 text-primary text-uppercase">Livraison numérique sécurisée</span><h2 className="font-20 mt-4 mb-2">Fichiers de {productTitle}</h2><p className="font-12 text-gray-500 mb-0">Stockage privé, contrôle du type réel et téléchargement réservé au propriétaire ou aux acheteurs autorisés.</p></div><button aria-label="Fermer les fichiers" className="store-manager__icon-button" onClick={onClose} type="button"><Icon name="close-circle" size={22}/></button></header>
    {error ? <p className="commerce-cart__error mt-16" role="alert">{error}</p> : null}{notice ? <p className="store-manager__notice mt-16" role="status">{notice}</p> : null}
    <div className="store-files__upload mt-20"><label><span>Titre *</span><input maxLength={255} onChange={(event) => { setTitle(event.target.value); delete keys.current[`upload:${productID}`]; }} value={title}/></label><label><span>Type</span><select onChange={(event) => { setKind(event.target.value as FileKind); delete keys.current[`upload:${productID}`]; }} value={kind}>{kinds.map((item) => <option key={item.value} value={item.value}>{item.label}</option>)}</select></label><label className="store-files__wide"><span>Description</span><textarea maxLength={5000} onChange={(event) => { setDescription(event.target.value); delete keys.current[`upload:${productID}`]; }} rows={3} value={description}/></label><label className="store-files__wide"><span>Fichier privé · 100 Mo maximum</span><input accept=".pdf,.ppt,.pptx,.mp3,.wav,.ogg,.aac,.mp4,.mov,.webm,.jpg,.jpeg,.png,.gif,.webp,.zip,.rar,.7z,.tar,.gz,.txt,.csv,.doc,.docx,.xls,.xlsx,.json" onChange={(event) => { setSelected(event.target.files?.[0] ?? null); delete keys.current[`upload:${productID}`]; }} ref={input} type="file"/></label><label className="store-manager__check"><input checked={onlineViewer} onChange={(event) => setOnlineViewer(event.target.checked)} type="checkbox"/><span>Autoriser la lecture en ligne</span></label><button className="btn btn-primary" disabled={!selected || title.trim() === "" || Boolean(busy)} onClick={() => void upload()} type="button"><Icon name={busy.startsWith("upload:") ? "refresh-2" : "document-download"} size={19}/><span className="ml-6">{busy.startsWith("upload:") ? "Envoi…" : "Ajouter le fichier"}</span></button></div>
    <div className="store-files__list mt-20">{loading ? <div className="font-12 text-gray-500">Chargement…</div> : files.length ? files.map((file) => <article className="rounded-16" key={file.public_id}><span className="store-files__icon"><Icon name="document" size={22}/></span><div className="min-width-0"><strong className="d-block text-ellipsis">{file.title}</strong><small className="text-gray-500">{file.original_name} · {formatBytes(file.size_bytes)} · {file.status === "active" ? "Actif" : "Inactif"}</small></div><div className="store-manager__actions">{file.download_path ? <a aria-label={`Télécharger ${file.title}`} data-no-shell href={file.download_path} title="Télécharger"><Icon name="document-download" size={19}/></a> : null}<button aria-label={file.status === "active" ? `Désactiver ${file.title}` : `Activer ${file.title}`} disabled={Boolean(busy)} onClick={() => void toggle(file)} title={file.status === "active" ? "Désactiver" : "Activer"} type="button"><Icon name={file.status === "active" ? "eye-slash" : "eye"} size={19}/></button><button aria-label={`Supprimer ${file.title}`} disabled={Boolean(busy)} onClick={() => void remove(file)} title="Supprimer" type="button"><Icon name="trash" size={19}/></button></div></article>) : <div className="rounded-16 p-20 text-center bg-gray-100"><Icon name="document-download" size={32}/><p className="font-12 text-gray-500 mt-8 mb-0">Aucun fichier. Une ressource numérique ne peut pas être soumise sans fichier actif.</p></div>}</div>
  </section>;
}

function activeCount(files: ProductFile[]) { return files.filter((file) => file.status === "active" && file.scan_status === "ready").length; }
function mutationHeaders(key: string) { return { "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function formatBytes(value: number) { if (value < 1024) return `${value} o`; if (value < 1024 * 1024) return `${(value / 1024).toFixed(1)} Ko`; return `${(value / (1024 * 1024)).toFixed(1)} Mo`; }
