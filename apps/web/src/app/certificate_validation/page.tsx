import type { Metadata } from "next";
import { redirect } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";

export const metadata: Metadata = { title: "Vérification de certificat", description: "Vérifiez l’authenticité d’un certificat Learn-to-Impact." };
const safeUUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export default async function CertificateValidationPage({ searchParams }: { searchParams: Promise<{ code?: string }> }) {
  const code = (await searchParams).code?.trim() ?? "";
  if (safeUUID.test(code)) redirect(`/certificate_validation/${code.toLowerCase()}`);
  return <DiscoveryShell activeModule="courses" railIcon="shield-tick" railTitle="Preuves numériques" searchAction="/certificate_validation" searchPlaceholder="Code de vérification">
    <section className="certificate-validation-entry bg-white rounded-16 p-32 text-center">
      <span className="certificate-validation-entry__icon d-flex-center rounded-circle bg-primary-20 text-primary"><Icon name="shield-tick" size={40} /></span>
      <span className="font-12 text-gray-500 text-uppercase">Validation publique</span>
      <h1 className="font-24 font-weight-bold mt-8">Vérifier un certificat</h1>
      <p className="font-14 text-gray-500 mt-10">Saisissez le code UUID affiché sur le certificat. La vérification n’expose ni e-mail, ni téléphone, ni document privé.</p>
      {code ? <div className="alert alert-danger text-left mt-16">Le code saisi n’est pas un identifiant de vérification valide.</div> : null}
      <form className="certificate-validation-entry__form mt-20" method="get">
        <label className="sr-only" htmlFor="certificate-code">Code de vérification</label>
        <span className="certificate-validation-entry__field"><Icon name="key" size={20} /><input autoComplete="off" defaultValue={code} id="certificate-code" maxLength={36} name="code" pattern="[0-9a-fA-F-]{36}" placeholder="xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx" required /></span>
        <button className="btn btn-primary" type="submit"><Icon name="search-status" size={19} /><span className="ml-6">Vérifier</span></button>
      </form>
    </section>
  </DiscoveryShell>;
}
