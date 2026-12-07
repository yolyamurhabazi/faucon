"use client";

import { useState } from "react";

import { Icon } from "@/components/theme/Icon";

export function ShareButton({ title, url }: { title: string; url: string }) {
  const [copied, setCopied] = useState(false);

  const share = async () => {
    const absoluteURL = new URL(url, window.location.origin).toString();
    try {
      if (navigator.share) {
        await navigator.share({ title, url: absoluteURL });
        return;
      }
      await navigator.clipboard.writeText(absoluteURL);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch (error) {
      if (error instanceof DOMException && error.name === "AbortError") return;
      setCopied(false);
    }
  };

  return (
    <button className="ui-action btn btn-outline-primary btn-block mt-16" onClick={share} type="button">
      <Icon className="ui-action__icon icons" name="share" size={20} />
      <span className="ui-action__label">{copied ? "Lien copié" : "Partager"}</span>
    </button>
  );
}
