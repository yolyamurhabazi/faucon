"use client";

import Image from "next/image";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useCallback, useEffect, useRef, useState, type ClipboardEvent, type FormEvent, type KeyboardEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import { usePlatformConfiguration } from "@/components/configuration/PlatformConfigurationProvider";

type AuthMode = "login" | "register" | "verification" | "forgot" | "reset" | "mfa";

const authEntryModes: Record<string, AuthMode> = {
  "/login": "login",
  "/register": "register",
  "/forget-password": "forgot",
  "/forgot-password": "forgot",
  "/verification": "verification",
};

interface Principal {
  id: string;
  display_name: string;
  verified: boolean;
}

interface APIEnvelope<T = unknown> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}

interface ChallengeReceipt {
  challenge_id: string;
  expires_at: string;
  message: string;
}

interface RegistrationReceipt {
  user: Principal;
  verification_required: boolean;
  challenge_id?: string;
  expires_at?: string;
}

interface LoginReceipt {
  user?: Principal;
  mfa_required?: boolean;
  challenge_id?: string;
  expires_at?: string;
}

const emptyCode = () => Array.from({ length: 6 }, () => "");

export function AuthModal() {
  const searchParams = useSearchParams();
  const initialChallenge = searchParams.get("challenge_id") ?? "";
  const initialToken = searchParams.get("token") ?? "";
  const initialMode = authModeFromQuery(searchParams.get("auth"), initialChallenge, initialToken);
  const [open, setOpen] = useState(initialMode !== null);
  const [mode, setMode] = useState<AuthMode>(initialMode ?? "login");
  const [identifier, setIdentifier] = useState(searchParams.get("email") ?? "");
  const [password, setPassword] = useState("");
  const [registrationName, setRegistrationName] = useState("");
  const [registrationPassword, setRegistrationPassword] = useState("");
  const [registrationConfirmation, setRegistrationConfirmation] = useState("");
  const [registrationType, setRegistrationType] = useState<"user" | "teacher" | "organization">("user");
  const [registrationTerms, setRegistrationTerms] = useState(false);
  const [newPassword, setNewPassword] = useState("");
  const [passwordConfirmation, setPasswordConfirmation] = useState("");
  const [challengeID, setChallengeID] = useState(initialChallenge);
  const [linkToken, setLinkToken] = useState(initialToken);
  const [code, setCode] = useState<string[]>(emptyCode);
  const [status, setStatus] = useState("");
  const [success, setSuccess] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [resendAfter, setResendAfter] = useState(0);
  const [showPassword, setShowPassword] = useState(false);
  const [mfaRecoveryMode, setMfaRecoveryMode] = useState(false);
  const [recoveryCode, setRecoveryCode] = useState("");
  const [returnURL, setReturnURL] = useState(() => safeRelativeReturnURL(searchParams.get("redirect")));
  const dialogRef = useRef<HTMLDivElement>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);

  const resetMessages = () => {
    setStatus("");
    setSuccess(false);
  };

  const clearSensitiveFields = useCallback(() => {
    setPassword("");
    setRegistrationPassword("");
    setRegistrationConfirmation("");
    setNewPassword("");
    setPasswordConfirmation("");
    setCode(emptyCode());
    setShowPassword(false);
    setMfaRecoveryMode(false);
    setRecoveryCode("");
  }, []);

  const focusActivePanel = useCallback(() => {
    requestAnimationFrame(() => dialogRef.current?.querySelector<HTMLElement>('.auth-access-form-panel[aria-hidden="false"] [data-auth-initial-focus]')?.focus());
  }, []);

  const switchMode = useCallback((nextMode: AuthMode) => {
    resetMessages();
    clearSensitiveFields();
    setMode(nextMode);
  }, [clearSensitiveFields]);

  const openModal = useCallback((nextMode: AuthMode = "login", redirect = window.location.pathname + window.location.search) => {
    previousFocusRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setReturnURL(safeReturnURL(redirect));
    setMode(nextMode);
    resetMessages();
    setOpen(true);
  }, []);

  const closeModal = useCallback(() => {
    setOpen(false);
    resetMessages();
    clearSensitiveFields();
    setChallengeID("");
    setLinkToken("");
    clearAuthQueryFromAddressBar();
    requestAnimationFrame(() => previousFocusRef.current?.focus());
  }, [clearSensitiveFields]);

  useEffect(() => {
    const onDocumentClick = (event: MouseEvent) => {
      if (!(event.target instanceof Element)) return;
      const anchor = event.target.closest<HTMLAnchorElement>('a[href]');
      if (!anchor || anchor.dataset.noReactAuth === "true" || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
      const target = new URL(anchor.href, window.location.href);
      const targetMode = target.origin === window.location.origin ? authEntryModes[normalizePathname(target.pathname)] : undefined;
      if (!targetMode) return;
      event.preventDefault();
      if (target.searchParams.get("email")) setIdentifier(target.searchParams.get("email") ?? "");
      openModal(targetMode, target.searchParams.get("redirect") ?? currentReturnURL());
    };
    const onOpen = (event: Event) => {
      const detail = (event as CustomEvent<{ mode?: AuthMode; redirect?: string }>).detail;
      openModal(detail?.mode ?? "login", detail?.redirect);
    };
    document.addEventListener("click", onDocumentClick);
    window.addEventListener("auth:open", onOpen);
    return () => {
      document.removeEventListener("click", onDocumentClick);
      window.removeEventListener("auth:open", onOpen);
    };
  }, [openModal]);

  useEffect(() => {
    if (initialChallenge || initialToken) clearConsumedChallengeFromAddressBar();
  }, [initialChallenge, initialToken]);

  useEffect(() => {
    document.body.classList.toggle("auth-access-modal-open", open);
    if (open) focusActivePanel();
    return () => document.body.classList.remove("auth-access-modal-open");
  }, [focusActivePanel, open, mode]);

  useEffect(() => {
    if (resendAfter <= 0) return;
    const timer = window.setInterval(() => setResendAfter((value) => Math.max(0, value - 1)), 1_000);
    return () => window.clearInterval(timer);
  }, [resendAfter]);

  const handleDialogKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === "Escape") {
      event.preventDefault();
      closeModal();
      return;
    }
    if (event.key !== "Tab" || !dialogRef.current) return;
    const focusable = Array.from(dialogRef.current.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], input:not([disabled]), [tabindex]:not([tabindex="-1"])'))
      .filter((element) => !element.closest("[inert]"));
    if (focusable.length === 0) return;
    const first = focusable[0];
    const last = focusable[focusable.length - 1];
    if (event.shiftKey && document.activeElement === first) {
      event.preventDefault();
      last.focus();
    } else if (!event.shiftKey && document.activeElement === last) {
      event.preventDefault();
      first.focus();
    }
  };

  const login = async (event: FormEvent) => {
    event.preventDefault();
    if (!identifier.trim() || !password) return showError("Saisissez votre adresse e-mail et votre mot de passe.");
    setSubmitting(true);
    resetMessages();
    const response = await authRequest<LoginReceipt>("login", { identifier, password });
    setSubmitting(false);
    if (!response.success || !response.data) return showError(apiMessage(response, "Identifiants incorrects."));
    setPassword("");
    if (response.data.mfa_required && response.data.challenge_id) {
      setChallengeID(response.data.challenge_id);
      setCode(emptyCode());
      switchMode("mfa");
      setStatus("Saisissez le code à six chiffres de votre application d’authentification.");
      setSuccess(true);
      return;
    }
    if (!response.data.user) return showError("La réponse de connexion est incomplète.");
    if (!response.data.user.verified) {
      const receipt = await requestChallenge("email/request");
      if (!receipt) return;
      setCode(emptyCode());
      switchMode("verification");
      setStatus("Saisissez le code reçu ou utilisez le lien sécurisé dans votre e-mail.");
      setSuccess(true);
      return;
    }
    finishAuthentication(response.data.user);
  };

  const verifyMFA = async (event: FormEvent) => {
    event.preventDefault();
    if (!challengeID) return showError("La demande de connexion a expiré. Recommencez.");
    const completeCode = code.join("");
    if (!mfaRecoveryMode && !/^\d{6}$/.test(completeCode)) return showError("Saisissez les six chiffres affichés par votre application.");
    if (mfaRecoveryMode && recoveryCode.replace(/[\s-]/g, "").length !== 8) return showError("Saisissez un code de secours valide.");
    setSubmitting(true);
    resetMessages();
    const response = await authRequest<{ user: Principal }>("mfa/login", {
      challenge_id: challengeID,
      ...(mfaRecoveryMode ? { recovery_code: recoveryCode } : { code: completeCode }),
    });
    setSubmitting(false);
    if (!response.success || !response.data?.user) return showError(apiMessage(response, "Code invalide ou expiré."));
    setCode(emptyCode());
    setRecoveryCode("");
    finishAuthentication(response.data.user);
  };

  const register = async (event: FormEvent) => {
    event.preventDefault();
    if (registrationName.trim().length < 3) return showError("Saisissez votre nom complet.");
    if (!identifier.trim()) return showError("Saisissez votre adresse e-mail.");
    if (new TextEncoder().encode(registrationPassword).byteLength < 8) return showError("Le mot de passe doit contenir au moins huit caractères.");
    if (registrationPassword !== registrationConfirmation) return showError("Les deux mots de passe ne correspondent pas.");
    if (!registrationTerms) return showError("Vous devez accepter les conditions d’utilisation.");
    setSubmitting(true);
    resetMessages();
    const response = await authRequest<RegistrationReceipt>("register", {
      display_name: registrationName,
      email: identifier,
      password: registrationPassword,
      password_confirmation: registrationConfirmation,
      account_type: registrationType,
      locale: document.documentElement.lang || "fr",
      timezone: Intl.DateTimeFormat().resolvedOptions().timeZone || "UTC",
      terms_accepted: registrationTerms,
    });
    setSubmitting(false);
    if (!response.success || !response.data?.user) return showError(apiMessage(response, "Impossible de créer le compte avec ces informations."));
    setRegistrationPassword("");
    setRegistrationConfirmation("");
    if (!response.data.verification_required) {
      finishAuthentication(response.data.user);
      return;
    }
    if (!response.data.challenge_id) return showError("Le compte a été créé. Reconnectez-vous pour demander un nouveau code.");
    setChallengeID(response.data.challenge_id);
    setLinkToken("");
    setCode(emptyCode());
    setResendAfter(60);
    switchMode("verification");
    setStatus("Votre compte est créé. Saisissez maintenant le code reçu par e-mail.");
    setSuccess(true);
  };

  const requestChallenge = async (path: "email/request" | "password/forgot") => {
    setSubmitting(true);
    resetMessages();
    const response = await authRequest<ChallengeReceipt>(path, { identifier });
    setSubmitting(false);
    if (!response.success || !response.data?.challenge_id) {
      showError(apiMessage(response, "Impossible d’envoyer le code pour le moment."));
      return null;
    }
    setChallengeID(response.data.challenge_id);
    setLinkToken("");
    setResendAfter(60);
    setStatus("Le code et le lien sécurisé ont été envoyés si le compte est éligible.");
    setSuccess(true);
    return response.data;
  };

  const forgotPassword = async (event: FormEvent) => {
    event.preventDefault();
    if (!identifier.trim()) return showError("Saisissez votre adresse e-mail.");
    const receipt = await requestChallenge("password/forgot");
    if (!receipt) return;
    setCode(emptyCode());
    switchMode("reset");
    setStatus("Saisissez le code reçu et choisissez votre nouveau mot de passe.");
    setSuccess(true);
  };

  const verifyEmail = async (event: FormEvent) => {
    event.preventDefault();
    if (!challengeID) {
      if (!identifier.trim()) return showError("Saisissez votre adresse e-mail pour recevoir un code.");
      await requestChallenge("email/request");
      return;
    }
    const proof = challengeProof();
    if (!proof) return showError("Saisissez les six chiffres du code reçu.");
    setSubmitting(true);
    resetMessages();
    const response = await authRequest<{ email_verified: boolean }>("email/verify", proof);
    setSubmitting(false);
    if (!response.success) return showError(apiMessage(response, "Ce code est invalide ou expiré."));
    const session = await authRequest<Principal>("me");
    if (session.success && session.data) {
      finishAuthentication(session.data);
      return;
    }
    setChallengeID("");
    setLinkToken("");
    setCode(emptyCode());
    switchMode("login");
    setStatus("Votre adresse e-mail est confirmée. Connectez-vous pour continuer.");
    setSuccess(true);
  };

  const resetPassword = async (event: FormEvent) => {
    event.preventDefault();
    const proof = challengeProof();
    if (!proof) return showError("Saisissez les six chiffres du code reçu.");
    if (newPassword.length < 8) return showError("Le mot de passe doit contenir au moins huit caractères.");
    if (newPassword !== passwordConfirmation) return showError("Les deux mots de passe ne correspondent pas.");
    setSubmitting(true);
    resetMessages();
    const response = await authRequest<{ password_reset: boolean }>("password/reset", { ...proof, new_password: newPassword });
    setSubmitting(false);
    if (!response.success) return showError(apiMessage(response, "Ce code est invalide ou expiré."));
    setNewPassword("");
    setPasswordConfirmation("");
    setCode(emptyCode());
    setLinkToken("");
    switchMode("login");
    setStatus("Mot de passe modifié. Vous pouvez maintenant vous connecter.");
    setSuccess(true);
  };

  const challengeProof = () => {
    if (!challengeID) return null;
    if (linkToken) return { challenge_id: challengeID, token: linkToken };
    const completeCode = code.join("");
    return /^\d{6}$/.test(completeCode) ? { challenge_id: challengeID, code: completeCode } : null;
  };

  const finishAuthentication = (user?: Principal) => {
    window.dispatchEvent(new CustomEvent("identity:authenticated", { detail: user }));
    closeModal();
    const destination = safeReturnURL(returnURL);
    window.location.assign(destination);
  };

  const showError = (message: string) => {
    setStatus(message);
    setSuccess(false);
  };

  const setCodeDigit = (index: number, value: string, input: HTMLInputElement) => {
    const digit = value.replace(/\D/g, "").slice(-1);
    setCode((current) => current.map((entry, position) => position === index ? digit : entry));
    if (digit && index < 5) (input.nextElementSibling as HTMLInputElement | null)?.focus();
  };

  const handleCodeKeyDown = (index: number, event: KeyboardEvent<HTMLInputElement>) => {
    const previous = event.currentTarget.previousElementSibling as HTMLInputElement | null;
    const next = event.currentTarget.nextElementSibling as HTMLInputElement | null;
    if (event.key === "Backspace" && !code[index] && index > 0) previous?.focus();
    if (event.key === "ArrowLeft" && index > 0) previous?.focus();
    if (event.key === "ArrowRight" && index < 5) next?.focus();
  };

  const pasteCode = (event: ClipboardEvent<HTMLInputElement>) => {
    const digits = event.clipboardData.getData("text").replace(/\D/g, "").slice(0, 6).split("");
    if (digits.length === 0) return;
    event.preventDefault();
    setCode(Array.from({ length: 6 }, (_, index) => digits[index] ?? ""));
    const fields = event.currentTarget.parentElement?.querySelectorAll<HTMLInputElement>("input");
    fields?.[Math.min(digits.length, 6) - 1]?.focus();
  };

  return (
    <div aria-hidden={!open} className={`auth-access-modal ${open ? "is-open" : ""}`} data-mode={mode} inert={open ? undefined : true}>
      <button aria-label="Fermer" className="auth-access-modal__backdrop" onClick={closeModal} tabIndex={open ? 0 : -1} type="button" />
      <div aria-label="Accès sécurisé" aria-modal="true" className="auth-access-modal__dialog" onKeyDown={handleDialogKeyDown} ref={dialogRef} role="dialog">
        <button aria-label="Fermer" className="auth-access-modal__close" onClick={closeModal} type="button"><Icon name="close-circle" size={24} /></button>
        <div className="auth-access-card">
          <AuthBrandPanel />
          <div className="auth-access-card__form auth-access-card__form--sliding">
            <div className="auth-access-forms-viewport">
              <div className="auth-access-forms-track">
                <AuthPanel active={mode === "login"}><LoginPanel identifier={identifier} onIdentifier={setIdentifier} onMode={switchMode} onPassword={setPassword} onSubmit={login} onTogglePassword={() => setShowPassword((value) => !value)} password={password} showPassword={showPassword} status={status} submitting={submitting} success={success} /></AuthPanel>
                <AuthPanel active={mode === "register"}><RegistrationPanel accountType={registrationType} confirmation={registrationConfirmation} email={identifier} fullName={registrationName} onAccountType={setRegistrationType} onConfirmation={setRegistrationConfirmation} onEmail={setIdentifier} onFullName={setRegistrationName} onMode={switchMode} onPassword={setRegistrationPassword} onSubmit={register} onTerms={setRegistrationTerms} password={registrationPassword} status={status} submitting={submitting} success={success} terms={registrationTerms} /></AuthPanel>
                <AuthPanel active={mode === "verification"}><ChallengePanel challengeID={challengeID} code={code} identifier={identifier} linkToken={linkToken} mode="verification" onCode={setCodeDigit} onIdentifier={setIdentifier} onKeyDown={handleCodeKeyDown} onMode={switchMode} onPaste={pasteCode} onResend={() => void requestChallenge("email/request")} onSubmit={verifyEmail} resendAfter={resendAfter} status={status} success={success} submitting={submitting} /></AuthPanel>
                <AuthPanel active={mode === "forgot"}><ForgotPanel identifier={identifier} onIdentifier={setIdentifier} onMode={switchMode} onSubmit={forgotPassword} status={status} success={success} submitting={submitting} /></AuthPanel>
                <AuthPanel active={mode === "reset"}><ResetPanel code={code} linkToken={linkToken} newPassword={newPassword} onCode={setCodeDigit} onConfirmation={setPasswordConfirmation} onKeyDown={handleCodeKeyDown} onMode={switchMode} onNewPassword={setNewPassword} onPaste={pasteCode} onSubmit={resetPassword} passwordConfirmation={passwordConfirmation} status={status} success={success} submitting={submitting} /></AuthPanel>
                <AuthPanel active={mode === "mfa"}><MFAPanel code={code} onCode={setCodeDigit} onKeyDown={handleCodeKeyDown} onMode={switchMode} onPaste={pasteCode} onRecoveryCode={setRecoveryCode} onRecoveryMode={setMfaRecoveryMode} onSubmit={verifyMFA} recoveryCode={recoveryCode} recoveryMode={mfaRecoveryMode} status={status} success={success} submitting={submitting} /></AuthPanel>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function AuthPanel({ active, children }: { active: boolean; children: React.ReactNode }) {
  return <section aria-hidden={!active} className="auth-access-form-panel" inert={active ? undefined : true}>{children}</section>;
}

function AuthBrandPanel() {
  const platform = usePlatformConfiguration();
  const logo = platform.brand.logo || "/assets/brand/faucon-tech-logo.png";
  return (
    <aside className="auth-access-card__brand">
      <Link aria-label={platform.brand.name} className="auth-access-brand-logo" href="/"><Image alt={platform.brand.name} height={102} src={logo} width={132} /></Link>
      <div className="auth-access-brand-copy"><span><Icon name="shield-tick" size={18} /> Accès sécurisé</span><h2>Bienvenue</h2><p>Retrouvez vos cours, vos recherches et toutes vos opportunités professionnelles dans un espace unique.</p></div>
      <small>© {new Date().getFullYear()} {platform.brand.name}</small>
    </aside>
  );
}

interface LoginPanelProps {
  identifier: string; password: string; showPassword: boolean; status: string; submitting: boolean; success: boolean;
  onIdentifier: (value: string) => void; onMode: (mode: AuthMode) => void; onPassword: (value: string) => void; onSubmit: (event: FormEvent) => void; onTogglePassword: () => void;
}

function LoginPanel(props: LoginPanelProps) {
  return <div className="auth-access-form-shell"><div className="auth-access-form-heading"><span className="auth-access-form-eyebrow">Accès sécurisé</span><h1 tabIndex={-1}>Connexion</h1><p>Connectez-vous pour continuer sur votre espace.</p></div><form className="auth-access-form" onSubmit={props.onSubmit}><div className="form-group"><label className="form-group-label" htmlFor="next-login-identifier">E-mail professionnel</label><input autoComplete="username" className="form-control" data-auth-initial-focus id="next-login-identifier" inputMode="email" onChange={(event) => props.onIdentifier(event.target.value)} type="text" value={props.identifier} /></div><div className="form-group auth-access-password"><label className="form-group-label" htmlFor="next-login-password">Mot de passe</label><input autoComplete="current-password" className="form-control" id="next-login-password" onChange={(event) => props.onPassword(event.target.value)} type={props.showPassword ? "text" : "password"} value={props.password} /><button aria-label={props.showPassword ? "Masquer le mot de passe" : "Afficher le mot de passe"} className="password-input-visibility" onClick={props.onTogglePassword} type="button"><Icon name={props.showPassword ? "eye-slash" : "eye"} size={22} /></button></div><div className="auth-access-form-meta"><button className="btn-transparent text-primary" onClick={() => props.onMode("forgot")} type="button">Mot de passe oublié ?</button></div><Status message={props.status} success={props.success} /><button className="btn btn-primary btn-lg btn-block auth-access-submit" disabled={props.submitting} type="submit"><Icon name="login-1" size={20} /><span>{props.submitting ? "Connexion…" : "Se connecter"}</span></button></form><div className="auth-access-switch"><span>Pas encore de compte ?</span><button className="btn-transparent text-primary" onClick={() => props.onMode("register")} type="button">Créer un compte</button></div></div>;
}

interface RegistrationPanelProps {
  accountType: "user" | "teacher" | "organization";
  confirmation: string;
  email: string;
  fullName: string;
  password: string;
  status: string;
  submitting: boolean;
  success: boolean;
  terms: boolean;
  onAccountType: (value: "user" | "teacher" | "organization") => void;
  onConfirmation: (value: string) => void;
  onEmail: (value: string) => void;
  onFullName: (value: string) => void;
  onMode: (mode: AuthMode) => void;
  onPassword: (value: string) => void;
  onSubmit: (event: FormEvent) => void;
  onTerms: (value: boolean) => void;
}

function RegistrationPanel(props: RegistrationPanelProps) {
  return <div className="auth-access-form-shell"><div className="auth-access-form-heading"><span className="auth-access-form-eyebrow">Création de compte</span><h1 tabIndex={-1}>Inscription</h1><p>Créez votre espace puis confirmez votre e-mail sans quitter cette fenêtre.</p></div><form className="auth-access-form" onSubmit={props.onSubmit}><div className="auth-access-methods auth-access-methods--roles" role="radiogroup" aria-label="Type de compte">{([['user', 'Apprenant'], ['teacher', 'Formateur'], ['organization', 'Organisation']] as const).map(([value, label]) => <div className="auth-register-method-item" key={value}><input checked={props.accountType === value} id={`next-register-role-${value}`} name="account_type" onChange={() => props.onAccountType(value)} type="radio" value={value} /><label htmlFor={`next-register-role-${value}`}>{label}</label></div>)}</div><div className="auth-access-register-grid"><div className="form-group"><label className="form-group-label" htmlFor="next-register-name">Nom complet</label><input autoComplete="name" className="form-control" data-auth-initial-focus id="next-register-name" maxLength={120} onChange={(event) => props.onFullName(event.target.value)} type="text" value={props.fullName} /></div><div className="form-group"><label className="form-group-label" htmlFor="next-register-email">E-mail professionnel</label><input autoComplete="email" className="form-control" id="next-register-email" inputMode="email" maxLength={254} onChange={(event) => props.onEmail(event.target.value)} type="email" value={props.email} /></div><div className="form-group"><label className="form-group-label" htmlFor="next-register-password">Mot de passe</label><input autoComplete="new-password" className="form-control" id="next-register-password" maxLength={72} minLength={8} onChange={(event) => props.onPassword(event.target.value)} type="password" value={props.password} /></div><div className="form-group"><label className="form-group-label" htmlFor="next-register-confirmation">Confirmer le mot de passe</label><input autoComplete="new-password" className="form-control" id="next-register-confirmation" maxLength={72} minLength={8} onChange={(event) => props.onConfirmation(event.target.value)} type="password" value={props.confirmation} /></div></div><div className="custom-control custom-checkbox auth-access-terms"><input checked={props.terms} className="custom-control-input" id="next-register-terms" onChange={(event) => props.onTerms(event.target.checked)} type="checkbox" /><label className="custom-control__label cursor-pointer" htmlFor="next-register-terms">J’accepte les <a data-no-react-auth="true" href="/pages/terms" rel="noreferrer" target="_blank">conditions d’utilisation et la politique de confidentialité</a>.</label></div><Status message={props.status} success={props.success} /><button className="btn btn-primary btn-lg btn-block auth-access-submit" disabled={props.submitting} type="submit"><Icon name="user-add" size={20} /><span>{props.submitting ? "Création…" : "Créer mon compte"}</span></button></form><div className="auth-access-switch"><span>Vous avez déjà un compte ?</span><button className="btn-transparent text-primary" onClick={() => props.onMode("login")} type="button">Se connecter</button></div></div>;
}

interface ChallengePanelProps {
  challengeID: string; code: string[]; identifier: string; linkToken: string; mode: "verification"; resendAfter: number; status: string; success: boolean; submitting: boolean;
  onCode: (index: number, value: string, input: HTMLInputElement) => void; onIdentifier: (value: string) => void; onKeyDown: (index: number, event: KeyboardEvent<HTMLInputElement>) => void; onMode: (mode: AuthMode) => void; onPaste: (event: ClipboardEvent<HTMLInputElement>) => void; onResend: () => void; onSubmit: (event: FormEvent) => void;
}

function ChallengePanel(props: ChallengePanelProps) {
  const awaitingChallenge = !props.challengeID;
  return <div className="auth-access-form-shell auth-verification"><VerificationSteps /><div className="auth-verification-hero"><span className="auth-verification-hero__icon"><Icon name="shield-tick" size={32} /></span><div className="auth-access-form-heading"><span className="auth-access-form-eyebrow">Accès sécurisé</span><h1 tabIndex={-1}>Vérification de l’e-mail</h1><p>{awaitingChallenge ? "Indiquez votre adresse pour recevoir un code de confirmation." : "Utilisez le code reçu ou le lien sécurisé dans votre e-mail."}</p></div></div>{!awaitingChallenge && props.identifier ? <div className="auth-verification-destination"><Icon name="send-2" size={21} /><div><small>Code envoyé à</small><strong>{maskIdentifier(props.identifier)}</strong></div></div> : null}<form className="auth-access-form auth-verification-form" onSubmit={props.onSubmit}>{awaitingChallenge ? <div className="form-group"><label className="form-group-label" htmlFor="next-verification-email">E-mail professionnel</label><input autoComplete="email" className="form-control" data-auth-initial-focus id="next-verification-email" inputMode="email" onChange={(event) => props.onIdentifier(event.target.value)} type="email" value={props.identifier} /></div> : props.linkToken ? <div className="auth-recovery-notice"><Icon name="shield-tick" size={20} /><span>Lien sécurisé détecté. Cliquez sur vérifier pour confirmer votre adresse.</span></div> : <CodeFields {...props} />}<Status message={props.status} success={props.success} /><button className="btn btn-primary btn-lg btn-block auth-access-submit" disabled={props.submitting} type="submit"><Icon name={awaitingChallenge ? "sms" : "shield-tick"} size={20} /><span>{props.submitting ? "Traitement…" : awaitingChallenge ? "Envoyer le code" : "Vérifier"}</span></button></form>{!awaitingChallenge ? <div className="auth-verification-resend"><span>Vous n’avez pas reçu le code ?</span><button className="btn-transparent" disabled={props.resendAfter > 0 || props.submitting || !props.identifier} onClick={props.onResend} type="button"><Icon name="refresh-2" size={17} /><span>Renvoyer le code</span></button><small>{props.resendAfter > 0 ? `Nouvel envoi possible dans ${props.resendAfter} s` : ""}</small></div> : null}<div className="auth-access-switch"><button className="btn-transparent text-primary" onClick={() => props.onMode("login")} type="button">Retour à la connexion</button></div></div>;
}

interface MFAPanelProps {
  code: string[]; recoveryCode: string; recoveryMode: boolean; status: string; success: boolean; submitting: boolean;
  onCode: (index: number, value: string, input: HTMLInputElement) => void; onKeyDown: (index: number, event: KeyboardEvent<HTMLInputElement>) => void; onMode: (mode: AuthMode) => void; onPaste: (event: ClipboardEvent<HTMLInputElement>) => void; onRecoveryCode: (value: string) => void; onRecoveryMode: (value: boolean) => void; onSubmit: (event: FormEvent) => void;
}

function MFAPanel(props: MFAPanelProps) {
  return <div className="auth-access-form-shell auth-verification"><div className="auth-verification-hero"><span className="auth-verification-hero__icon"><Icon name="shield-security" size={32} /></span><div className="auth-access-form-heading"><span className="auth-access-form-eyebrow">Double authentification</span><h1 tabIndex={-1}>Confirmez votre identité</h1><p>Cette étape protège votre compte même si votre mot de passe est compromis.</p></div></div><form className="auth-access-form auth-verification-form" onSubmit={props.onSubmit}>{props.recoveryMode ? <div className="form-group"><label className="form-group-label" htmlFor="next-mfa-recovery">Code de secours</label><input autoComplete="one-time-code" className="form-control auth-mfa-recovery-input" data-auth-initial-focus id="next-mfa-recovery" maxLength={9} onChange={(event) => props.onRecoveryCode(event.target.value.toUpperCase())} placeholder="ABCD-EFGH" type="text" value={props.recoveryCode} /></div> : <CodeFields code={props.code} onCode={props.onCode} onKeyDown={props.onKeyDown} onPaste={props.onPaste} />}<Status message={props.status} success={props.success} /><button className="btn btn-primary btn-lg btn-block auth-access-submit" disabled={props.submitting} type="submit"><Icon name="shield-tick" size={20} /><span>{props.submitting ? "Vérification…" : "Continuer"}</span></button></form><div className="auth-access-switch"><button className="btn-transparent text-primary" onClick={() => props.onRecoveryMode(!props.recoveryMode)} type="button">{props.recoveryMode ? "Utiliser l’application d’authentification" : "Utiliser un code de secours"}</button><button className="btn-transparent text-gray-500" onClick={() => props.onMode("login")} type="button">Annuler</button></div></div>;
}

function ForgotPanel({ identifier, onIdentifier, onMode, onSubmit, status, success, submitting }: { identifier: string; onIdentifier: (value: string) => void; onMode: (mode: AuthMode) => void; onSubmit: (event: FormEvent) => void; status: string; success: boolean; submitting: boolean }) {
  return <div className="auth-access-form-shell"><div className="auth-verification-hero auth-recovery-hero"><span className="auth-verification-hero__icon"><Icon name="key" size={30} /></span><div className="auth-access-form-heading"><span className="auth-access-form-eyebrow">Accès sécurisé</span><h1>Mot de passe oublié</h1><p>Recevez un code et un lien sécurisé pour restaurer votre accès.</p></div></div><div className="auth-recovery-notice"><Icon name="shield-tick" size={20} /><span>La réponse ne révélera jamais si une adresse est inscrite.</span></div><form className="auth-access-form" onSubmit={onSubmit}><div className="form-group"><label className="form-group-label" htmlFor="next-forgot-email">E-mail professionnel</label><input autoComplete="email" className="form-control" data-auth-initial-focus id="next-forgot-email" onChange={(event) => onIdentifier(event.target.value)} type="email" value={identifier} /></div><Status message={status} success={success} /><button className="btn btn-primary btn-lg btn-block auth-access-submit" disabled={submitting} type="submit"><Icon name="sms" size={20} /><span>{submitting ? "Envoi…" : "Envoyer le code"}</span></button></form><div className="auth-access-switch"><button className="btn-transparent text-primary" onClick={() => onMode("login")} type="button">Retour à la connexion</button></div></div>;
}

interface ResetPanelProps {
  code: string[]; linkToken: string; newPassword: string; passwordConfirmation: string; status: string; success: boolean; submitting: boolean;
  onCode: (index: number, value: string, input: HTMLInputElement) => void; onConfirmation: (value: string) => void; onKeyDown: (index: number, event: KeyboardEvent<HTMLInputElement>) => void; onMode: (mode: AuthMode) => void; onNewPassword: (value: string) => void; onPaste: (event: ClipboardEvent<HTMLInputElement>) => void; onSubmit: (event: FormEvent) => void;
}

function ResetPanel(props: ResetPanelProps) {
  return <div className="auth-access-form-shell auth-verification"><div className="auth-verification-hero auth-recovery-hero"><span className="auth-verification-hero__icon"><Icon name="key" size={30} /></span><div className="auth-access-form-heading"><span className="auth-access-form-eyebrow">Accès sécurisé</span><h1>Nouveau mot de passe</h1><p>Confirmez le code reçu puis choisissez un mot de passe robuste.</p></div></div><form className="auth-access-form" onSubmit={props.onSubmit}>{props.linkToken ? <div className="auth-recovery-notice"><Icon name="shield-tick" size={20} /><span>Lien sécurisé détecté. Choisissez votre nouveau mot de passe.</span></div> : <CodeFields code={props.code} onCode={props.onCode} onKeyDown={props.onKeyDown} onPaste={props.onPaste} />}<div className="form-group"><label className="form-group-label" htmlFor="next-reset-password">Nouveau mot de passe</label><input autoComplete="new-password" className="form-control" data-auth-initial-focus={props.linkToken ? "true" : undefined} id="next-reset-password" minLength={8} onChange={(event) => props.onNewPassword(event.target.value)} type="password" value={props.newPassword} /></div><div className="form-group"><label className="form-group-label" htmlFor="next-reset-confirmation">Confirmer le mot de passe</label><input autoComplete="new-password" className="form-control" id="next-reset-confirmation" minLength={8} onChange={(event) => props.onConfirmation(event.target.value)} type="password" value={props.passwordConfirmation} /></div><Status message={props.status} success={props.success} /><button className="btn btn-primary btn-lg btn-block auth-access-submit" disabled={props.submitting} type="submit"><Icon name="shield-tick" size={20} /><span>{props.submitting ? "Mise à jour…" : "Modifier le mot de passe"}</span></button></form><div className="auth-access-switch"><button className="btn-transparent text-primary" onClick={() => props.onMode("login")} type="button">Retour à la connexion</button></div></div>;
}

function CodeFields(props: Pick<ChallengePanelProps, "code" | "onCode" | "onKeyDown" | "onPaste">) {
  return <fieldset className="auth-verification-fieldset"><legend>Code de confirmation</legend><p>Saisissez les six chiffres du message reçu.</p><div aria-label="Code de confirmation à six chiffres" className="auth-verification-code auth-verification-code--six" role="group">{props.code.map((digit, index) => <input aria-label={`Chiffre ${index + 1}`} autoComplete={index === 0 ? "one-time-code" : "off"} className={`auth-verification-code-field ${digit ? "is-filled" : ""}`} data-auth-initial-focus={index === 0 ? "true" : undefined} inputMode="numeric" key={index} maxLength={1} onChange={(event) => props.onCode(index, event.target.value, event.currentTarget)} onKeyDown={(event) => props.onKeyDown(index, event)} onPaste={props.onPaste} pattern="[0-9]*" type="text" value={digit} />)}</div></fieldset>;
}

function VerificationSteps() {
  return <nav aria-label="Progression" className="auth-verification-steps"><span className="is-complete"><i>1</i>Compte</span><span className="is-complete"><i>2</i>Détails</span><span aria-current="step" className="is-current"><i>3</i>Vérification</span></nav>;
}

function Status({ message, success }: { message: string; success: boolean }) {
  return <div aria-live="polite" className={`auth-access-form-status ${success ? "is-success" : ""}`} role="status">{message}</div>;
}

async function authRequest<T>(path: string, body?: Record<string, unknown>): Promise<APIEnvelope<T>> {
  try {
    const response = await fetch(`/api/v3/auth/${path}`, {
      method: body ? "POST" : "GET",
      credentials: "same-origin",
      headers: body ? { "Content-Type": "application/json" } : { Accept: "application/json" },
      body: body ? JSON.stringify(body) : undefined,
      cache: "no-store",
    });
    return await response.json() as APIEnvelope<T>;
  } catch {
    return { success: false, error: { code: "network_error", message: "Le service d’authentification est temporairement indisponible." } };
  }
}

function apiMessage(response: APIEnvelope, fallback: string) {
  if (response.error?.code === "too_many_attempts") return "Trop de tentatives. Réessayez plus tard.";
  if (response.error?.code === "service_unavailable") return "Le service d’authentification est temporairement indisponible.";
  if (response.error?.code === "invalid_or_expired_challenge") return "Ce code ou ce lien est invalide ou expiré.";
  if (response.error?.code === "password_policy") return "Le mot de passe doit contenir au moins huit caractères.";
  if (response.error?.code === "registration_conflict") return "Un compte utilise déjà cette adresse. Connectez-vous ou réinitialisez votre mot de passe.";
  if (response.error?.code === "registration_invalid") return "Vérifiez les informations du formulaire et réessayez.";
  return response.error?.message && response.error.code !== "invalid_credentials" ? response.error.message : fallback;
}

function safeReturnURL(value?: string) {
  if (!value) return "/";
  try {
    const parsed = new URL(value, window.location.origin);
    return parsed.origin === window.location.origin && !parsed.pathname.startsWith("//") ? parsed.pathname + parsed.search + parsed.hash : "/";
  } catch {
    return "/";
  }
}

function safeRelativeReturnURL(value: string | null) {
  if (!value || !value.startsWith("/") || value.startsWith("//")) return "/";
  return value;
}

function authModeFromQuery(value: string | null, challenge: string, token: string): AuthMode | null {
  if (value === "login" || value === "register" || value === "forgot" || value === "verification") return value;
  if ((value === "reset" || value === "password-reset") && challenge && token) return "reset";
  if (value === "reset" || value === "password-reset") return "forgot";
  return null;
}

function normalizePathname(value: string) {
  if (value === "/") return value;
  return value.replace(/\/+$/, "");
}

function currentReturnURL() {
  const query = new URLSearchParams(window.location.search);
  if (query.has("auth")) return query.get("redirect") ?? "/";
  return window.location.pathname + window.location.search + window.location.hash;
}

function clearAuthQueryFromAddressBar() {
  const url = new URL(window.location.href);
  if (!url.searchParams.has("auth")) return;
  for (const key of ["auth", "challenge_id", "token", "redirect", "email"]) url.searchParams.delete(key);
  const next = `${url.pathname}${url.search}${url.hash}`;
  window.history.replaceState(window.history.state, "", next || "/");
}

function clearConsumedChallengeFromAddressBar() {
  const url = new URL(window.location.href);
  url.searchParams.delete("challenge_id");
  url.searchParams.delete("token");
  window.history.replaceState(window.history.state, "", `${url.pathname}${url.search}${url.hash}`);
}

function maskIdentifier(value: string) {
  const [local, domain] = value.split("@");
  if (!domain) return value.length > 4 ? `${value.slice(0, 2)}•••${value.slice(-2)}` : "••••";
  return `${local.slice(0, 2)}${"•".repeat(Math.max(2, Math.min(6, local.length - 2)))}@${domain}`;
}
