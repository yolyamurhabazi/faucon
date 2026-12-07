"use client";

import { useEffect, useState } from "react";

import { Icon } from "@/components/theme/Icon";

interface IdentityResponse {
  success?: boolean;
  data?: { id?: string };
}

export function JobActions({ creatorID, expired, path }: { creatorID: string; expired: boolean; path: string }) {
  const [copied,setCopied]=useState(false);
  const [viewerID,setViewerID]=useState<string | null>(null);

  useEffect(()=>{
    const controller=new AbortController();
    void fetch("/api/v3/auth/me",{credentials:"same-origin",cache:"no-store",headers:{Accept:"application/json"},signal:controller.signal})
      .then(async response=>response.ok?await response.json() as IdentityResponse:null)
      .then(payload=>setViewerID(payload?.success&&payload.data?.id?payload.data.id:null))
      .catch(error=>{if((error as DOMException).name!=="AbortError")setViewerID(null);});
    return()=>controller.abort();
  },[]);

  const share=async()=>{const url=new URL(path,window.location.origin).toString();try{if(navigator.share)await navigator.share({title:document.title,url});else{await navigator.clipboard.writeText(url);setCopied(true);window.setTimeout(()=>setCopied(false),1800);}}catch(error){if((error as DOMException).name!=="AbortError")setCopied(false);}};
  const ownsJob=viewerID===creatorID;
  return <div className="job-actions"><button className="btn btn-outline-primary" onClick={()=>void share()} type="button"><Icon name={copied?"tick-circle":"share"} size={18}/>{copied?"Lien copié":"Partager"}</button>{ownsJob?<a className="btn btn-primary" href={`/panel${path}/applications`}><Icon name="people" size={18}/>Gérer les candidatures</a>:expired?<span className="job-actions__closed"><Icon name="clock-1" size={18}/>Candidatures clôturées</span>:<a className="btn btn-primary" href={`${path}/apply`}><Icon name="send-2" size={18}/>Postuler</a>}{viewerID&&!ownsJob?<a className="job-actions__secondary" href="/panel/jobs/applications">Mes candidatures</a>:null}</div>;
}
