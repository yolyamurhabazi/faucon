import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";

import { PrintCertificateButton } from "@/components/certificates/PrintCertificateButton";
import { Icon } from "@/components/theme/Icon";
import { CertificateAPIError, getPublicCertificate } from "@/lib/certificate-api";

export const metadata: Metadata = { title: "Certificat", robots: { index: false, follow: false } };

export default async function PrintableCertificatePage({ params }: { params: Promise<{ code: string }> }) {
  const { code } = await params;
  let certificate;
  try { certificate = await getPublicCertificate(code); }
  catch (error) {
    if (error instanceof CertificateAPIError && (error.status === 404 || error.status === 422)) return <main className="certificate-print-page"><div className="alert alert-danger">Certificat introuvable.</div></main>;
    throw error;
  }
  const issuedAt = new Intl.DateTimeFormat("fr-FR", { dateStyle: "long" }).format(new Date(certificate.issued_at));
  return <main className="certificate-print-page">
    <div className="certificate-print-toolbar"><Link className="btn btn-outline-primary" href={{ pathname: certificate.verification_path }}>Retour à la vérification</Link><PrintCertificateButton /></div>
    <article className={`certificate-print-sheet ${certificate.status === "revoked" ? "is-revoked" : ""}`}>
      <div className="certificate-print-sheet__border">
        <div className="certificate-print-sheet__brand"><Image alt="Faucon Tech" height={64} priority src="/assets/brand/faucon-tech-mark.png" width={68} /><span>Learn-to-Impact</span></div>
        <span className="certificate-print-sheet__eyebrow">Certificat de réussite</span>
        <Icon name="medal" size={54} />
        <p>Ce document atteste que</p>
        <h1>{certificate.learner_name}</h1>
        <p>a satisfait aux exigences de</p>
        <h2>{certificate.title}</h2>
        {certificate.grade !== undefined ? <p className="certificate-print-sheet__grade">Note obtenue : {certificate.grade}</p> : null}
        <div className="certificate-print-sheet__footer"><div><span>Délivré le</span><strong>{issuedAt}</strong></div><div><span>Émis par</span><strong>{certificate.issuer_name}</strong></div></div>
        <div className={`certificate-print-sheet__seal ${certificate.status === "active" ? "is-active" : "is-revoked"}`}><Icon name={certificate.status === "active" ? "shield-tick" : "close-circle"} size={22} /><span>{certificate.status === "active" ? "Titre vérifiable" : "Titre révoqué"}</span></div>
        <div className="certificate-print-sheet__code"><span>Code de vérification permanent</span><code>{certificate.verification_code}</code><small>{certificate.verification_path}</small></div>
      </div>
    </article>
  </main>;
}
