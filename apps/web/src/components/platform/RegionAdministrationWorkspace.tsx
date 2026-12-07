"use client";

import type { Route } from "next";
import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AdminRegion, RegionAdministrationPage, RegionKind, RegionType } from "@/lib/region-administration-api";

interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string } }
interface RegionOption { public_id: string; title: string }
interface LegacyRegionEnvelope { code?: number; countries?: RegionOption[]; provinces?: RegionOption[]; cities?: RegionOption[] }
interface Draft { type: RegionType; title: string; countryID: string; provinceID: string; cityID: string; latitude: string; longitude: string }

const labels: Record<RegionKind, string> = { countries: "Pays", provinces: "Provinces", cities: "Villes", districts: "Districts" };
const singular: Record<RegionKind, RegionType> = { countries: "country", provinces: "province", cities: "city", districts: "district" };
const plural: Record<RegionType, RegionKind> = { country: "countries", province: "provinces", city: "cities", district: "districts" };

export function RegionAdministrationWorkspace({ initial, initialMode, initialRegion, kind, search }: {
  initial: RegionAdministrationPage;
  initialMode: "create" | "edit";
  initialRegion: string;
  kind: RegionKind;
  search: string;
}) {
  const first = initial.regions.find((item) => item.public_id === initialRegion || String(item.legacy_id ?? "") === initialRegion) ?? initial.regions[0];
  const [regions, setRegions] = useState(initial.regions);
  const [selectedID, setSelectedID] = useState(initialMode === "create" ? "" : first?.public_id ?? "");
  const [detail, setDetail] = useState<AdminRegion | null>(first ?? null);
  const [creating, setCreating] = useState(initialMode === "create");
  const [draft, setDraft] = useState<Draft>(() => initialMode === "create" ? emptyDraft(singular[kind]) : fromRegion(first, singular[kind]));
  const [countries, setCountries] = useState<RegionOption[]>([]);
  const [provinces, setProvinces] = useState<RegionOption[]>([]);
  const [cities, setCities] = useState<RegionOption[]>([]);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const keys = useRef<Record<string, string>>({});

  useEffect(() => {
    if (!selectedID || creating) return;
    const controller = new AbortController();
    void request<AdminRegion>(`/api/v3/admin/regions/${selectedID}`, { signal: controller.signal })
      .then((item) => { setDetail(item); setDraft(fromRegion(item, singular[kind])); })
      .catch((caught) => { if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "La région n’a pas pu être chargée.")); });
    return () => controller.abort();
  }, [selectedID, creating, kind]);

  useEffect(() => {
    if (draft.type === "country") return;
    const controller = new AbortController();
    void regionOptions("/regions/countries", "countries", controller.signal).then(setCountries).catch((caught) => {
      if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Les pays n’ont pas pu être chargés."));
    });
    return () => controller.abort();
  }, [draft.type]);

  useEffect(() => {
    if (!draft.countryID || !["city", "district"].includes(draft.type)) return;
    const controller = new AbortController();
    void regionOptions(`/regions/provincesByCountry/${draft.countryID}`, "provinces", controller.signal).then(setProvinces).catch((caught) => {
      if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Les provinces n’ont pas pu être chargées."));
    });
    return () => controller.abort();
  }, [draft.countryID, draft.type]);

  useEffect(() => {
    if (!draft.provinceID || draft.type !== "district") return;
    const controller = new AbortController();
    void regionOptions(`/regions/citiesByProvince/${draft.provinceID}`, "cities", controller.signal).then(setCities).catch((caught) => {
      if ((caught as Error).name !== "AbortError") setError(messageOf(caught, "Les villes n’ont pas pu être chargées."));
    });
    return () => controller.abort();
  }, [draft.provinceID, draft.type]);

  const clear = () => { setError(""); setNotice(""); };
  const choose = (item: AdminRegion) => { setSelectedID(item.public_id); setDetail(item); setCreating(false); setDraft(fromRegion(item, singular[kind])); clear(); };
  const beginCreate = () => { setSelectedID(""); setDetail(null); setCreating(true); setDraft(emptyDraft(singular[kind])); clear(); };
  const replaceRegion = (item: AdminRegion) => setRegions((items) => item.type !== singular[kind] ? items : items.some((value) => value.public_id === item.public_id) ? items.map((value) => value.public_id === item.public_id ? item : value) : [item, ...items]);

  const changeType = (type: RegionType) => setDraft((value) => ({ ...value, type, countryID: "", provinceID: "", cityID: "" }));
  const changeCountry = (countryID: string) => setDraft((value) => ({ ...value, countryID, provinceID: "", cityID: "" }));
  const changeProvince = (provinceID: string) => setDraft((value) => ({ ...value, provinceID, cityID: "" }));

  const save = async (event: FormEvent) => {
    event.preventDefault();
    if (busy || (!creating && !detail)) return;
    const operation = creating ? "create" : `update:${detail?.public_id}`;
    keys.current[operation] ??= crypto.randomUUID();
    setBusy(operation); clear();
    try {
      const payload = {
        ...(!creating ? { version: detail?.version } : {}), type: draft.type, title: draft.title.trim(),
        country_id: draft.type === "country" ? "" : draft.countryID,
        province_id: ["country", "province"].includes(draft.type) ? "" : draft.provinceID,
        city_id: draft.type === "district" ? draft.cityID : "",
        latitude: Number(draft.latitude), longitude: Number(draft.longitude),
      };
      const result = await request<{ region: AdminRegion; reused?: boolean }>(creating ? "/api/v3/admin/regions" : `/api/v3/admin/regions/${detail?.public_id}`, {
        method: creating ? "POST" : "PATCH", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify(payload),
      });
      delete keys.current[operation];
      replaceRegion(result.region); setSelectedID(result.region.public_id); setDetail(result.region); setDraft(fromRegion(result.region, result.region.type)); setCreating(false);
      setNotice(`La région a été ${creating ? "créée" : "mise à jour"}, versionnée et journalisée.`);
    } catch (caught) { setError(messageOf(caught, "La région n’a pas été enregistrée.")); }
    finally { setBusy(""); }
  };

  const remove = async () => {
    if (!detail || detail.child_count > 0 || busy || !window.confirm(`Supprimer définitivement « ${detail.title} » ?`)) return;
    const operation = `delete:${detail.public_id}`; keys.current[operation] ??= crypto.randomUUID(); setBusy(operation); clear();
    try {
      await request<{ region_id: string }>(`/api/v3/admin/regions/${detail.public_id}`, { method: "DELETE", headers: mutationHeaders(keys.current[operation]), body: JSON.stringify({ version: detail.version }) });
      delete keys.current[operation];
      const remaining = regions.filter((item) => item.public_id !== detail.public_id), next = remaining[0] ?? null;
      setRegions(remaining); setSelectedID(next?.public_id ?? ""); setDetail(next); setDraft(fromRegion(next, singular[kind])); setNotice("La région a été supprimée.");
    } catch (caught) { setError(messageOf(caught, "La région n’a pas été supprimée.")); }
    finally { setBusy(""); }
  };

  return <div className="role-admin region-admin">
    <header className="role-admin__hero bg-white rounded-24 p-24"><span><Icon name="global" size={28}/></span><div><small>RÉFÉRENTIEL GÉOGRAPHIQUE</small><h1>Pays, provinces, villes et districts</h1><p>{initial.pagination.total} élément{initial.pagination.total === 1 ? "" : "s"} dans la section {labels[kind].toLowerCase()}. Chaque changement est protégé, versionné et audité.</p></div><button className="btn btn-primary" onClick={beginCreate} type="button"><Icon name="add" size={19}/><span>Nouvelle région</span></button></header>
    <nav aria-label="Types de régions" className="region-admin__tabs mt-16">{(Object.keys(labels) as RegionKind[]).map((value) => <Link className={value === kind ? "is-active" : ""} href={`/panel/admin/regions?type=${value}` as Route} key={value}><Icon name={value === "countries" ? "global" : "location"} size={18}/>{labels[value]}</Link>)}</nav>
    <form action="/panel/admin/regions" className="role-admin__filters bg-white rounded-16 p-12 mt-12" method="get"><input name="type" type="hidden" value={kind}/><label><Icon name="search-normal" size={18}/><span className="sr-only">Rechercher une région</span><input defaultValue={search} maxLength={160} name="search" placeholder={`Rechercher dans ${labels[kind].toLowerCase()}`}/></label><button className="btn btn-primary" type="submit"><Icon name="search-status" size={18}/><span>Filtrer</span></button>{search ? <Link className="btn btn-outline-secondary" href={`/panel/admin/regions?type=${kind}` as Route}><Icon name="refresh-2" size={18}/><span>Réinitialiser</span></Link> : null}</form>
    {error ? <p className="role-admin__alert is-error mt-12" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}{notice ? <p className="role-admin__alert is-success mt-12" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <section className="role-admin__workspace mt-16">
      <aside aria-label={`Liste des ${labels[kind].toLowerCase()}`} className="role-admin__list bg-white rounded-20">{regions.map((item) => <button className={`role-admin__item${selectedID === item.public_id ? " is-active" : ""}`} key={item.public_id} onClick={() => choose(item)} type="button"><span><Icon name={item.type === "country" ? "global" : "location"} size={20}/></span><span><strong>{item.title}</strong><small>{hierarchy(item)} · {item.child_count} dépendance(s)</small></span><em>{item.version}</em></button>)}{regions.length === 0 ? <p className="role-admin__permission-empty">Aucune région ne correspond aux filtres.</p> : null}<RegionPagination current={initial.pagination.current_page} kind={kind} last={initial.pagination.last_page} search={search}/></aside>
      <div className="role-admin__editor bg-white rounded-20">
        <header><span><Icon name={creating ? "add" : detail?.type === "country" ? "global" : "location"} size={25}/></span><div><small>{creating ? "NOUVELLE RÉGION" : "DONNÉE GÉOGRAPHIQUE VERSIONNÉE"}</small><h2>{creating ? "Créer une région" : detail?.title ?? "Sélectionnez une région"}</h2><p>La hiérarchie et les coordonnées sont validées par Laravel remplacé par le service Go natif.</p></div></header>
        {creating || detail ? <form onSubmit={(event) => void save(event)}><fieldset disabled={Boolean(busy)}><div className="role-admin__fields region-admin__fields">
          <label><span>Type</span><select disabled={!creating} onChange={(event) => changeType(event.target.value as RegionType)} value={draft.type}><option value="country">Pays</option><option value="province">Province</option><option value="city">Ville</option><option value="district">District</option></select></label>
          <label><span>Nom</span><input maxLength={255} minLength={2} onChange={(event) => setDraft((value) => ({ ...value, title: event.target.value }))} required value={draft.title}/></label>
          {draft.type !== "country" ? <label><span>Pays parent</span><select onChange={(event) => changeCountry(event.target.value)} required value={draft.countryID}><option value="">Sélectionner un pays</option>{countries.map((item) => <option key={item.public_id} value={item.public_id}>{item.title}</option>)}</select></label> : null}
          {["city", "district"].includes(draft.type) ? <label><span>Province parente</span><select onChange={(event) => changeProvince(event.target.value)} required value={draft.provinceID}><option value="">Sélectionner une province</option>{provinces.map((item) => <option key={item.public_id} value={item.public_id}>{item.title}</option>)}</select></label> : null}
          {draft.type === "district" ? <label><span>Ville parente</span><select onChange={(event) => setDraft((value) => ({ ...value, cityID: event.target.value }))} required value={draft.cityID}><option value="">Sélectionner une ville</option>{cities.map((item) => <option key={item.public_id} value={item.public_id}>{item.title}</option>)}</select></label> : null}
          <label><span>Latitude</span><input max="90" min="-90" onChange={(event) => setDraft((value) => ({ ...value, latitude: event.target.value }))} required step="any" type="number" value={draft.latitude}/></label>
          <label><span>Longitude</span><input max="180" min="-180" onChange={(event) => setDraft((value) => ({ ...value, longitude: event.target.value }))} required step="any" type="number" value={draft.longitude}/></label>
        </div><footer><span><Icon name="shield-security" size={18}/>{creating ? "Version initiale" : `Version ${detail?.version} · ${detail?.child_count ?? 0} dépendance(s)`}</span><div>{!creating && detail ? <button className="btn btn-outline-danger" disabled={Boolean(busy) || detail.child_count > 0} onClick={() => void remove()} title={detail.child_count > 0 ? "Supprimez d’abord les régions enfants" : "Supprimer cette région"} type="button"><Icon name="trash" size={18}/><span>Supprimer</span></button> : null}<button className="btn btn-primary" disabled={Boolean(busy)} type="submit"><Icon name={busy ? "refresh-2" : "tick-circle"} size={18}/><span>{creating ? "Créer" : "Enregistrer"}</span></button></div></footer></fieldset></form> : <div className="role-admin__empty"><Icon name="global" size={44}/><strong>Sélectionnez ou créez une région</strong></div>}
      </div>
    </section>
  </div>;
}

function emptyDraft(type: RegionType): Draft { return { type, title: "", countryID: "", provinceID: "", cityID: "", latitude: "0", longitude: "0" }; }
function fromRegion(item: AdminRegion | null | undefined, fallback: RegionType): Draft { return item ? { type: item.type, title: item.title, countryID: item.country_id ?? "", provinceID: item.province_id ?? "", cityID: item.city_id ?? "", latitude: String(item.latitude ?? 0), longitude: String(item.longitude ?? 0) } : emptyDraft(fallback); }
function hierarchy(item: AdminRegion) { return [item.country_title, item.province_title, item.city_title].filter((value) => value && value !== item.title).join(" › ") || labels[plural[item.type]]; }
function mutationHeaders(key: string) { return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function messageOf(value: unknown, fallback: string) { return value instanceof Error && value.message ? value.message : fallback; }
async function request<T>(url: string, init: RequestInit = {}): Promise<T> { const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...Object.fromEntries(new Headers(init.headers).entries()) } }); const payload = await response.json() as Envelope<T>; if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "La requête a échoué."); return payload.data; }
async function regionOptions(url: string, key: "countries" | "provinces" | "cities", signal: AbortSignal): Promise<RegionOption[]> { const response = await fetch(url, { cache: "no-store", signal }); const payload = await response.json() as LegacyRegionEnvelope; if (!response.ok || payload.code !== 200) throw new Error("Référentiel géographique indisponible."); return payload[key] ?? []; }
function RegionPagination({ current, kind, last, search }: { current: number; kind: RegionKind; last: number; search: string }) { if (last <= 1) return null; const href = (page: number) => `/panel/admin/regions?${new URLSearchParams({ type: kind, ...(search ? { search } : {}), page: String(page) })}` as Route; return <nav aria-label="Pagination des régions" className="role-admin__pagination">{current > 1 ? <Link href={href(current - 1)}><Icon name="arrow-left" size={17}/>Précédent</Link> : <span/>}<strong>{current}/{last}</strong>{current < last ? <Link href={href(current + 1)}>Suivant<Icon name="arrow-right" size={17}/></Link> : <span/>}</nav>; }
