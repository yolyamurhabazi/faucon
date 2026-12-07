"use client";

import type { Route } from "next";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type { ResearchCommunityReport, ResearchCommunityReportPage } from "@/lib/research-management-api";

interface Envelope { success:boolean; data?:{report:ResearchCommunityReport;action:string;reused:boolean}; error?:{message?:string} }
const reasonLabels:Record<string,string>={spam:"Spam",harassment:"Harcèlement",dangerous_link:"Lien dangereux",copyright:"Droit d’auteur",misinformation:"Information trompeuse",privacy:"Vie privée",other:"Autre"};

export function ResearchReportModerationWorkspace({initial,status}:{initial:ResearchCommunityReportPage;status:string}) {
  const router=useRouter(),keys=useRef<Record<string,string>>({}),[items,setItems]=useState(initial.items),[notes,setNotes]=useState<Record<string,string>>({}),[busy,setBusy]=useState(""),[error,setError]=useState("");
  async function decide(item:ResearchCommunityReport,action:"review"|"dismiss"|"resolve"|"hide_comment") {
    const note=(notes[item.public_id]??"").trim();
    if(busy)return;
    if(action!=="review"&&note.length<3){setError("Ajoutez une note de décision précise.");return}
    const operation=`${action}:${item.public_id}`;keys.current[operation]??=crypto.randomUUID();setBusy(operation);setError("");
    try{const response=await fetch(`/api/v3/admin/research/reports/${item.public_id}/decide`,{method:"POST",credentials:"same-origin",headers:{"Content-Type":"application/json","X-CSRF-Token":csrfToken(),"Idempotency-Key":keys.current[operation]},body:JSON.stringify({action,note})});const payload=await response.json() as Envelope;if(!response.ok||!payload.success)throw new Error(payload.error?.message??"La décision n’a pas été enregistrée.");delete keys.current[operation];setItems(current=>current.filter(value=>value.public_id!==item.public_id));router.refresh()}catch(caught){setError(caught instanceof Error?caught.message:"La décision n’a pas été enregistrée.")}finally{setBusy("")}
  }
  return <div className="event-manager research-manager">
    <header className="store-manager__hero bg-white rounded-24 p-24"><span className="store-manager__hero-icon"><Icon name="flag" size={27}/></span><div><span className="font-11 text-gray-500 text-uppercase">Sécurité communautaire</span><h1 className="font-24 mb-2">Signalements Recherche</h1><p className="font-12 text-gray-500 mb-0">{initial.pagination.total} signalement{initial.pagination.total>1?"s":""} dans cette file, classés par risque.</p></div></header>
    <nav aria-label="État des signalements" className="d-flex flex-wrap gap-8 mt-16">{["open","reviewing","resolved","dismissed"].map(value=><Link className={`btn btn-sm ${status===value?"btn-primary":"btn-outline-primary"}`} href={`/panel/admin/research/reports?status=${value}` as Route} key={value}>{value==="open"?"Ouverts":value==="reviewing"?"En examen":value==="resolved"?"Résolus":"Rejetés"}</Link>)}</nav>
    {error?<p className="commerce-cart__error mt-16" role="alert">{error}</p>:null}
    <section className="event-manager__moderation mt-16">{items.length?items.map(item=><article className="bg-white rounded-16 p-20" key={item.public_id}>
      <header><div><span>{item.target_type==="comment"?"Commentaire":"Publication"} · risque {item.risk_score}/255</span><h2>{item.record_title}</h2><p>Signalé par {item.reporter_name} · {formatDate(item.created_at)}</p></div><Link aria-label={`Voir ${item.record_title}`} href={`/research/${item.record_public_id}/${item.record_slug}` as Route}><Icon name="eye" size={22}/></Link></header>
      <div className="event-manager__moderation-facts"><span><Icon name="flag" size={16}/>{reasonLabels[item.reason]??item.reason}</span><span><Icon name="shield-security" size={16}/>{item.status}</span></div>
      {item.target_excerpt?<blockquote className="font-12 text-gray-700 mt-12">« {item.target_excerpt} »</blockquote>:null}{item.details?<p className="font-12 mt-12 preserve-lines">{item.details}</p>:null}
      <label><span>Note interne de décision</span><textarea maxLength={2000} onChange={event=>setNotes(current=>({...current,[item.public_id]:event.target.value}))} placeholder="Expliquez la décision (jamais affichée publiquement)" rows={3} value={notes[item.public_id]??""}/></label>
      {item.status==="open"||item.status==="reviewing"?<footer>{item.status==="open"?<button className="btn btn-outline-primary" disabled={Boolean(busy)} onClick={()=>void decide(item,"review")} type="button"><Icon name={busy===`review:${item.public_id}`?"refresh-2":"eye"} size={18}/>Examiner</button>:null}<button className="btn btn-outline-secondary" disabled={Boolean(busy)} onClick={()=>void decide(item,"dismiss")} type="button"><Icon name={busy===`dismiss:${item.public_id}`?"refresh-2":"close-circle"} size={18}/>Rejeter</button>{item.target_type==="comment"?<button className="btn btn-outline-danger" disabled={Boolean(busy)} onClick={()=>void decide(item,"hide_comment")} type="button"><Icon name={busy===`hide_comment:${item.public_id}`?"refresh-2":"eye-slash"} size={18}/>Masquer le commentaire</button>:null}<button className="btn btn-primary" disabled={Boolean(busy)} onClick={()=>void decide(item,"resolve")} type="button"><Icon name={busy===`resolve:${item.public_id}`?"refresh-2":"tick-circle"} size={18}/>Résoudre</button></footer>:null}
    </article>):<div className="bg-white rounded-24 p-40 text-center"><Icon name="shield-tick" size={44}/><h2 className="font-20 mt-12">File à jour</h2><p className="font-12 text-gray-500">Aucun signalement ne correspond à ce filtre.</p></div>}</section>
  </div>;
}
function csrfToken(){const raw=document.cookie.split(";").map(value=>value.trim()).find(value=>value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=")??"";try{return decodeURIComponent(raw)}catch{return raw}}
function formatDate(value:string){return new Intl.DateTimeFormat("fr-FR",{dateStyle:"medium",timeStyle:"short"}).format(new Date(value))}
