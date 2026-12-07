"use client";

import { type FormEvent, type ReactNode, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface ContactFormProps { initialToken: string }
interface ContactFields { name: string; email: string; phone: string; subject: string; message: string }
interface ContactResponse {
  success?: boolean;
  data?: { public_id: string; reused: boolean };
  error?: { message?: string; fields?: Partial<Record<keyof ContactFields, string>> };
}

const emptyFields: ContactFields = { name: "", email: "", phone: "", subject: "", message: "" };

export function ContactForm({ initialToken }: ContactFormProps) {
  const [fields, setFields] = useState<ContactFields>(emptyFields);
  const [formToken, setFormToken] = useState(initialToken);
  const [errors, setErrors] = useState<Partial<Record<keyof ContactFields, string>>>({});
  const [notice, setNotice] = useState("");
  const [failure, setFailure] = useState("");
  const [sending, setSending] = useState(false);
  const requestID = useRef(crypto.randomUUID());
  const honeypot = useRef<HTMLInputElement>(null);

  const update = (field: keyof ContactFields, value: string) => {
    setFields((current) => ({ ...current, [field]: value }));
    setErrors((current) => ({ ...current, [field]: undefined }));
  };

  const submit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (sending) return;
    setSending(true);
    setNotice("");
    setFailure("");
    try {
      const response = await fetch("/api/v3/contact", {
        method: "POST",
        credentials: "same-origin",
        headers: { Accept: "application/json", "Content-Type": "application/json", "Idempotency-Key": requestID.current },
        body: JSON.stringify({ ...fields, form_token: formToken, website: honeypot.current?.value ?? "" }),
      });
      const payload = (await response.json()) as ContactResponse;
      if (!response.ok || !payload.success) {
        setErrors(payload.error?.fields ?? {});
        throw new Error(payload.error?.message ?? "Votre message n’a pas pu être envoyé.");
      }
      setFields(emptyFields);
      setErrors({});
      setNotice("Votre message a bien été transmis. Notre équipe vous répondra dès que possible.");
      requestID.current = crypto.randomUUID();
      const refreshed = await fetch("/api/v3/contact", { cache: "no-store", headers: { Accept: "application/json" } });
      if (refreshed.ok) {
        const freshPayload = (await refreshed.json()) as { data?: { form_token?: string } };
        if (freshPayload.data?.form_token) setFormToken(freshPayload.data.form_token);
      }
    } catch (error) {
      setFailure(error instanceof Error ? error.message : "Votre message n’a pas pu être envoyé.");
    } finally {
      setSending(false);
    }
  };

  return <div>
    <h5 className="font-16 font-weight-bold">Vous avez une question ? 👋</h5>
    <h1 className="font-24 font-weight-bold mt-4">Contactez notre équipe</h1>
    <form className="mt-20" noValidate onSubmit={submit}>
      <input aria-hidden="true" autoComplete="off" className="contact-form-honeypot" name="website" ref={honeypot} tabIndex={-1} type="text" />
      <Field error={errors.name} label="Votre nom"><input autoComplete="name" className={`form-control ${errors.name ? "is-invalid" : ""}`} maxLength={120} onChange={(event) => update("name", event.target.value)} required value={fields.name} /></Field>
      <div className="row">
        <div className="col-12 col-md-6"><Field error={errors.email} label="E-mail"><input autoComplete="email" className={`form-control ${errors.email ? "is-invalid" : ""}`} maxLength={254} onChange={(event) => update("email", event.target.value)} required type="email" value={fields.email} /></Field></div>
        <div className="col-12 col-md-6"><Field error={errors.phone} label="Téléphone"><input autoComplete="tel" className={`form-control ${errors.phone ? "is-invalid" : ""}`} maxLength={40} onChange={(event) => update("phone", event.target.value)} required type="tel" value={fields.phone} /></Field></div>
      </div>
      <div id="contact-subject"><Field error={errors.subject} label="Sujet"><input className={`form-control ${errors.subject ? "is-invalid" : ""}`} maxLength={200} onChange={(event) => update("subject", event.target.value)} required value={fields.subject} /></Field></div>
      <Field error={errors.message} label="Message"><textarea className={`form-control ${errors.message ? "is-invalid" : ""}`} maxLength={10000} onChange={(event) => update("message", event.target.value)} required rows={8} value={fields.message} /></Field>
      <div aria-live="polite">{failure ? <div className="contact-form-alert is-error" role="alert"><Icon name="danger" size={20} />{failure}</div> : null}{notice ? <div className="contact-form-alert is-success" role="status"><Icon name="tick-circle" size={20} />{notice}</div> : null}</div>
      <button className="btn btn-primary btn-lg btn-block mt-20 d-flex-center" disabled={sending} type="submit"><Icon name={sending ? "refresh-2" : "send-2"} size={20} /><span className="ml-8">{sending ? "Envoi en cours…" : "Envoyer le message"}</span></button>
    </form>
  </div>;
}

function Field({ children, error, label }: { children: ReactNode; error?: string; label: string }) {
  return <div className="form-group mt-20"><label className="form-group-label">{label}</label>{children}{error ? <div className="invalid-feedback d-block">{error}</div> : null}</div>;
}
