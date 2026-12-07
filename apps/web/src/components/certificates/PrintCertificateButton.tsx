"use client";

import { Icon } from "@/components/theme/Icon";

export function PrintCertificateButton() {
  return <button className="btn btn-primary certificate-print-action" onClick={() => window.print()} type="button">
    <Icon name="document-download" size={19} /><span className="ml-6">Imprimer ou enregistrer en PDF</span>
  </button>;
}
