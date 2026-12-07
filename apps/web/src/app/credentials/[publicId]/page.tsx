import type { Metadata } from "next";
import type { Route } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { CredentialNotFoundError, getProfessionalCredential } from "@/lib/credential-api";

export const dynamic = "force-dynamic";
const publicIDPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const labels: Record<string, string> = { declaration: "Déclaration", course: "Cours", quiz: "Évaluation", assignment: "Travail", certificate: "Certificat", project: "Projet", endorsement: "Recommandation", organization: "Organisation" };

interface PageProps { params: Promise<{ publicId: string }>; }

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { publicId } = await params;
  if (!publicIDPattern.test(publicId)) return { title: "Preuve introuvable" };
  try {
    const credential = await getProfessionalCredential(publicId);
    const title = `${credential.skill_title} — preuve vérifiée`;
    const description = `Preuve professionnelle vérifiée de ${credential.holder_name}.`;
    return { title, description, alternates: { canonical: `/credentials/${credential.id}` }, openGraph: { title, description, type: "website", url: `/credentials/${credential.id}` } };
  } catch { return { title: "Vérification d’une preuve" }; }
}

export default async function CredentialPage({ params }: PageProps) {
  const { publicId } = await params;
  if (!publicIDPattern.test(publicId)) notFound();
  let credential;
  try { credential = await getProfessionalCredential(publicId); }
  catch (error) { if (error instanceof CredentialNotFoundError) notFound(); throw error; }

  return <DiscoveryShell activeModule="ecosystem" railIcon="shield-tick" railTitle="Passeport de preuves" searchAction="/portfolios" searchPlaceholder="Rechercher un profil" railItems={[{ href: credential.holder_portfolio, title: credential.holder_name, meta: "Voir le portfolio public" }, { href: "/portfolios", title: "Portfolios", meta: "Découvrir les profils professionnels" }]}>
    <article className="professional-credential">
      <header className="professional-credential__hero bg-white rounded-24 p-24 p-md-40 text-center">
        <span className="professional-credential__seal d-flex-center rounded-circle"><Icon name="shield-tick" size={38} /></span>
        <span className="professional-credential__eyebrow">Preuve professionnelle authentique</span>
        <h1 className="font-24 font-weight-bold mt-8 mb-0">{credential.skill_title}</h1>
        <p className="font-14 text-success mt-8 mb-0"><Icon name="tick-circle" size={17} /> Vérifiée par la plateforme</p>
      </header>

      <section className="professional-credential__details bg-white rounded-24 p-24 mt-16" aria-labelledby="credential-details-title">
        <div className="professional-credential__section-heading"><span><Icon name="award" size={22} /></span><div><h2 className="font-18 mb-0" id="credential-details-title">Informations de la preuve</h2><p className="font-12 text-gray-500 mb-0">Données publiques à divulgation limitée</p></div></div>
        <dl className="professional-credential__facts mt-20">
          <div><dt>Titulaire</dt><dd><Link href={credential.holder_portfolio as Route}>{credential.holder_name}</Link></dd></div>
          <div><dt>Origine</dt><dd>{labels[credential.type] ?? credential.type}</dd></div>
          <div><dt>Niveau démontré</dt><dd>Niveau {credential.level} sur 4</dd></div>
          <div><dt>Score</dt><dd>{credential.score === null ? "Non applicable" : `${credential.score} %`}</dd></div>
          <div><dt>Délivrée le</dt><dd>{formatDate(credential.issued_at)}</dd></div>
          <div><dt>Vérifiée le</dt><dd>{formatDate(credential.verified_at)}</dd></div>
          {credential.issuer ? <div><dt>Émetteur</dt><dd>{credential.issuer.portfolio ? <Link href={credential.issuer.portfolio as Route}>{credential.issuer.name}</Link> : credential.issuer.name}</dd></div> : null}
        </dl>
      </section>

      <section className="professional-credential__integrity bg-white rounded-24 p-24 mt-16" aria-labelledby="credential-integrity-title">
        <div className="professional-credential__section-heading"><span><Icon name="key" size={22} /></span><div><h2 className="font-18 mb-0" id="credential-integrity-title">Intégrité cryptographique</h2><p className="font-12 text-gray-500 mb-0">Empreinte calculée sur les attributs canoniques publics</p></div></div>
        <div className="professional-credential__digest mt-20"><span>SHA-256</span><code>{credential.integrity.digest}</code></div>
        <p className="font-11 text-gray-500 mt-12 mb-0">Identifiant permanent : <code>{credential.id}</code></p>
      </section>

      <footer className="professional-credential__actions mt-16">
        <Link className="btn btn-primary" href={credential.holder_portfolio as Route}><Icon name="profile-circle" size={19} />Voir le titulaire</Link>
        <Link className="btn btn-outline-primary" href="/portfolios"><Icon name="profile-2user" size={19} />Explorer les portfolios</Link>
      </footer>
    </article>
  </DiscoveryShell>;
}

function formatDate(value: string) {
  return new Intl.DateTimeFormat("fr-FR", { dateStyle: "long", timeZone: "UTC" }).format(new Date(value));
}
