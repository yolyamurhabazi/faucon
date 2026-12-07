import type { Metadata } from "next";
import Link from "next/link";

import { CertificateCard } from "@/components/certificates/CertificateCard";
import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { LoginRequired } from "@/components/learning/LoginRequired";
import { Icon } from "@/components/theme/Icon";
import { CertificateAPIError, getMyCertificates } from "@/lib/certificate-api";

export const dynamic = "force-dynamic";
export const metadata: Metadata = { title: "Mes certificats", robots: { index: false, follow: false } };

export default async function MyCertificatesPage({ searchParams }: { searchParams: Promise<{ kind?: string; status?: string; search?: string; page?: string }> }) {
  const values = await searchParams;
  const kind = ["", "course", "quiz", "bundle"].includes(values.kind ?? "") ? (values.kind ?? "") : "";
  const status = ["", "active", "revoked"].includes(values.status ?? "") ? (values.status ?? "") : "";
  const search = (values.search ?? "").slice(0, 255);
  const page = /^[1-9][0-9]{0,5}$/.test(values.page ?? "") ? Number(values.page) : 1;

  let certificates;
  try {
    certificates = await getMyCertificates({ kind, status, search, page });
  } catch (error) {
    if (error instanceof CertificateAPIError && (error.status === 401 || error.status === 403)) {
      return <LoginRequired redirect="/panel/certificates/my-achievements" verification={error.status === 403} />;
    }
    throw error;
  }

  return <DiscoveryShell
    activeModule="courses"
    railIcon="medal"
    railItems={[{ href: "/certificate_validation", title: "Vérifier un certificat", meta: "Validation publique et permanente" }]}
    railTitle="Titres vérifiables"
    searchAction="/panel/certificates/my-achievements"
    searchPlaceholder="Rechercher un certificat"
  >
    <section className="certificate-catalog">
      <header className="certificate-catalog__header bg-white rounded-16 p-24">
        <div className="d-flex align-items-center gap-12">
          <span className="d-flex-center size-48 rounded-circle bg-primary-20 text-primary"><Icon name="medal" size={27} /></span>
          <div><span className="font-12 text-gray-500 text-uppercase">Passeport de preuves</span><h1 className="font-24 font-weight-bold mb-0">Mes certificats</h1></div>
        </div>
        <p className="font-14 text-gray-500 mt-12 mb-0">Retrouvez vos titres de cours et de quiz. Chaque preuve possède un code public permanent, sans exposer vos coordonnées privées.</p>
      </header>

      <form className="certificate-filters bg-white rounded-16 p-16 mt-16" method="get">
        <label><span>Recherche</span><input defaultValue={search} maxLength={255} name="search" placeholder="Titre, émetteur ou code" type="search" /></label>
        <label><span>Type</span><select defaultValue={kind} name="kind"><option value="">Tous</option><option value="course">Cours</option><option value="quiz">Quiz</option><option value="bundle">Packs</option></select></label>
        <label><span>Statut</span><select defaultValue={status} name="status"><option value="">Tous</option><option value="active">Valides</option><option value="revoked">Révoqués</option></select></label>
        <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18} /><span className="ml-6">Filtrer</span></button>
      </form>

      <div className="d-flex align-items-center justify-content-between mt-16 mb-12">
        <p className="font-13 text-gray-500 mb-0">{certificates.pagination.total} certificat{certificates.pagination.total > 1 ? "s" : ""}</p>
        {(kind || status || search) ? <Link className="font-13 text-primary" href="/panel/certificates/my-achievements">Réinitialiser</Link> : null}
      </div>
      {certificates.items.length ? <div className="certificate-list">{certificates.items.map((certificate) => <CertificateCard certificate={certificate} key={certificate.public_id} />)}</div> : <div className="bg-white rounded-16 p-40 text-center"><Icon name="medal" size={44} /><h2 className="font-18 mt-12">Aucun certificat trouvé</h2><p className="font-13 text-gray-500 mb-0">Terminez un cours certifiant ou modifiez les filtres.</p></div>}
      <CertificatePagination current={certificates.pagination.current_page} kind={kind} last={certificates.pagination.last_page} search={search} status={status} />
    </section>
  </DiscoveryShell>;
}

function CertificatePagination({ current, last, kind, status, search }: { current: number; last: number; kind: string; status: string; search: string }) {
  if (last <= 1) return null;
  const hrefFor = (page: number) => {
    const query: Record<string, string> = { page: String(page) };
    if (kind) query.kind = kind;
    if (status) query.status = status;
    if (search) query.search = search;
    return { pathname: "/panel/certificates/my-achievements", query };
  };
  return <nav aria-label="Pagination des certificats" className="d-flex align-items-center justify-content-center gap-8 mt-20">
    {current > 1 ? <Link className="btn btn-outline-primary btn-sm" href={hrefFor(current - 1)}>Précédent</Link> : null}
    <span className="font-13 text-gray-500">Page {current} sur {last}</span>
    {current < last ? <Link className="btn btn-outline-primary btn-sm" href={hrefFor(current + 1)}>Suivant</Link> : null}
  </nav>;
}
