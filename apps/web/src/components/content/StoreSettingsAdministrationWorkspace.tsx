"use client";

import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type {
  AdminStoreFeaturedProduct,
  AdminStoreSettings,
  StoreSettingsAdministrationPage,
} from "@/lib/store-settings-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }

interface Draft {
  storefrontEnabled: boolean;
  virtualCommission: string;
  physicalCommission: string;
  tax: string;
  allowVirtual: boolean;
  allowPhysical: boolean;
  trackingURL: string;
  showAddress: boolean;
  addressOptional: boolean;
  reviewsEnabled: boolean;
}

export function StoreSettingsAdministrationWorkspace({ initial }: { initial: StoreSettingsAdministrationPage }) {
  const [settings, setSettings] = useState(initial.settings);
  const [draft, setDraft] = useState<Draft>(() => fromSettings(initial.settings));
  const [featured, setFeatured] = useState(initial.featured);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  const clear = () => { setError(""); setNotice(""); };

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy) return;
    const body = toBody(draft, settings.version);
    if (!body) {
      setError("Vérifiez les taux entre 0 et 100 %, l’URL de suivi en http ou https, et au moins un type de produit autorisé.");
      return;
    }
    const operation = `settings:${settings.version}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ settings: AdminStoreSettings }>("/api/v3/admin/store-settings", {
        method: "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(body),
      });
      delete keys.current[operation];
      setSettings(result.settings);
      setDraft(fromSettings(result.settings));
      setNotice("Les réglages sont enregistrés.");
    } catch (caught) {
      setError(messageOf(caught, "Les réglages n’ont pas été enregistrés."));
    } finally { setBusy(""); }
  };

  // La sélection est posée entière : c'est son ordre qui compte.
  const poseFeatured = async (ids: string[]) => {
    if (busy) return;
    const operation = `featured:${ids.join(",")}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const result = await request<{ featured_products: AdminStoreFeaturedProduct[] }>("/api/v3/admin/store-settings/featured-products", {
        method: "PUT", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ product_ids: ids }),
      });
      delete keys.current[operation];
      setFeatured(result.featured_products);
      setNotice("L’étagère des produits mis en avant est enregistrée.");
    } catch (caught) {
      setError(messageOf(caught, "L’étagère n’a pas été enregistrée."));
    } finally { setBusy(""); }
  };

  const add = (id: string) => {
    if (featured.some((item) => item.public_id === id)) return;
    void poseFeatured([...featured.map((item) => item.public_id), id]);
  };
  const remove = (id: string) => void poseFeatured(featured.filter((item) => item.public_id !== id).map((item) => item.public_id));
  const move = (index: number, direction: -1 | 1) => {
    const next = index + direction;
    if (next < 0 || next >= featured.length) return;
    const ids = featured.map((item) => item.public_id);
    [ids[index], ids[next]] = [ids[next], ids[index]];
    void poseFeatured(ids);
  };

  const available = initial.options.filter((option) => !featured.some((item) => item.public_id === option.public_id));

  return <div className="role-admin store-settings-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24">
      <span><Icon name="setting" size={28}/></span>
      <div>
        <small>RÉGLAGES DE LA BOUTIQUE</small>
        <h1>Réglages</h1>
        <p>Dix réglages typés, version {settings.version}. Les taux sont en points de base : 1 500 vaut 15 %, et 550 vaut 5,5 %.</p>
      </div>
    </header>

    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}

    <form className="store-settings-admin__editor bg-white rounded-20 p-20 mt-16" onSubmit={save}>
      <div className="store-settings-admin__fields">
        <label className="store-settings-admin__switch"><input checked={draft.storefrontEnabled} onChange={(event) => setDraft({ ...draft, storefrontEnabled: event.target.checked })} type="checkbox"/><span>Boutique ouverte</span></label>
        <label className="store-settings-admin__switch"><input checked={draft.allowVirtual} onChange={(event) => setDraft({ ...draft, allowVirtual: event.target.checked })} type="checkbox"/><span>Produits virtuels autorisés</span></label>
        <label className="store-settings-admin__switch"><input checked={draft.allowPhysical} onChange={(event) => setDraft({ ...draft, allowPhysical: event.target.checked })} type="checkbox"/><span>Produits physiques autorisés</span></label>
        <label className="store-settings-admin__switch"><input checked={draft.reviewsEnabled} onChange={(event) => setDraft({ ...draft, reviewsEnabled: event.target.checked })} type="checkbox"/><span>Avis activés</span></label>
        <label><span>Commission virtuelle (points de base)</span><input max={10000} min={0} onChange={(event) => setDraft({ ...draft, virtualCommission: event.target.value })} step={1} type="number" value={draft.virtualCommission}/><small>{percent(draft.virtualCommission)}</small></label>
        <label><span>Commission physique (points de base)</span><input max={10000} min={0} onChange={(event) => setDraft({ ...draft, physicalCommission: event.target.value })} step={1} type="number" value={draft.physicalCommission}/><small>{percent(draft.physicalCommission)}</small></label>
        <label><span>Taxe boutique (points de base)</span><input max={10000} min={0} onChange={(event) => setDraft({ ...draft, tax: event.target.value })} step={1} type="number" value={draft.tax}/><small>{percent(draft.tax)}</small></label>
        <label className="is-wide"><span>URL de suivi des colis (http ou https)</span><input onChange={(event) => setDraft({ ...draft, trackingURL: event.target.value })} placeholder="https://suivi.exemple.fr/colis" type="url" value={draft.trackingURL}/></label>
        <label className="store-settings-admin__switch"><input checked={draft.showAddress} onChange={(event) => setDraft({ ...draft, showAddress: event.target.checked, addressOptional: event.target.checked ? draft.addressOptional : false })} type="checkbox"/><span>Adresse demandée au panier</span></label>
        <label className="store-settings-admin__switch"><input checked={draft.addressOptional} disabled={!draft.showAddress} onChange={(event) => setDraft({ ...draft, addressOptional: event.target.checked })} type="checkbox"/><span>Adresse facultative</span></label>
      </div>
      <footer>
        <small><Icon name="shield-tick" size={16}/>Une boutique qui n’autorise aucun type de produit ne vend rien : la cible le refuse.</small>
        <button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name="tick-circle" size={17}/><span>{busy ? "Enregistrement…" : "Enregistrer les réglages"}</span></button>
      </footer>
    </form>

    <section className="store-settings-admin__shelf bg-white rounded-20 p-20 mt-16" aria-label="Produits mis en avant">
      <header>
        <div><strong>Produits mis en avant</strong><small>{featured.length} sur 50 au maximum · seul un produit publié est éligible</small></div>
      </header>
      {featured.length === 0 ? <p className="role-admin__permission-empty">Aucun produit mis en avant.</p> : null}
      {featured.map((item, index) => <article key={item.public_id}>
        <span>{item.display_order}</span>
        <div><strong>{item.title || item.slug}</strong><small>{money(item.price_minor, item.currency)}</small></div>
        <div className="store-settings-admin__shelf-actions">
          <button className="btn btn-outline-secondary" disabled={Boolean(busy) || index === 0} onClick={() => move(index, -1)} type="button" aria-label="Monter"><Icon name="arrow-up" size={16}/></button>
          <button className="btn btn-outline-secondary" disabled={Boolean(busy) || index === featured.length - 1} onClick={() => move(index, 1)} type="button" aria-label="Descendre"><Icon name="arrow-down" size={16}/></button>
          <button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={() => remove(item.public_id)} type="button"><Icon name="trash" size={16}/><span>Retirer</span></button>
        </div>
      </article>)}
      {available.length > 0 && featured.length < 50
        ? <label className="store-settings-admin__add">
            <span>Ajouter un produit publié</span>
            <select disabled={Boolean(busy)} onChange={(event) => { if (event.target.value) { add(event.target.value); event.target.value = ""; } }} value="">
              <option value="">Choisir un produit</option>
              {available.map((option) => <option key={option.public_id} value={option.public_id}>{option.title || option.slug} — {money(option.price_minor, option.currency)}</option>)}
            </select>
          </label>
        : null}
    </section>
  </div>;
}

function percent(basisPoints: string) {
  const value = Number(basisPoints);
  if (!Number.isFinite(value)) return "—";
  return `${(value / 100).toLocaleString("fr-FR", { maximumFractionDigits: 2 })} %`;
}

function money(minor: number, currency: string) {
  try {
    return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(minor / 100);
  } catch {
    return `${(minor / 100).toFixed(2)} ${currency}`;
  }
}

function fromSettings(settings: AdminStoreSettings): Draft {
  return {
    storefrontEnabled: settings.storefront_enabled,
    virtualCommission: String(settings.virtual_commission_basis_points),
    physicalCommission: String(settings.physical_commission_basis_points),
    tax: String(settings.tax_basis_points),
    allowVirtual: settings.allow_virtual_products,
    allowPhysical: settings.allow_physical_products,
    trackingURL: settings.shipping_tracking_url ?? "",
    showAddress: settings.show_address_in_cart,
    addressOptional: settings.address_is_optional,
    reviewsEnabled: settings.reviews_enabled,
  };
}

// toBody refuse avant l'envoi ce que l'API refuserait de toute façon.
function toBody(draft: Draft, version: number) {
  const rate = (value: string) => {
    const parsed = Number(value);
    return Number.isInteger(parsed) && parsed >= 0 && parsed <= 10000 ? parsed : null;
  };
  const virtual = rate(draft.virtualCommission);
  const physical = rate(draft.physicalCommission);
  const tax = rate(draft.tax);
  if (virtual === null || physical === null || tax === null) return null;
  if (!draft.allowVirtual && !draft.allowPhysical) return null;
  if (!draft.showAddress && draft.addressOptional) return null;
  const tracking = draft.trackingURL.trim();
  if (tracking && !/^https?:\/\/[^\s]+$/.test(tracking)) return null;
  return {
    version,
    storefront_enabled: draft.storefrontEnabled,
    virtual_commission_basis_points: virtual,
    physical_commission_basis_points: physical,
    tax_basis_points: tax,
    allow_virtual_products: draft.allowVirtual,
    allow_physical_products: draft.allowPhysical,
    ...(tracking ? { shipping_tracking_url: tracking } : {}),
    show_address_in_cart: draft.showAddress,
    address_is_optional: draft.addressOptional,
    reviews_enabled: draft.reviewsEnabled,
  };
}

function mutationHeaders(key: string) {
  return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key };
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}

function messageOf(value: unknown, fallback: string) {
  return value instanceof Error && value.message ? value.message : fallback;
}

async function request<T>(url: string, init: RequestInit = {}): Promise<T> {
  const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...Object.fromEntries(new Headers(init.headers).entries()) } });
  const payload = await response.json() as Envelope<T>;
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "La requête a échoué.");
  return payload.data;
}
