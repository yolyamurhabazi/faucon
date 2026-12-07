"use client";

import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface EnrollmentResponse {
  success?: boolean;
  data?: { learning_path?: string };
  error?: { code?: string; message?: string };
}

export function FreeEnrollmentButton({ slug }: { slug: string }) {
  const router = useRouter();
  const requestID = useRef("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  const enroll = async () => {
    if (busy) return;
    if (!requestID.current) requestID.current = crypto.randomUUID();
    setBusy(true);
    setError("");
    try {
      const response = await fetch(`/api/v3/courses/${encodeURIComponent(slug)}/enroll-free`, {
        method: "POST", credentials: "same-origin",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": requestID.current },
        body: "{}",
      });
      const payload = await response.json() as EnrollmentResponse;
      if (response.status === 401 || response.status === 403) {
        window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: `/course/${slug}` } }));
        return;
      }
      if (response.status === 409 && payload.error?.code === "course_already_enrolled") {
        router.push(`/course/${slug}/learning`);
        return;
      }
      if (!response.ok || !payload.success || !payload.data?.learning_path) throw new Error(payload.error?.message ?? "L’inscription n’a pas pu être finalisée.");
      requestID.current = "";
      router.push(payload.data.learning_path as `/course/${string}/learning`);
    } catch (caught) {
      setError(caught instanceof Error ? caught.message : "L’inscription n’a pas pu être finalisée.");
    } finally {
      setBusy(false);
    }
  };

  return <div className="free-enrollment mt-16">
    <button className="btn btn-primary btn-lg btn-block" disabled={busy} onClick={() => void enroll()} type="button"><Icon name={busy ? "refresh-2" : "user-add"} size={19} /><span className="ml-6">{busy ? "Inscription…" : "S’inscrire gratuitement"}</span></button>
    {error ? <p className="free-enrollment__error mt-8 mb-0" role="alert">{error}</p> : null}
  </div>;
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}
