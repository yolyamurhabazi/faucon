import type { Metadata } from "next";
import Link from "next/link";

import { CertificateCard } from "@/components/certificates/CertificateCard";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { CertificateAPIError, getPublicCertificate } from "@/lib/certificate-api";

export const metadata: Metadata = { title: "Certificat vérifié", description: "Résultat public de validation d’un certificat Learn-to-Impact." };
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export default async function CertificateVerificationResult({ params }: { params: Promise<{ code: string }> }) {
  const { code } = await params;
  let certificate = null;
  if (safeUUID.test(code)) {
    try { certificate = await getPublicCertificate(code); }
    catch (error) { if (!(error instanceof CertificateAPIError && (error.status === 404 || error.status === 422))) throw error; }
  }
  return <DiscoveryShell activeModule="courses" railIcon="shield-tick" railTitle="Validation indépendante" searchAction="/certificate_validation" searchPlaceholder="Vérifier un autre code">
    <section className="certificate-verification-result">
      {certificate ? <>
        <header className={`certificate-verification-result__hero rounded-16 p-24 ${certificate.status === "active" ? "is-valid" : "is-revoked"}`}>
          <span className="d-flex-center rounded-circle"><Icon name={certificate.status === "active" ? "shield-tick" : "close-circle"} size={34} /></span>
          <div><span className="font-12 text-uppercase">Résultat de la vérification</span><h1 className="font-24 font-weight-bold mb-0">{certificate.status === "active" ? "Certificat authentique et valide" : "Certificat révoqué"}</h1></div>
        </header>
        <div className="mt-16"><CertificateCard certificate={certificate} /></div>
        <div className="certificate-code-panel bg-white rounded-16 p-20 mt-16"><Icon name="key" size={21} /><div><span className="font-12 text-gray-500">Code permanent</span><code>{certificate.verification_code}</code></div></div>
      </> : <div className="bg-white rounded-16 p-40 text-center"><span className="certificate-validation-entry__icon d-flex-center rounded-circle bg-danger-20 text-danger"><Icon name="close-circle" size={40} /></span><h1 className="font-24 mt-16">Certificat introuvable</h1><p className="font-14 text-gray-500 mt-8">Ce code ne correspond à aucune preuve émise par la plateforme.</p><Link className="btn btn-primary mt-12" href="/certificate_validation">Essayer un autre code</Link></div>}
    </section>
  </DiscoveryShell>;
}
