"use client";
import { useEffect } from "react";
import { Icon } from "@/components/theme/Icon";

export function LoginRequired({ redirect, verification = false }: { redirect: string; verification?: boolean }) {
  useEffect(() => { window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect } })); }, [redirect]);
  return <main className="container py-40"><div className="bg-white rounded-24 p-32 text-center"><Icon name="shield-tick" size={40} /><h1 className="font-24 mt-16">Accès sécurisé</h1><p className="text-gray-500 mt-8">{verification ? "Vérifiez votre adresse e-mail pour accéder à vos cours." : "Connectez-vous pour ouvrir votre espace d’apprentissage."}</p><button className="btn btn-primary mt-20" onClick={() => window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect } }))} type="button">Se connecter</button></div></main>;
}
