"use client";

import { useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { AccountNotification, NotificationEnvelope, NotificationPage } from "@/lib/notification-types";

type NotificationStatus = "all" | "unread" | "read";

const statusLabels: Record<NotificationStatus, string> = {
  all: "Toutes",
  unread: "Non lues",
  read: "Lues",
};

const categoryDetails: Record<string, { icon: IconName; label: string }> = {
  career: { icon: "briefcase", label: "Carrière" },
  commerce: { icon: "shopping-bag", label: "Achat" },
  learning: { icon: "book-1", label: "Apprentissage" },
  messaging: { icon: "message", label: "Messagerie" },
  research: { icon: "archive-book", label: "Recherche" },
  security: { icon: "shield-tick", label: "Sécurité" },
  social: { icon: "people", label: "Réseau" },
};

export function NotificationWorkspace({ initial, initialStatus }: { initial: NotificationPage; initialStatus: NotificationStatus }) {
  const [page, setPage] = useState(initial);
  const [status, setStatus] = useState(initialStatus);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  async function load(nextStatus: NotificationStatus, nextPage = 1) {
    if (busy) return;
    setBusy("list");
    setError("");
    try {
      const query = new URLSearchParams({ status: nextStatus, page: String(nextPage), per_page: "12" });
      const response = await fetch(`/api/v3/me/notifications?${query}`, { credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json" } });
      const payload = await response.json() as NotificationEnvelope<AccountNotification[]>;
      if (!response.ok || !payload.success || !payload.data || !payload.meta?.pagination) {
        throw new Error(payload.error?.message ?? "Impossible de charger les notifications.");
      }
      setStatus(nextStatus);
      setPage({ items: payload.data, pagination: payload.meta.pagination, unread: Math.max(0, payload.meta.unread ?? 0) });
      const url = new URL(window.location.href);
      if (nextStatus === "all") url.searchParams.delete("status"); else url.searchParams.set("status", nextStatus);
      if (nextPage === 1) url.searchParams.delete("page"); else url.searchParams.set("page", String(nextPage));
      window.history.replaceState({}, "", `${url.pathname}${url.search}`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "Impossible de charger les notifications.");
    } finally {
      setBusy("");
    }
  }

  async function markRead(item: AccountNotification, destination?: string) {
    if (item.read) {
      if (destination) window.location.assign(destination);
      return;
    }
    if (busy) return;
    const previous = page;
    setBusy(`read:${item.public_id}`);
    setError("");
    setPage((current) => ({
      ...current,
      items: current.items.map((value) => value.public_id === item.public_id ? { ...value, read: true } : value),
      unread: Math.max(0, current.unread - 1),
    }));
    try {
      await mutate(`/api/v3/me/notifications/${item.public_id}/read`);
      window.dispatchEvent(new Event("notifications:updated"));
      if (destination) window.location.assign(destination);
    } catch (caught) {
      setPage(previous);
      setError(caught instanceof Error ? caught.message : "La notification n’a pas été mise à jour.");
    } finally {
      setBusy("");
    }
  }

  async function markAllRead() {
    if (busy || page.unread === 0) return;
    const previous = page;
    setBusy("read-all");
    setError("");
    setPage((current) => status === "unread"
      ? { ...current, items: [], unread: 0, pagination: { ...current.pagination, current_page: 1, total: 0, last_page: 1 } }
      : { ...current, items: current.items.map((item) => ({ ...item, read: true })), unread: 0 });
    try {
      await mutate("/api/v3/me/notifications/read-all");
      window.dispatchEvent(new Event("notifications:updated"));
    } catch (caught) {
      setPage(previous);
      setError(caught instanceof Error ? caught.message : "Les notifications n’ont pas été mises à jour.");
    } finally {
      setBusy("");
    }
  }

  async function dismiss(item: AccountNotification) {
    if (busy) return;
    const previous = page;
    setBusy(`dismiss:${item.public_id}`);
    setError("");
    setPage((current) => ({
      ...current,
      items: current.items.filter((value) => value.public_id !== item.public_id),
      unread: item.read ? current.unread : Math.max(0, current.unread - 1),
      pagination: { ...current.pagination, total: Math.max(0, current.pagination.total - 1) },
    }));
    try {
      await mutate(`/api/v3/me/notifications/${item.public_id}/dismiss`);
      window.dispatchEvent(new Event("notifications:updated"));
    } catch (caught) {
      setPage(previous);
      setError(caught instanceof Error ? caught.message : "La notification n’a pas été masquée.");
    } finally {
      setBusy("");
    }
  }

  return <section className="notification-workspace">
    <header className="notification-workspace__hero bg-white rounded-24 p-24">
      <span className="notification-workspace__hero-icon"><Icon name="notification" size={28} /></span>
      <div className="notification-workspace__hero-copy">
        <span className="font-11 text-gray-500 text-uppercase">Centre personnel</span>
        <h1 className="font-24 mb-2">Notifications</h1>
        <p className="font-12 text-gray-500 mb-0">{page.unread ? `${page.unread} notification${page.unread > 1 ? "s" : ""} non lue${page.unread > 1 ? "s" : ""}` : "Vous êtes à jour"}</p>
      </div>
      <button className="btn btn-outline-primary btn-sm" disabled={Boolean(busy) || page.unread === 0} onClick={() => void markAllRead()} type="button">
        <Icon name={busy === "read-all" ? "refresh-2" : "tick-circle"} size={18} />
        Tout marquer comme lu
      </button>
    </header>

    <nav aria-label="Filtrer les notifications" className="notification-workspace__filters mt-16">
      {(Object.keys(statusLabels) as NotificationStatus[]).map((value) => <button aria-pressed={status === value} className={`btn btn-sm ${status === value ? "btn-primary" : "btn-outline-primary"}`} disabled={busy === "list"} key={value} onClick={() => void load(value)} type="button">{statusLabels[value]}</button>)}
    </nav>

    {error ? <p className="commerce-cart__error mt-16" role="alert">{error}</p> : null}
    <div aria-busy={busy === "list"} className="notification-workspace__list mt-16">
      {page.items.length ? page.items.map((item) => {
        const details = categoryDetails[item.category] ?? { icon: "notification" as IconName, label: "Plateforme" };
        return <article className={`notification-card bg-white rounded-16 ${item.read ? "is-read" : "is-unread"}`} key={item.public_id}>
          <span className="notification-card__icon"><Icon name={details.icon} size={23} /></span>
          <div className="notification-card__body">
            <div className="notification-card__meta"><span>{details.label}</span><time dateTime={item.created_at}>{formatDate(item.created_at)}</time></div>
            <h2 className="font-16">{item.title}</h2>
            <p>{item.body}</p>
            <div className="notification-card__actions">
              {item.action_url ? <a className="btn btn-primary btn-sm" href={item.action_url} onClick={(event) => { if (!item.read) { event.preventDefault(); void markRead(item, item.action_url); } }}><Icon name="arrow-right" size={17} />Ouvrir</a> : null}
              {!item.read ? <button className="btn btn-outline-primary btn-sm" disabled={Boolean(busy)} onClick={() => void markRead(item)} type="button"><Icon name={busy === `read:${item.public_id}` ? "refresh-2" : "tick-circle"} size={17} />Marquer comme lue</button> : null}
            </div>
          </div>
          <button aria-label={`Masquer « ${item.title} »`} className="notification-card__dismiss" disabled={Boolean(busy)} onClick={() => void dismiss(item)} title="Masquer" type="button"><Icon name={busy === `dismiss:${item.public_id}` ? "refresh-2" : "close-circle"} size={20} /></button>
        </article>;
      }) : <div className="notification-workspace__empty bg-white rounded-24 p-40 text-center"><Icon name="notification" size={44} /><h2 className="font-20 mt-12">Aucune notification</h2><p className="font-12 text-gray-500 mb-0">Les nouvelles activités importantes apparaîtront ici.</p></div>}
    </div>

    {page.pagination.last_page > 1 ? <nav aria-label="Pagination des notifications" className="notification-workspace__pagination mt-16">
      <button className="btn btn-outline-primary btn-sm" disabled={Boolean(busy) || page.pagination.current_page <= 1} onClick={() => void load(status, page.pagination.current_page - 1)} type="button"><Icon name="arrow-left" size={17} />Précédent</button>
      <span>Page {page.pagination.current_page} sur {page.pagination.last_page}</span>
      <button className="btn btn-outline-primary btn-sm" disabled={Boolean(busy) || page.pagination.current_page >= page.pagination.last_page} onClick={() => void load(status, page.pagination.current_page + 1)} type="button">Suivant<Icon name="arrow-right" size={17} /></button>
    </nav> : null}
  </section>;
}

async function mutate(path: string) {
  const response = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken() },
    body: "{}",
  });
  const payload = await response.json() as NotificationEnvelope<unknown>;
  if (!response.ok || !payload.success) throw new Error(payload.error?.message ?? "La modification n’a pas été enregistrée.");
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}
