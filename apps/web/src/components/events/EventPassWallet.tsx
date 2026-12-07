"use client";

import type { Route } from "next";
import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState, useTransition, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import type { CommerceEventPass } from "@/lib/commerce-api";

export interface EventPassFilters { status: string; page: number; }
interface WalletData { items: CommerceEventPass[]; pagination: { current_page: number; last_page: number; per_page: number; total: number }; }

export function EventPassWallet({ initial, filters }: { initial: WalletData; filters: EventPassFilters }) {
  const router = useRouter();
  const [pending, startTransition] = useTransition();
  const [selectedID, setSelectedID] = useState(() => initial.items.find((item) => item.status === "active")?.public_id ?? initial.items[0]?.public_id ?? "");
  const selected = initial.items.find((item) => item.public_id === selectedID) ?? null;
  const active = initial.items.filter((item) => item.status === "active").length;
  const checked = initial.items.filter((item) => item.checked_in).length;
  const refunded = initial.items.filter((item) => item.status === "refunded").length;

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const status = String(new FormData(event.currentTarget).get("status") ?? "");
    startTransition(() => router.push(`/panel/event-tickets${status ? `?status=${status}` : ""}` as Route));
  }

  return <main className="event-pass-wallet pb-80" aria-busy={pending}>
    <header className="commerce-report-hero bg-white rounded-16 p-24"><div><span className="font-12 text-gray-500 text-uppercase">Billetterie sécurisée</span><h1 className="font-24 font-weight-bold mb-0">Mes billets</h1><p className="font-13 text-gray-500 mt-8 mb-0">Présentez le QR signé à l’entrée. Le code reste valide même si le titre de l’événement change.</p></div><span className="commerce-report-hero__icon"><Icon name="ticket" size={28} /></span></header>
    <div className="commerce-report-stats mt-16"><WalletStat icon="ticket" label="Billets affichés" value={initial.pagination.total} /><WalletStat icon="tick-circle" label="Actifs sur cette page" tone="success" value={active} /><WalletStat icon="shield-tick" label={`Contrôlés · ${refunded} remboursé${refunded > 1 ? "s" : ""}`} value={checked} /></div>
    <form className="commerce-report-filters bg-white rounded-16 p-16 mt-16" method="get" onSubmit={submit}><label><span>État</span><select defaultValue={filters.status} name="status"><option value="">Tous les billets</option><option value="active">Actifs</option><option value="refunded">Remboursés</option><option value="cancelled">Annulés</option></select></label><button className="btn btn-primary" disabled={pending} type="submit"><Icon name="search-status" size={18} /><span className="ml-6">Appliquer</span></button>{filters.status ? <Link className="font-13 text-primary" href="/panel/event-tickets">Réinitialiser</Link> : null}</form>
    {selected ? <EventPassPreview key={selected.public_id} pass={selected} /> : null}
    {initial.items.length ? <section aria-label="Liste de mes billets" className="event-pass-wallet__list mt-16">{initial.items.map((item) => <EventPassCard active={item.public_id === selectedID} item={item} key={item.public_id} onSelect={() => setSelectedID(item.public_id)} />)}</section> : <div className="event-pass-wallet__empty bg-white rounded-16 p-40 mt-16 text-center"><Icon name="ticket" size={44} /><h2 className="font-18 mt-12">Aucun billet trouvé</h2><p className="font-13 text-gray-500">Après validation d’un achat ou d’une invitation gratuite, le billet apparaîtra ici.</p><Link className="btn btn-primary mt-8" href="/events"><Icon name="calendar" size={17} /><span className="ml-6">Découvrir les événements</span></Link></div>}
    <WalletPagination filters={filters} page={initial.pagination.current_page} pages={initial.pagination.last_page} />
  </main>;
}

function EventPassPreview({ pass }: { pass: CommerceEventPass }) {
  const [qr, setQR] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    let active = true;
    const absoluteValue = new URL(pass.qr_value, window.location.origin).toString();
    void import("qrcode").then(({ default: QRCode }) => QRCode.toDataURL(absoluteValue, { width: 440, margin: 2, errorCorrectionLevel: "M", color: { dark: "#1f2937", light: "#ffffff" } })).then((value) => { if (active) setQR(value); }).catch(() => { if (active) setError("Le QR n’a pas pu être généré sur cet appareil."); });
    return () => { active = false; };
  }, [pass.qr_value]);
  return <section className="event-pass-preview bg-white rounded-20 mt-16" aria-label={`Billet ${pass.event_title}`}>
    <div className="event-pass-preview__copy"><span className={`commerce-status is-${pass.status}`}>{statusLabel(pass)}</span><p className="font-10 text-primary text-uppercase mb-6">{pass.ticket_title}</p><h2>{pass.event_title}</h2><p><Icon name="calendar" size={16} /> {formatEventDate(pass.starts_at, pass.timezone)}</p><p><Icon name={pass.event_type === "online" ? "video-play" : "location"} size={16} /> {pass.event_type === "online" ? "Événement en ligne" : pass.location || "Lieu communiqué par l’organisateur"}</p><div className="event-pass-preview__code"><span>Code du billet</span><strong>{pass.code}</strong></div><p className="event-pass-preview__notice"><Icon name="shield-tick" size={17} /> QR signé : toute modification ou copie falsifiée sera refusée.</p></div>
    <div className="event-pass-preview__qr">{qr ? <Image alt={`QR du billet ${pass.code}`} height={220} priority src={qr} unoptimized width={220} /> : <span className="event-pass-preview__qr-loading"><Icon name={error ? "close-circle" : "refresh-2"} size={30} />{error || "Préparation du QR…"}</span>}<small>Présentez ce QR sans le publier.</small></div>
  </section>;
}

function EventPassCard({ item, active, onSelect }: { item: CommerceEventPass; active: boolean; onSelect: () => void }) {
  return <article className={`event-pass-card bg-white rounded-16 p-16${active ? " is-selected" : ""}`}><span className="event-pass-card__icon"><Icon name={item.checked_in ? "shield-tick" : "ticket"} size={24} /></span><div className="event-pass-card__body"><div><span className={`commerce-status is-${item.status}`}>{statusLabel(item)}</span><h2>{item.event_title}</h2><p>{item.ticket_title} · {formatEventDate(item.starts_at, item.timezone)}</p></div><div className="event-pass-card__actions"><button className="btn btn-primary btn-sm" disabled={item.status !== "active"} onClick={onSelect} type="button"><Icon name="eye" size={16} /><span className="ml-5">Afficher le QR</span></button><Link className="btn btn-outline-primary btn-sm" href={item.event_path as Route}><Icon name="calendar" size={16} /><span className="ml-5">Événement</span></Link></div></div></article>;
}

function WalletStat({ icon, label, value, tone = "primary" }: { icon: "ticket" | "tick-circle" | "shield-tick"; label: string; value: number; tone?: string }) { return <article className="commerce-report-stat bg-white rounded-16 p-16"><span className={`commerce-report-stat__icon is-${tone}`}><Icon name={icon} size={21} /></span><span>{label}</span><strong>{value}</strong></article>; }
function WalletPagination({ filters, page, pages }: { filters: EventPassFilters; page: number; pages: number }) { if (pages <= 1) return null; const href = (target: number) => `/panel/event-tickets?${new URLSearchParams({ ...(filters.status ? { status: filters.status } : {}), page: String(target) })}` as Route; return <nav aria-label="Pagination des billets" className="d-flex align-items-center justify-content-center gap-8 mt-20">{page > 1 ? <Link className="btn btn-outline-primary btn-sm" href={href(page - 1)}>Précédent</Link> : null}<span className="font-13 text-gray-500">Page {page} sur {pages}</span>{page < pages ? <Link className="btn btn-outline-primary btn-sm" href={href(page + 1)}>Suivant</Link> : null}</nav>; }
function statusLabel(pass: CommerceEventPass) { if (pass.status === "refunded") return "Remboursé"; if (pass.status === "cancelled") return "Annulé"; return pass.checked_in ? "Entrée validée" : "Valide"; }
function formatEventDate(value: string | undefined, timezone: string) { if (!value) return "Date à confirmer"; try { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "full", timeStyle: "short", timeZone: timezone || "UTC" }).format(new Date(value)); } catch { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "full", timeStyle: "short", timeZone: "UTC" }).format(new Date(value)); } }
