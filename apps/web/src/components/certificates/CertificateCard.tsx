import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import type { CertificateSummary } from "@/lib/certificate-api";

export function CertificateCard({ certificate, compact = false }: { certificate: CertificateSummary; compact?: boolean }) {
  const issuedAt = new Intl.DateTimeFormat("fr-FR", { dateStyle: "long" }).format(new Date(certificate.issued_at));
  return (
    <article className={`certificate-card bg-white rounded-16 ${compact ? "certificate-card--compact" : ""}`}>
      <div className="certificate-card__mark d-flex-center rounded-circle bg-primary-20 text-primary">
        <Icon name="medal" size={compact ? 24 : 32} />
      </div>
      <div className="certificate-card__body">
        <div className="d-flex align-items-center flex-wrap gap-8 mb-8">
          <span className="certificate-card__kind">{kindLabel(certificate.kind)}</span>
          <span className={`certificate-card__status ${certificate.status === "active" ? "is-active" : "is-revoked"}`}>
            <Icon name={certificate.status === "active" ? "shield-tick" : "close-circle"} size={15} />
            {certificate.status === "active" ? "Valide" : "Révoqué"}
          </span>
        </div>
        <h2 className={compact ? "font-16" : "font-20"}>{certificate.title}</h2>
        <p className="font-13 text-gray-500 mt-6 mb-0">Attribué à <strong className="text-dark">{certificate.learner_name}</strong> par {certificate.issuer_name}</p>
        <p className="font-12 text-gray-500 mt-4 mb-0">Délivré le {issuedAt}{certificate.grade !== undefined ? ` · Note ${certificate.grade}` : ""}</p>
        {certificate.status === "revoked" && certificate.revocation_reason ? <p className="alert alert-danger mt-12 mb-0">{certificate.revocation_reason}</p> : null}
      </div>
      <div className="certificate-card__actions">
        <Link className="btn btn-outline-primary btn-sm" href={{ pathname: certificate.verification_path }}>
          <Icon name="shield-tick" size={17} /><span className="ml-6">Vérifier</span>
        </Link>
        {!compact ? <Link className="btn btn-primary btn-sm" href={{ pathname: certificate.print_path }}>
          <Icon name="document-download" size={17} /><span className="ml-6">Voir le certificat</span>
        </Link> : null}
      </div>
    </article>
  );
}

function kindLabel(kind: CertificateSummary["kind"]) {
  if (kind === "quiz") return "Quiz";
  if (kind === "bundle") return "Pack de cours";
  return "Cours";
}
