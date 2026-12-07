"use client";

import { useEffect, useState } from "react";

import { Icon } from "@/components/theme/Icon";

export function EcosystemActions({ path, contactPublicID }: { path: string; contactPublicID?: string }) {
  const [authenticated, setAuthenticated] = useState<boolean | null>(null);
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const controller = new AbortController();
    void fetch("/api/v3/auth/me", { credentials: "same-origin", cache: "no-store", signal: controller.signal })
      .then((response) => setAuthenticated(response.ok))
      .catch(() => setAuthenticated(false));
    return () => controller.abort();
  }, []);

  const share = async () => {
    const url = new URL(path, window.location.origin).toString();
    try {
      if (navigator.share) await navigator.share({ title: document.title, url });
      else { await navigator.clipboard.writeText(url); setCopied(true); window.setTimeout(() => setCopied(false), 1800); }
    } catch (error) {
      if ((error as DOMException).name !== "AbortError") setCopied(false);
    }
  };

  return <div className="ecosystem-actions">
    <button className="btn btn-outline-primary" onClick={() => void share()} type="button"><Icon name={copied ? "tick-circle" : "share"} size={18} />{copied ? "Lien copié" : "Partager"}</button>
    {authenticated === null ? <span aria-busy="true" className="ecosystem-actions__loading" /> : authenticated ? <a className="btn btn-primary" href={contactPublicID ? `/panel/professional/messages?to=${encodeURIComponent(contactPublicID)}` : "/panel/professional/messages"}><Icon name="messages" size={18} />Discuter</a> : <button className="btn btn-primary" onClick={() => window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: path } }))} type="button"><Icon name="user-add" size={18} />Se connecter pour interagir</button>}
  </div>;
}
