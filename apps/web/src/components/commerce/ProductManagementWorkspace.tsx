"use client";

import { useRouter } from "next/navigation";
import { useCallback, useMemo, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import { ProductFileManager } from "@/components/commerce/ProductFileManager";

interface Category { public_id: string; title: string; }
interface ManagedProduct {
  public_id: string; slug: string; type: "virtual" | "physical"; title: string; summary?: string; description?: string;
  thumbnail?: string; category?: Category; currency: string; price_minor: number; status: "draft" | "pending" | "active" | "inactive";
  ordering_enabled: boolean; unlimited_inventory: boolean; inventory?: number; inventory_warning?: number;
  delivery_fee_minor?: number; delivery_estimated_days?: number; moderation_note?: string; updated_at: string;
  file_count?: number;
}
interface Page { items: ManagedProduct[]; pagination: { total: number; current_page: number; last_page: number } }
interface MutationEnvelope { success: boolean; data?: { product: ManagedProduct }; error?: { message?: string } }
interface ProductForm { title: string; slug: string; summary: string; description: string; category_id: string; type: "virtual" | "physical"; currency: string; price: string; unlimited_inventory: boolean; inventory: string; inventory_warning: string; delivery_fee: string; delivery_days: string; ordering_enabled: boolean; thumbnail: string; }

const blank: ProductForm = { title: "", slug: "", summary: "", description: "", category_id: "", type: "virtual", currency: "USD", price: "0", unlimited_inventory: true, inventory: "", inventory_warning: "", delivery_fee: "", delivery_days: "", ordering_enabled: true, thumbnail: "" };
const labels = { draft: "Brouillon", pending: "En vérification", active: "Publié", inactive: "À corriger" };

export function ProductManagementWorkspace({ initial, categories }: { initial: Page; categories: Category[] }) {
  const router = useRouter();
  const [items, setItems] = useState(initial.items), [form, setForm] = useState<ProductForm>(blank), [editing, setEditing] = useState<string | null>(null);
  const [open, setOpen] = useState(false), [busy, setBusy] = useState(""), [error, setError] = useState(""), [notice, setNotice] = useState("");
  const [fileProduct, setFileProduct] = useState<ManagedProduct | null>(null);
  const keys = useRef<Record<string, string>>({});
  const counts = useMemo(() => items.reduce<Record<string, number>>((result, item) => ({ ...result, [item.status]: (result[item.status] ?? 0) + 1 }), {}), [items]);
  const selectedFileProductID = fileProduct?.public_id ?? "";
  const updateFileCount = useCallback((count: number) => {
    if (!selectedFileProductID) return;
    setItems((current) => current.map((item) => item.public_id === selectedFileProductID ? { ...item, file_count: count, status: item.status === "active" || item.status === "pending" ? "draft" : item.status } : item));
    setFileProduct((current) => current?.public_id === selectedFileProductID ? { ...current, file_count: count } : current);
  }, [selectedFileProductID]);

  const edit = (item: ManagedProduct) => { setEditing(item.public_id); setOpen(true); setError(""); setNotice(""); setForm({ title: item.title, slug: item.slug, summary: item.summary ?? "", description: item.description ?? "", category_id: item.category?.public_id ?? "", type: item.type, currency: item.currency, price: minorToInput(item.price_minor), unlimited_inventory: item.unlimited_inventory, inventory: item.inventory?.toString() ?? "", inventory_warning: item.inventory_warning?.toString() ?? "", delivery_fee: item.delivery_fee_minor == null ? "" : minorToInput(item.delivery_fee_minor), delivery_days: item.delivery_estimated_days?.toString() ?? "", ordering_enabled: item.ordering_enabled, thumbnail: item.thumbnail ?? "" }); window.scrollTo({ top: 0, behavior: "smooth" }); };
  const reset = () => { setEditing(null); setForm(blank); setOpen(false); setError(""); };
  const change = <K extends keyof ProductForm>(key: K, value: ProductForm[K]) => setForm((current) => ({ ...current, [key]: value }));

  const save = async () => {
    if (busy) return;
    const operation = editing ? `update:${editing}` : "create"; keys.current[operation] ||= crypto.randomUUID(); setBusy(operation); setError(""); setNotice("");
    const payload = { locale: "fr", title: form.title.trim(), slug: form.slug.trim(), summary: form.summary.trim(), description: form.description.trim(), seo_description: form.summary.trim().slice(0, 500), category_id: form.category_id, type: form.type, currency: form.currency, price_minor: moneyToMinor(form.price), unlimited_inventory: form.unlimited_inventory, inventory: form.unlimited_inventory ? undefined : optionalInteger(form.inventory), inventory_warning: optionalInteger(form.inventory_warning), delivery_fee_minor: form.type === "physical" ? optionalMoney(form.delivery_fee) : undefined, delivery_estimated_days: form.type === "physical" ? optionalInteger(form.delivery_days) : undefined, ordering_enabled: form.ordering_enabled, thumbnail: form.thumbnail.trim() };
    try {
      const response = await fetch(editing ? `/api/v3/me/products/${editing}` : "/api/v3/me/products", { method: editing ? "PUT" : "POST", credentials: "same-origin", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(payload) });
      const result = await response.json() as MutationEnvelope; if (!response.ok || !result.success || !result.data?.product) throw new Error(result.error?.message ?? "Le produit n’a pas pu être enregistré.");
      delete keys.current[operation]; const product = result.data.product; setItems((current) => [product, ...current.filter((item) => item.public_id !== product.public_id)]); setNotice("Brouillon enregistré. Soumettez-le lorsque les informations sont prêtes."); setEditing(product.public_id); router.refresh();
    } catch (caught) { setError(caught instanceof Error ? caught.message : "Le produit n’a pas pu être enregistré."); } finally { setBusy(""); }
  };

  const submit = async (item: ManagedProduct) => {
    if (item.type === "virtual" && (item.file_count ?? 0) < 1) { setError("Ajoutez au moins un fichier actif avant de soumettre une ressource numérique."); setFileProduct(item); return; }
    const operation = `submit:${item.public_id}`; if (busy) return; keys.current[operation] ||= crypto.randomUUID(); setBusy(operation); setError(""); setNotice("");
    try { const response = await fetch(`/api/v3/me/products/${item.public_id}/submit`, { method: "POST", credentials: "same-origin", headers: mutationHeaders(keys.current[operation]), body: "{}" }); const result = await response.json() as MutationEnvelope; if (!response.ok || !result.success || !result.data?.product) throw new Error(result.error?.message ?? "La soumission a échoué."); delete keys.current[operation]; setItems((current) => current.map((value) => value.public_id === item.public_id ? result.data!.product : value)); setNotice("Produit envoyé à la modération."); router.refresh(); } catch (caught) { setError(caught instanceof Error ? caught.message : "La soumission a échoué."); } finally { setBusy(""); }
  };

  return <div className="store-manager">
    <header className="store-manager__hero bg-white rounded-24 p-24"><span className="store-manager__hero-icon"><Icon name="shopping-bag" size={27}/></span><div><span className="font-11 text-gray-500 text-uppercase">Boutique professionnelle</span><h1 className="font-24 mb-2">Mes produits</h1><p className="font-12 text-gray-500 mb-0">Créez, corrigez et soumettez vos ressources sans publier avant validation.</p></div><button className="btn btn-primary ml-auto" onClick={() => { reset(); setOpen(true); }} type="button"><Icon name="add-square" size={19}/><span className="ml-6">Nouveau produit</span></button></header>
    <div className="store-manager__stats mt-16">{(["draft","pending","active","inactive"] as const).map((status)=><div className="bg-white rounded-16 p-16" key={status}><span>{labels[status]}</span><strong>{counts[status] ?? 0}</strong></div>)}</div>
    {error?<p className="commerce-cart__error mt-16" role="alert">{error}</p>:null}{notice?<p className="store-manager__notice mt-16" role="status">{notice}</p>:null}
    {open?<section className="bg-white rounded-24 p-24 mt-16"><div className="d-flex justify-content-between align-items-center"><div><span className="font-10 text-primary text-uppercase">Éditeur</span><h2 className="font-20 mt-4 mb-0">{editing?"Modifier le brouillon":"Créer un produit"}</h2></div><button aria-label="Fermer" className="store-manager__icon-button" onClick={reset} type="button"><Icon name="close-circle" size={22}/></button></div><div className="store-manager__form mt-20">
      <label><span>Titre *</span><input maxLength={160} onChange={(event)=>change("title",event.target.value)} value={form.title}/></label><label><span>URL personnalisée</span><input maxLength={190} onChange={(event)=>change("slug",event.target.value)} placeholder="générée depuis le titre" value={form.slug}/></label>
      <label><span>Catégorie</span><select onChange={(event)=>change("category_id",event.target.value)} value={form.category_id}><option value="">Sans catégorie</option>{categories.map((category)=><option key={category.public_id} value={category.public_id}>{category.title}</option>)}</select></label><label><span>Type</span><select onChange={(event)=>change("type",event.target.value as ProductForm["type"])} value={form.type}><option value="virtual">Ressource numérique</option><option value="physical">Produit physique</option></select></label>
      <label><span>Prix</span><input inputMode="decimal" onChange={(event)=>change("price",event.target.value)} value={form.price}/></label><label><span>Devise</span><input maxLength={3} onChange={(event)=>change("currency",event.target.value.toUpperCase())} value={form.currency}/></label>
      <label className="store-manager__wide"><span>Résumé</span><textarea maxLength={1000} onChange={(event)=>change("summary",event.target.value)} rows={3} value={form.summary}/></label><label className="store-manager__wide"><span>Description</span><textarea maxLength={50000} onChange={(event)=>change("description",event.target.value)} rows={7} value={form.description}/></label>
      <label className="store-manager__wide"><span>Image (chemin interne ou URL HTTPS)</span><input maxLength={500} onChange={(event)=>change("thumbnail",event.target.value)} placeholder="/assets/admin/img/products/..." value={form.thumbnail}/></label>
      <label className="store-manager__check"><input checked={form.unlimited_inventory} onChange={(event)=>change("unlimited_inventory",event.target.checked)} type="checkbox"/><span>Stock illimité</span></label>{!form.unlimited_inventory?<><label><span>Stock disponible</span><input inputMode="numeric" onChange={(event)=>change("inventory",event.target.value)} value={form.inventory}/></label><label><span>Alerte de stock</span><input inputMode="numeric" onChange={(event)=>change("inventory_warning",event.target.value)} value={form.inventory_warning}/></label></>:null}
      {form.type==="physical"?<><label><span>Frais de livraison</span><input inputMode="decimal" onChange={(event)=>change("delivery_fee",event.target.value)} value={form.delivery_fee}/></label><label><span>Délai estimé (jours)</span><input inputMode="numeric" onChange={(event)=>change("delivery_days",event.target.value)} value={form.delivery_days}/></label></>:null}<label className="store-manager__check"><input checked={form.ordering_enabled} onChange={(event)=>change("ordering_enabled",event.target.checked)} type="checkbox"/><span>Autoriser la commande après publication</span></label>
    </div><div className="d-flex justify-content-end mt-20"><button className="btn btn-primary" disabled={Boolean(busy)||form.title.trim().length<3} onClick={()=>void save()} type="button"><Icon name={busy.startsWith(editing?"update":"create")?"refresh-2":"tick-circle"} size={19}/><span className="ml-6">{busy?"Enregistrement…":"Enregistrer le brouillon"}</span></button></div></section>:null}
    {fileProduct ? <ProductFileManager key={fileProduct.public_id} onClose={() => setFileProduct(null)} onCountChange={updateFileCount} productID={fileProduct.public_id} productTitle={fileProduct.title}/> : null}
    <section className="store-manager__list mt-16">{items.length?items.map((item)=><article className="bg-white rounded-16 p-18" key={item.public_id}><div className="store-manager__product-icon"><Icon name={item.type==="virtual"?"document-download":"shopping-bag"} size={25}/></div><div className="store-manager__product-body"><div className="d-flex flex-wrap align-items-center gap-8"><h2>{item.title}</h2><span className={`store-manager__status is-${item.status}`}>{labels[item.status]}</span></div><p>{item.summary||"Aucun résumé."}</p><small>{new Intl.NumberFormat("fr-FR",{style:"currency",currency:item.currency}).format(item.price_minor/100)} · {item.type==="virtual"?`Numérique · ${item.file_count ?? 0} fichier(s)`:"Physique"}</small>{item.moderation_note?<div className="store-manager__feedback"><Icon name="message-question" size={17}/><span>{item.moderation_note}</span></div>:null}</div><div className="store-manager__actions">{item.type==="virtual"?<button aria-label={`Gérer les fichiers de ${item.title}`} onClick={()=>setFileProduct(item)} title="Gérer les fichiers" type="button"><Icon name="document-download" size={20}/></button>:null}<button aria-label={`Modifier ${item.title}`} onClick={()=>edit(item)} title="Modifier" type="button"><Icon name="edit-2" size={20}/></button>{item.status==="draft"||item.status==="inactive"?<button aria-label={`Soumettre ${item.title}`} disabled={Boolean(busy)||item.type==="virtual"&&(item.file_count??0)<1} onClick={()=>void submit(item)} title={item.type==="virtual"&&(item.file_count??0)<1?"Ajoutez d’abord un fichier actif":"Soumettre à la modération"} type="button"><Icon name={busy===`submit:${item.public_id}`?"refresh-2":"send-2"} size={20}/></button>:null}</div></article>):<div className="bg-white rounded-24 p-40 text-center"><Icon name="shopping-bag" size={42}/><h2 className="font-20 mt-12">Aucun produit</h2><p className="text-gray-500 font-12">Créez votre première ressource depuis ce tableau de bord.</p></div>}</section>
  </div>;
}

function mutationHeaders(key:string){return{"Content-Type":"application/json","X-CSRF-Token":csrfToken(),"Idempotency-Key":key}}
function csrfToken(){const raw=document.cookie.split(";").map((value)=>value.trim()).find((value)=>value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=")??"";try{return decodeURIComponent(raw)}catch{return raw}}
function moneyToMinor(value:string){const normalized=value.replace(",",".");const amount=Number(normalized);return Number.isFinite(amount)?Math.round(amount*100):-1}
function optionalMoney(value:string){return value.trim()===""?undefined:moneyToMinor(value)}
function optionalInteger(value:string){if(value.trim()==="")return undefined;const result=Number(value);return Number.isSafeInteger(result)?result:-1}
function minorToInput(value:number){return (value/100).toFixed(2)}
