"use client";

import Link from "next/link";

import { Icon } from "@/components/theme/Icon";
import type { CommerceTaxDocument } from "@/lib/commerce-api";

export function TaxReceiptWorkspace({ documents }: { documents: CommerceTaxDocument[] }) {
  return <section className="tax-receipt-workspace">
    <header className="tax-receipt-toolbar bg-white rounded-16 p-16"><div><span className="font-11 text-gray-500 text-uppercase">Document financier immuable</span><h1 className="font-22 mb-0">Reçus et avoirs</h1></div><div className="d-flex flex-wrap gap-8"><Link className="btn btn-outline-primary btn-sm" href="/panel/purchases"><Icon name="arrow-left" size={17} /><span className="ml-6">Mes achats</span></Link><button className="btn btn-primary btn-sm" onClick={() => window.print()} type="button"><Icon name="document-download" size={17} /><span className="ml-6">Imprimer / PDF</span></button></div></header>
    <p className="tax-receipt-workspace__notice mt-12"><Icon name="shield-tick" size={18} /> Ces documents reproduisent les montants figés lors de la transaction. Ils ne prétendent pas remplacer une facture fiscale certifiée lorsqu’une législation locale exige un format officiel.</p>
    <div className="tax-receipt-workspace__documents mt-16">{documents.map((document) => <TaxDocumentCard document={document} key={document.public_id} />)}</div>
  </section>;
}

function TaxDocumentCard({ document }: { document: CommerceTaxDocument }) {
  const credit = document.document_type === "credit_note";
  return <article className={`tax-receipt bg-white rounded-16 ${credit ? "is-credit" : ""}`}>
    <header className="tax-receipt__header"><div><span className="tax-receipt__brand"><Icon name="receipt-item" size={24} /><strong>{document.issuer.legal_name || "LMS"}</strong></span><p>{document.issuer.document_notice}</p></div><div className="text-right"><span className={`commerce-status ${credit ? "is-refunded" : "is-active"}`}>{credit ? "Avoir" : "Reçu"}</span><h2>{document.document_number}</h2><p>{formatDate(document.issued_at)}</p></div></header>
    <div className="tax-receipt__parties"><div><span>Destinataire</span><strong>{document.buyer.display_name || "Acheteur"}</strong>{document.buyer.email ? <small>{document.buyer.email}</small> : null}</div><div><span>Commande</span><strong>{document.order_reference}</strong><small>{document.tax_country ? `Pays fiscal : ${document.tax_country}` : "Pays fiscal non renseigné"}</small></div></div>
    <div className="tax-receipt__table-wrap"><table><thead><tr><th>Description</th><th>Qté</th><th>Base</th><th>Taxe</th><th>Total</th></tr></thead><tbody>{document.lines.map((line) => <tr key={line.public_id}><td><strong>{line.description}</strong><small>{line.tax_name ? `${line.tax_name} · ${formatRate(line.rate_basis_points)}` : "Sans taxe"}</small></td><td>{line.quantity}</td><td>{formatMoney(line.tax_base_minor, document.currency)}</td><td>{formatMoney(line.tax_minor, document.currency)}</td><td>{formatMoney(line.total_minor, document.currency)}</td></tr>)}</tbody></table></div>
    <div className="tax-receipt__totals"><div><span>Sous-total</span><strong>{formatMoney(document.subtotal_minor, document.currency)}</strong></div>{document.discount_minor > 0 ? <div><span>Remise</span><strong>− {formatMoney(document.discount_minor, document.currency)}</strong></div> : null}<div><span>Livraison</span><strong>{formatMoney(document.shipping_minor, document.currency)}</strong></div><div><span>Taxes</span><strong>{formatMoney(document.tax_minor, document.currency)}</strong></div><div className="is-total"><span>{credit ? "Total crédité" : "Total réglé"}</span><strong>{formatMoney(document.total_minor, document.currency)}</strong></div></div>
    <footer><span>Empreinte SHA-256</span><code>{document.content_sha256}</code></footer>
  </article>;
}

function formatMoney(amount: number, currency: string) { return new Intl.NumberFormat("fr-FR", { style: "currency", currency }).format(amount / 100); }
function formatDate(value: string) { return new Intl.DateTimeFormat("fr-FR", { dateStyle: "long", timeStyle: "short", timeZone: "Africa/Johannesburg" }).format(new Date(value)); }
function formatRate(rate: number) { return new Intl.NumberFormat("fr-FR", { maximumFractionDigits: 2 }).format(rate / 100) + " %"; }
