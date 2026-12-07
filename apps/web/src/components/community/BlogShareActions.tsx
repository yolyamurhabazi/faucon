"use client";

import { useState } from "react";

import { Icon } from "@/components/theme/Icon";

export function BlogShareActions({ path, title }: { path: string; title: string }) {
  const [copied, setCopied] = useState(false);
  const share = async () => {
    const url = new URL(path, window.location.origin).toString();
    try {
      if (navigator.share) {
        await navigator.share({ title, url });
        return;
      }
      await navigator.clipboard.writeText(url);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") return;
      setCopied(false);
    }
  };

  return <div className="d-flex gap-8">
    <a aria-label="Partager sur LinkedIn" className="blog-native-detail__share" href={`https://www.linkedin.com/sharing/share-offsite/?url=${encodeURIComponent(path)}`} rel="noreferrer" target="_blank"><Icon name="share" size={19} /></a>
    <button aria-label={copied ? "Lien copié" : "Partager ou copier le lien"} className={`blog-native-detail__share ${copied ? "is-active" : ""}`} onClick={share} type="button"><Icon name={copied ? "tick-circle" : "document-copy"} size={19} /></button>
  </div>;
}
