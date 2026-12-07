"use client";

export default function ResearchError({ reset }: { reset: () => void }) {
  return (
    <main className="pb-120">
      <section className="container mt-40 bg-white rounded-24 p-40 text-center" role="alert">
        <h1 className="font-24 font-weight-bold text-dark">La bibliothèque est momentanément indisponible</h1>
        <p className="font-14 text-gray-500 mt-12">Vos filtres sont conservés. Réessayez dans quelques instants.</p>
        <button className="btn btn-primary mt-20" onClick={reset} type="button">Réessayer</button>
      </section>
    </main>
  );
}
