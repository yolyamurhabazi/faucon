"use client";

import type { Route } from "next";
import { useRouter } from "next/navigation";
import { useState } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { LearningCategory } from "@/lib/learning-api";
import type { RegionOption } from "@/lib/region-api";

interface LegacyRegionResponse {
  code: number;
  countries?: RegionOption[];
  provinces?: RegionOption[];
  cities?: RegionOption[];
  districts?: RegionOption[];
  message?: string;
}

type RegionLevel = "provinces" | "cities" | "districts";

const steps: { icon: IconName; label: string; hint: string }[] = [
  { icon: "teacher", label: "Expertise", hint: "Sujet et spécialité" },
  { icon: "location", label: "Zone", hint: "Présentiel ou proximité" },
  { icon: "shield-tick", label: "Confiance", hint: "Critères de qualité" },
  { icon: "task-square", label: "Résultats", hint: "Vérifier et lancer" },
];
const dayLabels: Record<string, string> = { monday: "Lundi", tuesday: "Mardi", wednesday: "Mercredi", thursday: "Jeudi", friday: "Vendredi", saturday: "Samedi", sunday: "Dimanche" };

export function InstructorFinderWizard({ categories, countries }: { categories: LearningCategory[]; countries: RegionOption[] }) {
  const router = useRouter();
  const [step, setStep] = useState(0);
  const [search, setSearch] = useState("");
  const [category, setCategory] = useState("");
  const [country, setCountry] = useState("");
  const [province, setProvince] = useState("");
  const [city, setCity] = useState("");
  const [district, setDistrict] = useState("");
  const [provinces, setProvinces] = useState<RegionOption[]>([]);
  const [cities, setCities] = useState<RegionOption[]>([]);
  const [districts, setDistricts] = useState<RegionOption[]>([]);
  const [meetingType, setMeetingType] = useState("all");
  const [population, setPopulation] = useState("all");
  const [day, setDay] = useState("");
  const [minTime, setMinTime] = useState("");
  const [maxTime, setMaxTime] = useState("");
  const [verified, setVerified] = useState(false);
  const [withCourses, setWithCourses] = useState(true);
  const [sort, setSort] = useState("newest");
  const [loadingRegion, setLoadingRegion] = useState<RegionLevel | "">("");
  const [message, setMessage] = useState("");

  const next = () => {
    if (step === 0 && !category) {
      setMessage("Choisissez un domaine pour obtenir des résultats réellement ciblés.");
      return;
    }
    setMessage("");
    setStep((current) => Math.min(current + 1, steps.length - 1));
  };

  const loadRegions = async (level: RegionLevel, path: string) => {
    setLoadingRegion(level);
    setMessage("");
    try {
      const response = await fetch(path, { headers: { Accept: "application/json" } });
      const payload = (await response.json()) as LegacyRegionResponse;
      if (!response.ok || payload.code !== 200) throw new Error(payload.message ?? "Les zones ne sont pas disponibles.");
      const values = payload[level] ?? [];
      if (level === "provinces") setProvinces(values);
      if (level === "cities") setCities(values);
      if (level === "districts") setDistricts(values);
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Les zones ne sont pas disponibles.");
    } finally {
      setLoadingRegion("");
    }
  };

  const changeCountry = (value: string) => {
    setCountry(value); setProvince(""); setCity(""); setDistrict(""); setProvinces([]); setCities([]); setDistricts([]);
    if (value) void loadRegions("provinces", `/regions/provincesByCountry/${encodeURIComponent(value)}`);
  };
  const changeProvince = (value: string) => {
    setProvince(value); setCity(""); setDistrict(""); setCities([]); setDistricts([]);
    if (value) void loadRegions("cities", `/regions/citiesByProvince/${encodeURIComponent(value)}`);
  };
  const changeCity = (value: string) => {
    setCity(value); setDistrict(""); setDistricts([]);
    if (value) void loadRegions("districts", `/regions/districtsByCity/${encodeURIComponent(value)}`);
  };

  const submit = () => {
    if (minTime && maxTime && minTime >= maxTime) {
      setMessage("L’heure de fin doit être postérieure à l’heure de début.");
      return;
    }
    setMessage("");
    const parameters = new URLSearchParams();
    if (search.trim()) parameters.set("search", search.trim());
    parameters.set("category", category);
    if (country) parameters.set("country", country);
    if (province) parameters.set("province", province);
    if (city) parameters.set("city", city);
    if (district) parameters.set("district", district);
    if (meetingType !== "all") parameters.set("meeting_type", meetingType);
    if (population !== "all") parameters.set("population", population);
    if (day) parameters.set("day", day);
    if (minTime) parameters.set("min_time", minTime);
    if (maxTime) parameters.set("max_time", maxTime);
    if (verified) parameters.set("verified", "1");
    if (withCourses) parameters.set("with_courses", "1");
    parameters.set("sort", sort);
    router.push(`/instructor-finder?${parameters.toString()}` as Route);
  };

  const categoryTitle = categories.find((item) => item.slug === category || item.public_id === category)?.title ?? "Non choisi";
  const regionTitle = districts.find((item) => String(item.id) === district)?.title
    ?? cities.find((item) => String(item.id) === city)?.title
    ?? provinces.find((item) => String(item.id) === province)?.title
    ?? countries.find((item) => String(item.id) === country)?.title
    ?? "Toutes les zones";

  return <div className="instructor-wizard">
    <ol aria-label="Progression de la recherche" className="instructor-wizard__progress">
      {steps.map((item, index) => <li aria-current={step === index ? "step" : undefined} className={`${step === index ? "is-active" : ""} ${step > index ? "is-complete" : ""}`} key={item.label}>
        <span><Icon name={step > index ? "tick-circle" : item.icon} size={20}/></span>
        <div><strong>{item.label}</strong><small>{item.hint}</small></div>
      </li>)}
    </ol>

    <section className="instructor-wizard__card bg-white rounded-24 p-24">
      {step === 0 ? <fieldset>
        <legend><span>1</span><div><strong>Quel savoir recherchez-vous ?</strong><small>Le domaine choisi est comparé aux cours publics de chaque formateur.</small></div></legend>
        <label><span>Domaine de formation <em>obligatoire</em></span><select autoFocus onChange={(event) => setCategory(event.target.value)} value={category}><option value="">Sélectionner un domaine</option>{categories.map((item) => <option key={item.public_id} value={item.slug}>{item.title} ({item.course_count})</option>)}</select></label>
        <label><span>Mots-clés facultatifs</span><div className="instructor-wizard__input"><Icon name="search-normal" size={19}/><input maxLength={200} onChange={(event) => setSearch(event.target.value)} placeholder="Ex. Laravel, marketing, gestion de projet…" type="search" value={search}/></div></label>
      </fieldset> : null}

      {step === 1 ? <fieldset>
        <legend><span>2</span><div><strong>Où souhaitez-vous apprendre ?</strong><small>La zone reste facultative. Sans sélection, la recherche couvre tous les formateurs.</small></div></legend>
        {countries.length ? <div className="instructor-wizard__region-grid">
          <RegionSelect label="Pays" onChange={changeCountry} options={countries} value={country}/>
          <RegionSelect disabled={!country || loadingRegion === "provinces"} label={loadingRegion === "provinces" ? "Chargement…" : "Province"} onChange={changeProvince} options={provinces} value={province}/>
          <RegionSelect disabled={!province || loadingRegion === "cities"} label={loadingRegion === "cities" ? "Chargement…" : "Ville"} onChange={changeCity} options={cities} value={city}/>
          <RegionSelect disabled={!city || loadingRegion === "districts"} label={loadingRegion === "districts" ? "Chargement…" : "District"} onChange={setDistrict} options={districts} value={district}/>
        </div> : <div className="instructor-wizard__notice"><Icon name="location" size={22}/><div><strong>Recherche mondiale active</strong><p>Aucune région n’est encore configurée. Vous pouvez continuer sans filtre géographique.</p></div></div>}
        <div className="instructor-wizard__region-grid instructor-wizard__meeting-grid">
          <label><span>Mode de rendez-vous</span><select onChange={(event) => setMeetingType(event.target.value)} value={meetingType}><option value="all">En ligne ou présentiel</option><option value="online">En ligne</option><option value="in_person">En présentiel</option></select></label>
          <label><span>Format</span><select onChange={(event) => setPopulation(event.target.value)} value={population}><option value="all">Individuel ou groupe</option><option value="single">Individuel</option><option value="group">Groupe</option></select></label>
        </div>
      </fieldset> : null}

      {step === 2 ? <fieldset>
        <legend><span>3</span><div><strong>Vos critères de confiance</strong><small>Ces filtres sont appliqués directement par le moteur de recherche.</small></div></legend>
        <div className="instructor-wizard__choices">
          <label className={verified ? "is-selected" : ""}><input checked={verified} onChange={(event) => setVerified(event.target.checked)} type="checkbox"/><Icon name="shield-tick" size={24}/><span><strong>Contact vérifié</strong><small>Afficher uniquement les comptes dont le contact a été contrôlé.</small></span></label>
          <label className={withCourses ? "is-selected" : ""}><input checked={withCourses} onChange={(event) => setWithCourses(event.target.checked)} type="checkbox"/><Icon name="video-play" size={24}/><span><strong>Avec des cours actifs</strong><small>Écarter les profils qui n’ont encore aucun cours public.</small></span></label>
        </div>
        <label><span>Ordre des résultats</span><select onChange={(event) => setSort(event.target.value)} value={sort}><option value="newest">Formateurs les plus récents</option><option value="title">Ordre alphabétique</option></select></label>
      </fieldset> : null}

      {step === 3 ? <fieldset>
        <legend><span>4</span><div><strong>Votre recherche est prête</strong><small>Vérifiez les critères avant d’ouvrir l’annuaire ciblé.</small></div></legend>
        <div className="instructor-wizard__schedule">
          <label><span>Jour facultatif</span><select onChange={(event) => setDay(event.target.value)} value={day}><option value="">Tous les jours</option><option value="monday">Lundi</option><option value="tuesday">Mardi</option><option value="wednesday">Mercredi</option><option value="thursday">Jeudi</option><option value="friday">Vendredi</option><option value="saturday">Samedi</option><option value="sunday">Dimanche</option></select></label>
          <label><span>À partir de</span><input aria-label="Heure minimale" onInput={(event) => setMinTime(event.currentTarget.value)} type="time" value={minTime}/></label>
          <label><span>Jusqu’à</span><input aria-label="Heure maximale" onInput={(event) => setMaxTime(event.currentTarget.value)} type="time" value={maxTime}/></label>
        </div>
        <dl className="instructor-wizard__summary mt-14">
          <div><dt><Icon name="teacher" size={18}/> Domaine</dt><dd>{categoryTitle}</dd></div>
          <div><dt><Icon name="search-normal" size={18}/> Mots-clés</dt><dd>{search.trim() || "Tous"}</dd></div>
          <div><dt><Icon name="location" size={18}/> Zone</dt><dd>{regionTitle}</dd></div>
          <div><dt><Icon name="video-play" size={18}/> Rendez-vous</dt><dd>{meetingType === "online" ? "En ligne" : meetingType === "in_person" ? "En présentiel" : "Tous les modes"} · {population === "group" ? "Groupe" : population === "single" ? "Individuel" : "Tous les formats"}</dd></div>
          <div><dt><Icon name="clock-1" size={18}/> Disponibilité</dt><dd>{day ? dayLabels[day] : "Tous les jours"}{minTime || maxTime ? ` · ${minTime || "00:00"}–${maxTime || "23:59"}` : ""}</dd></div>
          <div><dt><Icon name="shield-tick" size={18}/> Qualité</dt><dd>{[verified ? "Contact vérifié" : "Tous les contacts", withCourses ? "Cours actifs" : "Cours facultatifs"].join(" · ")}</dd></div>
        </dl>
      </fieldset> : null}

      {message ? <p aria-live="assertive" className="instructor-wizard__message" role="alert"><Icon name="danger" size={18}/>{message}</p> : null}
      <footer>
        <button className="btn btn-outline-primary" disabled={step === 0} onClick={() => { setMessage(""); setStep((current) => Math.max(0, current - 1)); }} type="button"><Icon name="arrow-left" size={18}/><span>Précédent</span></button>
        {step < steps.length - 1 ? <button className="btn btn-primary" onClick={next} type="button"><span>Continuer</span><Icon name="arrow-right" size={18}/></button> : <button className="btn btn-primary" onClick={submit} type="button"><Icon name="search-normal" size={18}/><span>Afficher les formateurs</span></button>}
      </footer>
    </section>
  </div>;
}

function RegionSelect({ label, options, value, disabled = false, onChange }: { label: string; options: RegionOption[]; value: string; disabled?: boolean; onChange: (value: string) => void }) {
  return <label><span>{label}</span><select disabled={disabled} onChange={(event) => onChange(event.target.value)} value={value}><option value="">Tous</option>{options.map((item) => <option key={item.public_id} value={String(item.id)}>{item.title}</option>)}</select></label>;
}
