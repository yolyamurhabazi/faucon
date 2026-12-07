import type { Route } from "next";
import Form from "next/form";
import Image from "next/image";
import Link from "next/link";

import { DiscoveryShell } from "@/components/discovery/DiscoveryShell";
import { Icon } from "@/components/theme/Icon";
import { formatSalary } from "@/components/career/JobWorkspace";
import { getJobs, type JobSearchParameters, type ProfessionalJob } from "@/lib/career-api";
import { ecosystemAssetURL } from "@/lib/ecosystem-api";

const workLabels={on_site:"Sur site",remote:"À distance",hybrid:"Hybride"} as const;

export async function JobDirectory({searchParams}:{searchParams:JobSearchParameters}){
  const catalog=await getJobs(searchParams);const parameters=catalog.parameters;
  return <DiscoveryShell activeModule="ecosystem" railIcon="briefcase" railItems={[{href:"/portfolios",title:"Profils professionnels",meta:"Découvrir les talents"},{href:"/freelancers",title:"Freelances",meta:"Trouver une expertise"},{href:"/projects",title:"Projets publics",meta:"Voir les réalisations"}]} railTitle="Carrière" searchAction="/jobs" searchPlaceholder="Rechercher un emploi">
    <main className="professional-directory job-directory pb-80">
      <section className="professional-directory__hero bg-white rounded-24 p-24"><span className="professional-directory__hero-icon"><Icon name="briefcase" size={28}/></span><div><span className="font-10 text-primary text-uppercase">Opportunités professionnelles</span><h1 className="font-24 font-weight-bold mt-4 mb-0">Emplois</h1><p className="font-12 text-gray-500 mt-7 mb-0">Trouvez une offre reliée aux compétences développées sur la plateforme.</p></div></section>
      <Form action="/jobs" className="professional-directory__filters job-directory__filters bg-white rounded-16 p-14 mt-16" role="search">
        <label className="professional-directory__search"><Icon name="search-normal" size={19}/><span className="sr-only">Rechercher</span><input defaultValue={parameters.get("search")??""} maxLength={200} name="search" placeholder="Métier, compétence ou employeur…" type="search"/></label>
        <label><span className="sr-only">Compétence</span><input defaultValue={parameters.get("skill")??""} maxLength={140} name="skill" placeholder="Compétence"/></label>
        <label><span className="sr-only">Catégorie</span><input defaultValue={parameters.get("category")??""} maxLength={140} name="category" placeholder="Catégorie"/></label>
        <label><span className="sr-only">Mode de travail</span><select defaultValue={parameters.get("work_arrangement")??""} name="work_arrangement"><option value="">Tous modes</option><option value="remote">À distance</option><option value="hybrid">Hybride</option><option value="on_site">Sur site</option></select></label>
        <label><span className="sr-only">Rémunération</span><select defaultValue={parameters.get("payment_type")??""} name="payment_type"><option value="">Toute rémunération</option><option value="range">Fourchette</option><option value="fixed_amount">Montant fixe</option><option value="negotiable">Négociable</option></select></label>
        <label><span className="sr-only">Tri</span><select defaultValue={parameters.get("sort")??"newest"} name="sort"><option value="newest">Plus récents</option><option value="title">Ordre alphabétique</option><option value="salary">Salaire le plus élevé</option></select></label>
        <button className="btn btn-primary" type="submit"><Icon name="search-normal" size={18}/><span>Filtrer</span></button>{parameters.size>2?<Link className="professional-directory__reset" href="/jobs"><Icon name="close-circle" size={18}/><span>Réinitialiser</span></Link>:null}
      </Form>
      <div aria-live="polite" className="professional-directory__result-count mt-14"><strong>{catalog.pagination.total.toLocaleString("fr-FR")}</strong> offre{catalog.pagination.total>1?"s":""}</div>
      {catalog.items.length?<section aria-label="Emplois" className="professional-directory__grid mt-10">{catalog.items.map(item=><JobCard item={item} key={item.public_id}/>)}</section>:<section className="bg-white rounded-16 p-40 mt-16 text-center text-gray-500"><Icon className="text-primary" name="search-status" size={34}/><h2 className="font-17 mt-12">Aucune offre publique</h2><p className="font-11 mt-6 mb-0">Modifiez les filtres pour élargir votre recherche.</p></section>}
      <JobPagination current={catalog.pagination.current_page} last={catalog.pagination.last_page} parameters={parameters}/>
    </main>
  </DiscoveryShell>;
}

function JobCard({item}:{item:ProfessionalJob}){const href=`/jobs/${item.slug}` as Route;const media=ecosystemAssetURL(item.thumbnail||item.cover||item.icon);return <article className="job-card bg-white rounded-20 p-18"><div className="job-card__top"><Link aria-label={`Voir ${item.title}`} className="job-card__icon" href={href}>{media?<Image alt="" fill sizes="58px" src={media} unoptimized/>:<Icon name="briefcase" size={31}/>}</Link><div><div className="ecosystem-card__badges">{item.category?<span>{item.category.title}</span>:null}<span className={item.expired?"is-expired":"is-open"}>{item.expired?"Clôturée":"Ouverte"}</span></div><h2><Link href={href}>{item.title}</Link></h2><p>{item.startup?.name||item.creator.display_name}</p></div></div><p className="job-card__summary">{item.summary||"Cette offre n’a pas encore ajouté de résumé."}</p><div className="job-card__meta"><span><Icon name="location" size={15}/>{workLabels[item.work_arrangement]}</span>{item.hiring_count?<span><Icon name="people" size={15}/>{item.hiring_count} poste{item.hiring_count>1?"s":""}</span>:null}<strong>{formatSalary(item.salary)}</strong></div><div className="ecosystem-card__skills">{item.skills.slice(0,3).map(skill=><span key={skill.public_id}>{skill.title}</span>)}</div><Link className="btn btn-outline-primary btn-block mt-14" href={href}><Icon name="eye" size={18}/>Voir l’offre</Link></article>}

function JobPagination({current,last,parameters}:{current:number;last:number;parameters:URLSearchParams}){if(last<=1)return null;const href=(page:number)=>{const next=new URLSearchParams(parameters);next.set("page",String(page));next.delete("locale");next.delete("per_page");return `/jobs?${next.toString()}` as Route};return <nav aria-label="Pagination" className="professional-directory__pagination mt-20"><Link aria-disabled={current===1} className={current===1?"is-disabled":""} href={current===1?"/jobs":href(current-1)}>‹</Link><span>Page {current} sur {last}</span><Link aria-disabled={current===last} className={current===last?"is-disabled":""} href={current===last?"/jobs":href(current+1)}>›</Link></nav>}
