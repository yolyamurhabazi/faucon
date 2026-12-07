import type { Metadata } from "next";
import Link from "next/link";

import { Icon } from "@/components/theme/Icon";

export const metadata: Metadata = { title: "Accès restreint", robots: { index: false, follow: false } };

export default function AccessRestrictedPage() {
  return <main className="access-restricted"><section className="bg-white rounded-24 p-40"><span><Icon name="shield-security" size={40}/></span><small>SÉCURITÉ DE LA PLATEFORME</small><h1>Accès restreint</h1><p>Une règle de sécurité limite actuellement l’accès depuis cette adresse réseau ou cette région.</p><p>Si vous pensez qu’il s’agit d’une erreur, contactez l’équipe d’assistance en indiquant l’heure de la tentative. Votre adresse complète n’est pas affichée sur cette page.</p><Link className="btn btn-primary" href="/contact"><Icon name="message-question" size={18}/>Contacter l’assistance</Link></section></main>;
}
