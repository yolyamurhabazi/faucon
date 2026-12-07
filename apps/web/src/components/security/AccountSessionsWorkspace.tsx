"use client";

import Image from "next/image";
import { useRouter } from "next/navigation";
import QRCode from "qrcode";
import { useEffect, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { AccountSession, MFAStatus } from "@/lib/security-session-api";

interface MFAEnrollment { secret: string; otpauth_uri: string; }
interface Envelope<T> { success?: boolean; data?: T; error?: { message?: string }; }

export function AccountSessionsWorkspace({ initial, initialMFA }: { initial: AccountSession[]; initialMFA: MFAStatus }) {
  const router = useRouter();
  const [items, setItems] = useState(initial);
  const [mfa, setMFA] = useState(initialMFA);
  const [enrollment, setEnrollment] = useState<MFAEnrollment | null>(null);
  const [qrImage, setQRImage] = useState("");
  const [code, setCode] = useState("");
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [disableProof, setDisableProof] = useState("");
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");

  useEffect(() => {
    if (!enrollment?.otpauth_uri) { return; }
    let active = true;
    void QRCode.toDataURL(enrollment.otpauth_uri, { errorCorrectionLevel: "M", margin: 1, width: 220, color: { dark: "#171d2d", light: "#ffffff" } })
      .then((value) => { if (active) setQRImage(value); })
      .catch(() => { if (active) setQRImage(""); });
    return () => { active = false; };
  }, [enrollment]);

  const resetFeedback = () => { setMessage(""); setError(""); };
  const revoke = async (item: AccountSession) => {
    if (!window.confirm(item.current ? "Cette action vous déconnectera de cet appareil. Continuer ?" : "Déconnecter cette session ?")) return;
    setBusy(item.public_id); resetFeedback();
    try {
      const payload = await mutate<{ current?: boolean }>(`sessions/${item.public_id}`, "DELETE");
      if (payload.current) { router.replace("/"); router.refresh(); return; }
      setItems((current) => current.filter((candidate) => candidate.public_id !== item.public_id));
      setMessage("La session a été déconnectée.");
    } catch (caught) { setError(errorMessage(caught, "La session n’a pas pu être déconnectée.")); }
    finally { setBusy(""); }
  };

  const beginEnrollment = async () => {
    setBusy("mfa-enroll"); resetFeedback(); setRecoveryCodes([]);
    try {
      const result = await mutate<MFAEnrollment>("mfa/totp/enroll", "POST", {});
      setEnrollment(result); setCode(""); setMFA((current) => ({ ...current, pending: true }));
      setMessage("Scannez le QR code, puis confirmez avec le code affiché par votre application.");
    } catch (caught) { setError(errorMessage(caught, "La configuration MFA n’a pas pu démarrer.")); }
    finally { setBusy(""); }
  };

  const confirmEnrollment = async () => {
    if (!/^\d{6}$/.test(code)) { setError("Saisissez le code à six chiffres de votre application."); return; }
    setBusy("mfa-confirm"); resetFeedback();
    try {
      const result = await mutate<{ enabled: boolean; recovery_codes: string[] }>("mfa/totp/confirm", "POST", { code });
      setEnrollment(null); setCode(""); setRecoveryCodes(result.recovery_codes);
      setMFA({ enabled: true, pending: false, confirmed_at: new Date().toISOString(), recovery_codes_remaining: result.recovery_codes.length });
      setMessage("La double authentification est active. Enregistrez maintenant vos codes de secours.");
    } catch (caught) { setError(errorMessage(caught, "Ce code est invalide ou déjà utilisé.")); }
    finally { setBusy(""); }
  };

  const copyRecoveryCodes = async () => {
    try { await navigator.clipboard.writeText(recoveryCodes.join("\n")); setMessage("Les codes de secours ont été copiés."); }
    catch { setError("La copie automatique a échoué. Copiez manuellement les codes."); }
  };

  const disableMFA = async () => {
    const normalized = disableProof.trim();
    if (!/^\d{6}$/.test(normalized) && normalized.replace(/[\s-]/g, "").length !== 8) { setError("Saisissez un code TOTP ou un code de secours."); return; }
    if (!window.confirm("Désactiver la double authentification et déconnecter vos autres appareils ?")) return;
    setBusy("mfa-disable"); resetFeedback();
    try {
      await mutate<{ disabled: boolean }>("mfa/totp/disable", "POST", /^\d{6}$/.test(normalized) ? { code: normalized } : { recovery_code: normalized });
      setMFA({ enabled: false, pending: false, recovery_codes_remaining: 0 }); setDisableProof(""); setRecoveryCodes([]); setEnrollment(null);
      setMessage("La double authentification a été désactivée.");
    } catch (caught) { setError(errorMessage(caught, "La preuve est invalide ou déjà utilisée.")); }
    finally { setBusy(""); }
  };

  return <section className="account-security">
    <header className="account-security__hero bg-white rounded-16 p-24"><span><Icon name="shield-tick" size={27}/></span><div><small>SÉCURITÉ DU COMPTE</small><h1>Appareils et authentification</h1><p>Protégez votre compte avec un second facteur et révoquez immédiatement les connexions que vous ne reconnaissez pas.</p></div></header>
    {message ? <div aria-live="polite" className="account-security__notice"><Icon name="tick-circle" size={18}/><span>{message}</span></div> : null}
    {error ? <div aria-live="assertive" className="account-security__notice is-error"><Icon name="close-circle" size={18}/><span>{error}</span></div> : null}
    <article className="account-security__mfa bg-white rounded-16 p-20">
      <header><span className={mfa.enabled ? "is-enabled" : ""}><Icon name="shield-security" size={23}/></span><div><h2>Double authentification</h2><p>Application TOTP compatible avec les outils d’authentification standards.</p></div><strong className={mfa.enabled ? "is-enabled" : ""}>{mfa.enabled ? "Activée" : enrollment ? "Configuration" : "Désactivée"}</strong></header>
      {!mfa.enabled && !enrollment ? <div className="account-security__mfa-action"><div><strong>Ajoutez une preuve indépendante de votre mot de passe</strong><small>À chaque nouvelle connexion, un code temporaire sera demandé avant de créer la session.</small></div><button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => void beginEnrollment()} type="button"><Icon name={busy === "mfa-enroll" ? "refresh-2" : "add-square"} size={18}/><span>{busy === "mfa-enroll" ? "Préparation…" : "Configurer"}</span></button></div> : null}
      {enrollment ? <div className="account-security__enrollment"><div className="account-security__qr">{qrImage ? <Image alt="QR code de configuration TOTP" height={190} src={qrImage} unoptimized width={190}/> : <Icon name="refresh-2" size={28}/>}</div><div><h3>1. Scannez le QR code</h3><p>Si le scan est impossible, saisissez cette clé manuellement. Elle ne sera plus affichée après confirmation.</p><code>{enrollment.secret}</code><h3>2. Confirmez le code</h3><div className="account-security__code-row"><input aria-label="Code TOTP à six chiffres" autoComplete="one-time-code" inputMode="numeric" maxLength={6} onChange={(event) => setCode(event.target.value.replace(/\D/g, "").slice(0, 6))} placeholder="000000" type="text" value={code}/><button className="btn btn-primary" disabled={Boolean(busy)} onClick={() => void confirmEnrollment()} type="button">{busy === "mfa-confirm" ? "Validation…" : "Activer"}</button></div></div></div> : null}
      {recoveryCodes.length ? <div className="account-security__recovery"><div><Icon name="key" size={22}/><div><h3>Codes de secours à usage unique</h3><p>Stockez-les hors ligne. Ils ne seront jamais réaffichés par la plateforme.</p></div></div><ul>{recoveryCodes.map((item) => <li key={item}><code>{item}</code></li>)}</ul><button className="btn btn-outline-primary" onClick={() => void copyRecoveryCodes()} type="button"><Icon name="document-copy" size={17}/>Copier les codes</button></div> : null}
      {mfa.enabled ? <div className="account-security__mfa-action account-security__mfa-action--enabled"><div><strong>{mfa.recovery_codes_remaining} code{mfa.recovery_codes_remaining > 1 ? "s" : ""} de secours disponible{mfa.recovery_codes_remaining > 1 ? "s" : ""}</strong><small>La désactivation exige un code actuel ou un code de secours et révoque les autres sessions.</small></div><div className="account-security__disable"><input aria-label="Code pour désactiver la MFA" autoComplete="one-time-code" maxLength={9} onChange={(event) => setDisableProof(event.target.value.toUpperCase())} placeholder="Code TOTP ou secours" value={disableProof}/><button className="account-security__revoke" disabled={Boolean(busy)} onClick={() => void disableMFA()} type="button"><Icon name="trash" size={17}/><span>{busy === "mfa-disable" ? "Désactivation…" : "Désactiver"}</span></button></div></div> : null}
    </article>
    <div className="account-security__section-heading"><div><Icon name="login-1" size={20}/><div><h2>Sessions actives</h2><p>{items.length} appareil{items.length > 1 ? "s" : ""} actuellement autorisé{items.length > 1 ? "s" : ""}</p></div></div></div>
    <div className="account-security__list">{items.map((item) => <article className="account-security__session bg-white rounded-16 p-16" key={item.public_id}><span className={item.current ? "is-current" : ""}><Icon name={item.current ? "shield-tick" : "login-1"} size={22}/></span><div><div><strong>{item.current ? "Session actuelle" : "Autre session active"}</strong>{item.current ? <em>Actuelle</em> : null}</div><p>Dernière activité : {formatDate(item.last_seen_at)}</p><small>Créée le {formatDate(item.created_at)} · expire le {formatDate(item.expires_at)}</small></div><button aria-label={`Déconnecter ${item.current ? "la session actuelle" : "cette session"}`} className={`account-security__revoke ${item.current ? "is-current" : ""}`} disabled={Boolean(busy)} onClick={() => void revoke(item)} title="Déconnecter" type="button"><Icon name={busy === item.public_id ? "refresh-2" : "trash"} size={18}/><span>{busy === item.public_id ? "Déconnexion…" : "Déconnecter"}</span></button></article>)}</div>
  </section>;
}

async function mutate<T>(path: string, method: "POST" | "DELETE", body?: Record<string, unknown>): Promise<T> {
  const response = await fetch(`/api/v3/auth/${path}`, { method, credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken() }, body: method === "POST" ? JSON.stringify(body ?? {}) : undefined, cache: "no-store" });
  const payload = await response.json() as Envelope<T>;
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "L’action n’a pas pu être exécutée.");
  return payload.data;
}
function errorMessage(error: unknown, fallback: string) { return error instanceof Error && error.message ? error.message : fallback; }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value)); }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
