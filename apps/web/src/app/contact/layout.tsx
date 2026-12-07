import type { ReactNode } from "react";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";

export default function ContactLayout({ children }: { children: ReactNode }) {
  return <DiscoveryShell activeModule="contact" railIcon="sms" railItems={[
    { href: "/contact#contact-form", title: "Réponse suivie", meta: "Chaque demande reçoit un identifiant permanent." },
    { href: "/contact#contact-privacy", title: "Données protégées", meta: "Votre message reste privé et n’est jamais publié." },
    { href: "/contact#contact-subject", title: "Besoin pédagogique", meta: "Précisez le cours ou le service concerné." },
  ]} railTitle="Assistance">{children}</DiscoveryShell>;
}
