import Link from "next/link";
import type { Route } from "next";

import { Icon, type IconName } from "@/components/theme/Icon";
import { ResilientImage } from "@/components/theme/ResilientImage";
import { landingAssetURL, type LandingComponent, type PublicLanding } from "@/lib/landing-api";

export function LandingRenderer({ landing }: { landing: PublicLanding }) {
  return <main className="public-landing" data-landing={landing.slug}>
    {landing.components.map((component) => <LandingSection component={component} key={component.public_id} />)}
  </main>;
}

function LandingSection({ component }: { component: LandingComponent }) {
  if (component.key === "two_columns_hero") return <Hero component={component} />;
  if (component.key === "statistics") return <Statistics component={component} />;
  if (component.key === "instructors") return <Instructors component={component} />;
  return null;
}

function Hero({ component }: { component: LandingComponent }) {
  const upper = object(component.content.upper_cta);
  const main = object(component.content.main_content);
  const image = object(component.content.image_content);
  const widget = object(component.content.students_widget);
  const heroImage = landingAssetURL(image.image);
  const overlayImage = landingAssetURL(image.overlay_image);
  const spinningImage = landingAssetURL(image.spinning_image);
  const background = landingAssetURL(component.content.background);
  const avatars = array(component.content.students_widget_avatars).map(landingAssetURL).filter(Boolean);
  const highlights = array(main.highlight_words).map(text).filter(Boolean);
  const primary = object(main.primary_button);
  const secondary = object(main.secondary_button);
  return <section className="public-landing-hero bg-white rounded-24" style={background ? { backgroundImage: `url(${background})` } : undefined}>
    <div className="public-landing-hero__copy">
      {text(upper.main_text) ? <Link className="public-landing-hero__notice" href={safePath(upper.url, "/classes")}><span>{text(upper.badge_text) || "Nouveau"}</span><Icon name={icon(upper.icon, "magic-star")} size={18}/><strong>{text(upper.main_text)}</strong><Icon name="arrow-right-1" size={16}/></Link> : null}
      <h1><span>{text(main.title_line_1)}</span>{highlights.length ? <strong>{highlights[0]}</strong> : null}<span>{text(main.title_line_2)}</span></h1>
      {text(main.description) ? <p>{text(main.description)}</p> : null}
      <div className="public-landing-hero__actions">
        {text(primary.label) ? <Link className="btn btn-primary" href={safePath(primary.url, "/classes")}><Icon name={icon(primary.icon, "book-1")} size={19}/>{text(primary.label)}</Link> : null}
        {text(secondary.label) ? <Link className="btn btn-outline-primary" href={safePath(secondary.url, "/instructors")}><Icon name={icon(secondary.icon, "calendar")} size={19}/>{text(secondary.label)}</Link> : null}
      </div>
      {text(widget.title) ? <Link className="public-landing-hero__learners" href={safePath(widget.url, "/classes")}><span>{avatars.slice(0, 5).map((avatar, index) => <ResilientImage alt="" className="img-cover" fallback={<span className="public-landing-avatar-fallback"><Icon name="profile-circle" size={18}/></span>} height={34} key={`${avatar}-${index}`} src={avatar} unoptimized width={34}/>)}</span><strong>{text(widget.title)}</strong><Icon name="arrow-right-1" size={16}/></Link> : null}
    </div>
    <div className="public-landing-hero__visual">
      <div className="public-landing-hero__image">
        <ResilientImage alt="Présentation de la plateforme" className="img-cover" fallback={<span className="public-landing-image-fallback"><Icon name="gallery" size={64}/></span>} fill priority sizes="(max-width: 767px) 100vw, 380px" src={heroImage} unoptimized/>
      </div>
      {spinningImage ? <ResilientImage alt="" className="public-landing-hero__spinner" fallback={null} height={92} src={spinningImage} unoptimized width={92}/> : null}
      {overlayImage ? <ResilientImage alt="" className="public-landing-hero__overlay" fallback={null} height={118} src={overlayImage} unoptimized width={218}/> : null}
    </div>
  </section>;
}

function Statistics({ component }: { component: LandingComponent }) {
  const statistics = array(component.content.statistics).map(object).filter((item) => text(item.title));
  if (!statistics.length) return null;
  const background = landingAssetURL(component.content.background);
  return <section aria-label="Chiffres clés" className="public-landing-stats bg-white rounded-24" style={background ? { backgroundImage: `url(${background})` } : undefined}>
    {statistics.map((item, index) => <article key={`${text(item.title)}-${index}`}><span><Icon name={icon(item.icon, "status-up")} size={26}/></span><strong>{formatStatistic(item.resolved_value)}</strong><p>{text(item.title)}</p></article>)}
  </section>;
}

function Instructors({ component }: { component: LandingComponent }) {
  const main = object(component.content.main_content);
  const button = object(main.button);
  const cta = object(component.content.cta_section);
  return <section className="public-landing-instructors bg-white rounded-24">
    <header><div><small>{text(main.pre_title) || "Formateurs"}</small><h2>{text(main.title) || "Formateurs experts"}</h2>{text(main.description) ? <p>{text(main.description)}</p> : null}</div>{text(button.label) ? <Link className="btn btn-outline-primary" href={safePath(button.url, "/instructors")}><Icon name={icon(button.icon, "people")} size={19}/>{text(button.label)}</Link> : null}</header>
    <div className="public-landing-instructors__grid">
      {(component.people ?? []).map((person) => <Link className="public-landing-instructor" href={(person.username ? `/users/${encodeURIComponent(person.username)}/profile` : "/instructors") as Route} key={person.public_id}>
        <span className="public-landing-instructor__avatar"><ResilientImage alt={person.display_name} className="img-cover" fallback={<Icon name="teacher" size={38}/>} fill sizes="88px" src={landingAssetURL(person.avatar)} unoptimized/></span>
        <strong>{person.display_name}</strong><small>{person.headline || "Formateur"}</small><span className="public-landing-instructor__link">Voir le profil <Icon name="arrow-right-1" size={15}/></span>
      </Link>)}
      {!(component.people ?? []).length ? <div className="public-landing-instructors__empty"><Icon name="teacher" size={40}/><strong>Les profils seront bientôt disponibles.</strong></div> : null}
    </div>
    {text(cta.title_bold_text) || text(cta.title_regular_text) ? <aside className="public-landing-instructors__cta"><span><Icon name={icon(cta.icon, "teacher")} size={28}/></span><div><h3><strong>{text(cta.title_bold_text)}</strong> {text(cta.title_regular_text)}</h3><p>{text(cta.description)}</p></div><Link className="btn btn-primary" href="/become-instructor">Devenir formateur <Icon name="arrow-right-1" size={17}/></Link></aside> : null}
  </section>;
}

function object(value: unknown): Record<string, unknown> { return value && typeof value === "object" && !Array.isArray(value) ? value as Record<string, unknown> : {}; }
function array(value: unknown): unknown[] { return Array.isArray(value) ? value : []; }
function text(value: unknown): string { return typeof value === "string" || typeof value === "number" ? String(value).trim() : ""; }
function safePath(value: unknown, fallback: Route): Route { const path = text(value); return (/^\/[A-Za-z0-9_/?=&%#.-]*$/.test(path) ? path : fallback) as Route; }
function formatStatistic(value: unknown): string { const numeric = typeof value === "number" ? value : Number(value); return Number.isFinite(numeric) ? new Intl.NumberFormat("fr-FR").format(numeric) : text(value); }
function icon(value: unknown, fallback: IconName): IconName {
  const aliases: Record<string, IconName> = { book: "book-1", "calendar-2": "calendar", building: "building-4", people: "people", teacher: "teacher", "book-1": "book-1", "magic-star": "magic-star" };
  return aliases[text(value)] ?? fallback;
}
