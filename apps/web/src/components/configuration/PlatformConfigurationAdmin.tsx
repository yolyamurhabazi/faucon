"use client";

import type { CSSProperties, ReactNode } from "react";
import { useMemo, useRef, useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { AdminPlatformConfiguration } from "@/lib/platform-configuration-admin-api";
import type { PublicPlatformConfiguration } from "@/lib/platform-configuration";

type Tab = "identity" | "theme" | "navigation" | "features";
type NavigationLink = PublicPlatformConfiguration["navigation"]["buttons"][number];
interface Envelope { success?: boolean; data?: AdminPlatformConfiguration; error?: { code?: string; message?: string } }

const tabs: Array<{ key: Tab; icon: IconName; title: string; description: string }> = [
  { key: "identity", icon: "global", title: "Identité", description: "Marque, langues et devise" },
  { key: "theme", icon: "brush-2", title: "Apparence", description: "Palettes et mode par défaut" },
  { key: "navigation", icon: "menu-1", title: "Navigation", description: "Liens, actions et pied de page" },
  { key: "features", icon: "setting", title: "Fonctionnalités", description: "Activation progressive des modules" },
];

export function PlatformConfigurationAdmin({ initial }: { initial: AdminPlatformConfiguration }) {
  const [workspace, setWorkspace] = useState(() => clone(initial));
  const [tab, setTab] = useState<Tab>("identity");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [featureSearch, setFeatureSearch] = useState("");
  const key = useRef("");
  const configuration = workspace.configuration;
  const filteredFeatures = useMemo(() => Object.keys(configuration.features).sort().filter((name) => !featureSearch || name.includes(featureSearch.trim().toLowerCase())), [configuration.features, featureSearch]);

  const setConfiguration = (next: PublicPlatformConfiguration) => setWorkspace((current) => ({ ...current, configuration: next }));
  const setBrand = <K extends keyof PublicPlatformConfiguration["brand"]>(name: K, value: PublicPlatformConfiguration["brand"][K]) => setConfiguration({ ...configuration, brand: { ...configuration.brand, [name]: value } });
  const setThemeColor = (mode: "light_colors" | "dark_colors", name: string, value: string) => setConfiguration({ ...configuration, theme: { ...configuration.theme, [mode]: { ...configuration.theme[mode], [name]: value.toUpperCase() } } });

  const save = async () => {
    if (busy) return;
    key.current ||= crypto.randomUUID();
    setBusy(true); setError(""); setNotice("");
    try {
      const response = await fetch("/api/v3/admin/configuration/public", {
        method: "PATCH", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": key.current },
        body: JSON.stringify({
          version: workspace.version,
          brand: configuration.brand,
          theme: { default_color_mode: configuration.theme.default_color_mode, light_colors: configuration.theme.light_colors, dark_colors: configuration.theme.dark_colors },
          navigation: configuration.navigation,
          footer: configuration.footer,
          features: configuration.features,
          home_landing_slug: configuration.home_landing_slug ?? "",
        }),
      });
      const payload = await response.json() as Envelope;
      if (!response.ok || !payload.success || !payload.data) throw new Error(payload.error?.message ?? "La configuration n’a pas été enregistrée.");
      key.current = "";
      setWorkspace(clone(payload.data));
      setNotice("Configuration enregistrée. Les pages publiques recevront la nouvelle version après l’expiration du cache sécurisé.");
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "La configuration n’a pas été enregistrée.");
    } finally { setBusy(false); }
  };

  return <div className="platform-config-admin">
    <header className="platform-config-admin__hero bg-white rounded-24 p-24">
      <span><Icon name="setting" size={28} /></span>
      <div><small>ADMINISTRATION · VERSION {workspace.version}</small><h1>Configuration de la plateforme</h1><p>Gérez l’identité et l’apparence diffusées par Go vers le frontend Next.js, sans exposer les réglages privés.</p></div>
      <button className="btn btn-primary" disabled={busy} onClick={() => void save()} type="button"><Icon name={busy ? "refresh-2" : "tick-circle"} size={19} /><span>{busy ? "Enregistrement…" : "Enregistrer"}</span></button>
    </header>
    {error ? <p className="platform-config-admin__alert is-error" role="alert"><Icon name="danger" size={18}/>{error}</p> : null}
    {notice ? <p className="platform-config-admin__alert is-success" role="status"><Icon name="tick-circle" size={18}/>{notice}</p> : null}
    <div className="platform-config-admin__layout mt-16">
      <nav aria-label="Sections de configuration" className="platform-config-admin__tabs bg-white rounded-20 p-10">{tabs.map((item) => <button aria-current={tab === item.key ? "page" : undefined} className={tab === item.key ? "is-active" : ""} key={item.key} onClick={() => setTab(item.key)} type="button"><Icon name={item.icon} size={20}/><span><strong>{item.title}</strong><small>{item.description}</small></span><Icon name="arrow-right-1" size={16}/></button>)}</nav>
      <section className="platform-config-admin__panel bg-white rounded-20 p-24">
        {tab === "identity" ? <IdentityPanel configuration={configuration} setBrand={setBrand} setConfiguration={setConfiguration} /> : null}
        {tab === "theme" ? <ThemePanel configuration={configuration} setConfiguration={setConfiguration} setThemeColor={setThemeColor} /> : null}
        {tab === "navigation" ? <NavigationPanel configuration={configuration} setConfiguration={setConfiguration} /> : null}
        {tab === "features" ? <FeaturesPanel configuration={configuration} filtered={filteredFeatures} search={featureSearch} setConfiguration={setConfiguration} setSearch={setFeatureSearch} /> : null}
      </section>
    </div>
  </div>;
}

function IdentityPanel({ configuration, setBrand, setConfiguration }: { configuration: PublicPlatformConfiguration; setBrand: <K extends keyof PublicPlatformConfiguration["brand"]>(name: K, value: PublicPlatformConfiguration["brand"][K]) => void; setConfiguration: (next: PublicPlatformConfiguration) => void }) {
  return <><PanelTitle icon="global" title="Identité publique" text="Ces informations alimentent les métadonnées, le shell public et la fenêtre de connexion."/><div className="platform-config-admin__fields">
    <Field label="Nom de la plateforme" wide><input maxLength={120} onChange={(event) => setBrand("name", event.target.value)} required value={configuration.brand.name}/></Field>
    <Field label="Langue par défaut"><input maxLength={12} onChange={(event) => setBrand("default_locale", event.target.value.toLowerCase())} value={configuration.brand.default_locale}/></Field>
    <Field label="Langues disponibles"><input onChange={(event) => setBrand("supported_locales", localeList(event.target.value))} value={configuration.brand.supported_locales.join(", ")}/></Field>
    <Field label="Langues RTL"><input onChange={(event) => setBrand("rtl_locales", localeList(event.target.value))} placeholder="ar, fa" value={configuration.brand.rtl_locales.join(", ")}/></Field>
    <Field label="Fuseau horaire"><input maxLength={64} onChange={(event) => setBrand("timezone", event.target.value)} value={configuration.brand.timezone}/></Field>
    <Field label="Devise"><input maxLength={3} onChange={(event) => setBrand("currency", event.target.value.toUpperCase())} value={configuration.brand.currency}/></Field>
    {([ ["logo", "Logo clair"], ["dark_logo", "Logo sombre"], ["mark", "Symbole clair"], ["dark_mark", "Symbole sombre"], ["favicon", "Favicon"] ] as const).map(([key, label]) => <Field key={key} label={label}><input maxLength={500} onChange={(event) => setBrand(key, event.target.value)} placeholder="/assets/…" value={configuration.brand[key] ?? ""}/></Field>)}
    <Field label="Landing d’accueil"><input maxLength={160} onChange={(event) => setConfiguration({ ...configuration, home_landing_slug: event.target.value })} placeholder="faucon-tech-home" value={configuration.home_landing_slug ?? ""}/></Field>
  </div></>;
}

function ThemePanel({ configuration, setConfiguration, setThemeColor }: { configuration: PublicPlatformConfiguration; setConfiguration: (next: PublicPlatformConfiguration) => void; setThemeColor: (mode: "light_colors" | "dark_colors", name: string, value: string) => void }) {
  const previewStyle = { "--config-preview-primary": configuration.theme.light_colors.primary ?? "#0170FF", "--config-preview-dark": configuration.theme.light_colors.dark ?? "#121F3E", "--config-preview-bg": configuration.theme.light_colors.gray_100 ?? "#FAFCFF" } as CSSProperties;
  return <><PanelTitle icon="brush-2" title="Apparence" text="Les couleurs restent celles du design system existant et sont injectées sous forme de variables CSS sûres."/>
    <div className="platform-config-admin__mode"><label htmlFor="platform-default-mode">Mode par défaut</label><select id="platform-default-mode" onChange={(event) => setConfiguration({ ...configuration, theme: { ...configuration.theme, default_color_mode: event.target.value as "light" | "dark" } })} value={configuration.theme.default_color_mode}><option value="light">Clair</option><option value="dark">Sombre</option></select></div>
    <div className="platform-config-admin__preview" style={previewStyle}><span><Icon name="book-1" size={25}/></span><div><strong>{configuration.brand.name}</strong><small>Aperçu contrôlé du thème public</small></div><button type="button">Action principale</button></div>
    <div className="platform-config-admin__palettes">{([ ["light_colors", "Palette claire"], ["dark_colors", "Palette sombre"] ] as const).map(([mode, title]) => <section key={mode}><h3>{title}</h3><div>{Object.entries(configuration.theme[mode]).sort(([left], [right]) => left.localeCompare(right)).map(([name, value]) => <label key={name}><span>{name.replaceAll("_", " ")}</span><div><input aria-label={`Sélecteur ${name}`} onChange={(event) => setThemeColor(mode, name, event.target.value)} type="color" value={value}/><input aria-label={`Valeur ${name}`} maxLength={7} onChange={(event) => setThemeColor(mode, name, event.target.value)} pattern="#[0-9A-Fa-f]{6}" value={value}/></div></label>)}</div></section>)}</div>
  </>;
}

function NavigationPanel({ configuration, setConfiguration }: { configuration: PublicPlatformConfiguration; setConfiguration: (next: PublicPlatformConfiguration) => void }) {
  const setLinks = (kind: "links" | "buttons", values: NavigationLink[]) => setConfiguration({ ...configuration, navigation: { ...configuration.navigation, [kind]: values } });
  return <><PanelTitle icon="menu-1" title="Navigation publique" text="Seuls les chemins internes sont autorisés. Les liens externes et protocoles exécutables sont refusés par Go."/>
    <label className="platform-config-admin__switch"><input checked={configuration.navigation.show_color_mode} onChange={(event) => setConfiguration({ ...configuration, navigation: { ...configuration.navigation, show_color_mode: event.target.checked } })} type="checkbox"/><span>Afficher le sélecteur clair/sombre</span></label>
    <NavigationEditor button={false} onChange={(values) => setLinks("links", values)} title="Liens principaux" values={configuration.navigation.links}/>
    <NavigationEditor button onChange={(values) => setLinks("buttons", values)} title="Boutons d’action" values={configuration.navigation.buttons}/>
    <Field label="Copyright" wide><input maxLength={240} onChange={(event) => setConfiguration({ ...configuration, footer: { copyright: event.target.value } })} value={configuration.footer.copyright}/></Field>
  </>;
}

function NavigationEditor({ button, onChange, title, values }: { button: boolean; onChange: (values: NavigationLink[]) => void; title: string; values: NavigationLink[] }) {
  const change = (index: number, key: keyof NavigationLink, value: string) => onChange(values.map((entry, position) => position === index ? { ...entry, [key]: value } : entry));
  return <section className="platform-config-admin__navigation"><header><h3>{title}</h3><button className="btn btn-outline-primary btn-sm" disabled={values.length >= (button ? 10 : 20)} onClick={() => onChange([...values, { title: "", url: "/" }])} type="button"><Icon name="add" size={16}/>Ajouter</button></header>{values.map((entry, index) => <div key={index}><span>{index + 1}</span><input aria-label={`Titre du lien ${index + 1}`} maxLength={80} onChange={(event) => change(index, "title", event.target.value)} placeholder="Titre" value={entry.title}/><input aria-label={`URL du lien ${index + 1}`} maxLength={240} onChange={(event) => change(index, "url", event.target.value)} placeholder="/chemin" value={entry.url}/>{button ? <><input aria-label={`Icône du bouton ${index + 1}`} maxLength={100} onChange={(event) => change(index, "icon", event.target.value)} placeholder="Icône" value={entry.icon ?? ""}/><input aria-label={`Audience du bouton ${index + 1}`} maxLength={100} onChange={(event) => change(index, "role", event.target.value)} placeholder="Audience" value={entry.role ?? ""}/></> : null}<button aria-label={`Supprimer le lien ${index + 1}`} className="lms-icon-button is-danger" onClick={() => onChange(values.filter((_, position) => position !== index))} type="button"><Icon name="trash" size={17}/></button></div>)}</section>;
}

function FeaturesPanel({ configuration, filtered, search, setConfiguration, setSearch }: { configuration: PublicPlatformConfiguration; filtered: string[]; search: string; setConfiguration: (next: PublicPlatformConfiguration) => void; setSearch: (value: string) => void }) {
  return <><PanelTitle icon="setting" title="Fonctionnalités" text="Les interrupteurs existants sont conservés. Aucune nouvelle clé ne peut être créée depuis cette interface."/><label className="platform-config-admin__feature-search"><Icon name="search-normal" size={18}/><input maxLength={100} onChange={(event) => setSearch(event.target.value.toLowerCase())} placeholder="Rechercher une fonctionnalité" value={search}/></label><div className="platform-config-admin__features">{filtered.map((name) => <label key={name}><span><strong>{name.replaceAll("_", " ")}</strong><small>{configuration.features[name] ? "Activée" : "Désactivée"}</small></span><input checked={configuration.features[name]} onChange={(event) => setConfiguration({ ...configuration, features: { ...configuration.features, [name]: event.target.checked } })} type="checkbox"/></label>)}</div></>;
}

function PanelTitle({ icon, title, text }: { icon: IconName; title: string; text: string }) { return <header className="platform-config-admin__title"><span><Icon name={icon} size={23}/></span><div><h2>{title}</h2><p>{text}</p></div></header>; }
function Field({ children, label, wide = false }: { children: ReactNode; label: string; wide?: boolean }) { return <label className={wide ? "is-wide" : ""}><span>{label}</span>{children}</label>; }
function localeList(value: string) { return [...new Set(value.split(",").map((item) => item.trim().toLowerCase()).filter(Boolean))]; }
function clone<T>(value: T): T { return JSON.parse(JSON.stringify(value)) as T; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
