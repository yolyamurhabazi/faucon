// Module partagé client et serveur : il ne doit jamais importer `server-only`
// ni `next/headers`, sous peine de tirer le code serveur dans le bundle client.
export type StorePlacement = "featured" | "top";

export const storePlacements: readonly StorePlacement[] = ["featured", "top"];

export function parseStorePlacement(value: string): StorePlacement | null {
  return value === "featured" || value === "top" ? value : null;
}

export const placementLabels: Record<StorePlacement, { title: string; eyebrow: string; lead: string; icon: "magic-star" | "status-up" }> = {
  featured: {
    title: "Vitrine éditoriale",
    eyebrow: "MISES EN AVANT BOUTIQUE",
    lead: "Les catégories poussées en vitrine. Une catégorie ne peut y figurer qu’une seule fois.",
    icon: "magic-star",
  },
  top: {
    title: "Têtes de gondole",
    eyebrow: "TÊTES DE GONDOLE BOUTIQUE",
    lead: "Les catégories mises en tête de boutique. Une catégorie ne peut y figurer qu’une seule fois.",
    icon: "status-up",
  },
};
