export default function ResearchLoading() {
  return (
    <main aria-busy="true" aria-label="Chargement de la bibliothèque" className="pb-120">
      <section className="bg-white py-56">
        <div className="container text-center">
          <span className="d-inline-flex py-8 px-16 rounded-8 bg-primary-20 text-primary">Chargement…</span>
          <div className="skeleton-animation rounded-12 mt-16 mx-auto" style={{ height: 42, maxWidth: 420 }} />
        </div>
      </section>
      <div className="container mt-40">
        <div className="skeleton-animation rounded-20" style={{ height: 76 }} />
        <div className="row mt-4">
          {[1, 2, 3].map((item) => <div className="col-12 col-md-6 col-xl-4 mt-20" key={item}><div className="skeleton-animation rounded-24" style={{ height: 330 }} /></div>)}
        </div>
      </div>
    </main>
  );
}
