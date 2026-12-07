import Link from "next/link";

export default function ResearchNotFound() {
  return (
    <main className="pb-120">
      <section className="container mt-40 bg-white rounded-24 p-40 text-center">
        <span className="badge badge-primary">404</span>
        <h1 className="font-24 font-weight-bold text-dark mt-16">Publication introuvable</h1>
        <p className="font-14 text-gray-500 mt-12">Cette publication n’existe pas, n’est pas publique ou a changé d’adresse.</p>
        <Link className="btn btn-primary mt-20" href="/research">Retour à la bibliothèque</Link>
      </section>
    </main>
  );
}
