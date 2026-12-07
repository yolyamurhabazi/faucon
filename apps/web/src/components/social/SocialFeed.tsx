"use client";

/* eslint-disable @next/next/no-img-element -- protected/user media are streamed by the authorized Go endpoint and retain their native dimensions */

import Link from "next/link";
import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { SocialComment, SocialEnvelope, SocialFeedData, SocialInitialData, SocialMedia, SocialPost, SocialStory } from "@/lib/social-types";

const reactionChoices: Array<{ type: string; icon: IconName; label: string }> = [
  { type: "like", icon: "heart", label: "J’aime" },
  { type: "celebrate", icon: "award", label: "Bravo" },
  { type: "support", icon: "people", label: "Soutien" },
  { type: "insightful", icon: "magic-star", label: "Pertinent" },
];

function csrfToken() {
  const item = document.cookie.split("; ").find((value) => value.startsWith("lms_csrf_v3="));
  return item ? decodeURIComponent(item.slice(item.indexOf("=") + 1)) : "";
}

async function requestSocial<T>(path: string, init: RequestInit = {}) {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.method && init.method !== "GET") {
    headers.set("Content-Type", "application/json");
    headers.set("X-CSRF-Token", csrfToken());
    if (!headers.has("Idempotency-Key")) headers.set("Idempotency-Key", crypto.randomUUID());
  }
  const response = await fetch(path, { ...init, headers, credentials: "same-origin", cache: "no-store" });
  const payload = await response.json() as SocialEnvelope<T>;
  if (response.status === 401) {
    window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname + window.location.search } }));
  }
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "Action impossible pour le moment.");
  return payload;
}

function Avatar({ author, size = 44 }: { author: SocialPost["author"]; size?: number }) {
  const [failed, setFailed] = useState(false);
  const initials = author.display_name.split(/\s+/).filter(Boolean).slice(0, 2).map((value) => value[0]?.toUpperCase()).join("") || "U";
  const content = author.avatar && !failed
    ? <img alt="" height={size} onError={() => setFailed(true)} src={author.avatar} width={size} />
    : <span aria-hidden="true">{initials}</span>;
  return author.portfolio_url ? <a aria-label={`Voir le profil de ${author.display_name}`} className="social-avatar" href={author.portfolio_url} style={{ height: size, width: size }}>{content}</a>
    : <span className="social-avatar" style={{ height: size, width: size }}>{content}</span>;
}

function ExpandableText({ text, detail = false }: { text: string; detail?: boolean }) {
  const ref = useRef<HTMLParagraphElement>(null);
  const [expanded, setExpanded] = useState(detail);
  const [overflow, setOverflow] = useState(false);
  useEffect(() => {
    if (detail) return;
    const element = ref.current;
    if (!element) return;
    const check = () => { if (!expanded) setOverflow(element.scrollHeight > element.clientHeight + 2); };
    check();
    const observer = new ResizeObserver(check);
    observer.observe(element);
    return () => observer.disconnect();
  }, [detail, expanded, text]);
  return <div className={`social-expandable ${expanded ? "is-expanded" : ""}`}><p ref={ref}>{text}</p>{!detail && (overflow || expanded) ? <button aria-expanded={expanded} onClick={() => setExpanded((value) => !value)} type="button">{expanded ? "Voir moins" : "Voir plus"}</button> : null}</div>;
}

function Popover({ label, icon = "more", text, active = false, children }: { label: string; icon?: IconName; text?: string; active?: boolean; children: (close: () => void) => ReactNode }) {
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const outside = (event: PointerEvent) => { if (!ref.current?.contains(event.target as Node)) setOpen(false); };
    const escape = (event: KeyboardEvent) => { if (event.key === "Escape") setOpen(false); };
    document.addEventListener("pointerdown", outside);
    document.addEventListener("keydown", escape);
    return () => { document.removeEventListener("pointerdown", outside); document.removeEventListener("keydown", escape); };
  }, [open]);
  return <div className={`social-popover ${text ? "social-popover--action" : ""}`} ref={ref}><button aria-expanded={open} aria-haspopup="menu" aria-label={label} className={`${text ? "" : "social-icon-button"} ${active ? "is-active" : ""}`} onClick={() => setOpen((value) => !value)} type="button"><Icon name={icon} size={text ? 20 : 22} />{text ? <span>{text}</span> : null}</button>{open ? <div className="social-popover__menu" role="menu">{children(() => setOpen(false))}</div> : null}</div>;
}

function Video({ media }: { media: SocialMedia }) {
  const ref = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    const video = ref.current;
    if (!video) return;
    const observer = new IntersectionObserver(([entry]) => {
      const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
      const saveData = (navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData;
      if (entry.intersectionRatio >= 0.65 && !reduced && !saveData && document.visibilityState === "visible") {
        document.querySelectorAll<HTMLVideoElement>(".social-post-video").forEach((item) => { if (item !== video) item.pause(); });
        void video.play().catch(() => undefined);
      } else video.pause();
    }, { threshold: [0.25, 0.65, 1] });
    observer.observe(video);
    return () => { observer.disconnect(); video.pause(); };
  }, []);
  return <video className="social-post-video" controls muted playsInline poster={media.poster_url} preload="metadata" ref={ref}><source src={media.original_url} type={media.mime_type ?? "video/mp4"} /></video>;
}

function MediaGallery({ media }: { media: SocialMedia[] }) {
  const visible = media.filter((item) => item.status === "ready").slice(0, 4);
  if (!visible.length) return null;
  return <div className={`social-media social-media--${Math.min(visible.length, 4)}`}>{visible.map((item) => <div className="social-media__item" key={item.public_id}>{item.type === "image" ? <img alt={item.alt_text ?? item.caption ?? ""} loading="lazy" src={item.original_url} /> : item.type === "video" ? <Video media={item} /> : <a href={item.external_url ?? item.original_url} rel="noreferrer" target="_blank"><Icon name="document" size={28} /><span>{item.caption || "Ouvrir le document"}</span></a>}</div>)}</div>;
}

function CommentItem({ comment, authenticated, onReply, onReact }: { comment: SocialComment; authenticated: boolean; onReply: (parent: string, body: string) => Promise<void>; onReact: (id: string, type: string) => Promise<void> }) {
  const [replying, setReplying] = useState(false);
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!body.trim() || busy) return;
    setBusy(true);
    try { await onReply(comment.public_id, body.trim()); setBody(""); setReplying(false); } finally { setBusy(false); }
  };
  return <article className="social-comment"><Avatar author={comment.author} size={34} /><div className="social-comment__main"><div className="social-comment__bubble"><strong>{comment.author.display_name}</strong><p>{comment.body}</p></div><div className="social-comment__meta"><button className={comment.viewer_reaction ? "is-active" : ""} onClick={() => void onReact(comment.public_id, "like")} type="button">J’aime</button>{comment.reactions_count > 0 ? <span>{comment.reactions_count}</span> : null}{authenticated ? <button onClick={() => setReplying((value) => !value)} type="button">Répondre</button> : null}<time>{formatDate(comment.created_at)}</time></div>{replying ? <form className="social-comment-form social-comment-form--reply" onSubmit={submit}><input aria-label="Votre réponse" autoFocus maxLength={5000} onChange={(event) => setBody(event.target.value)} placeholder="Écrire une réponse…" value={body} /><button aria-label="Envoyer" disabled={busy || !body.trim()} type="submit"><Icon name="send-2" size={18} /></button></form> : null}{comment.replies.map((reply) => <CommentItem authenticated={authenticated} comment={reply} key={reply.public_id} onReact={onReact} onReply={onReply} />)}</div></article>;
}

function PostCard({ post, authenticated, detail = false, onChange }: { post: SocialPost; authenticated: boolean; detail?: boolean; onChange: (post: SocialPost) => void }) {
  const [commentsOpen, setCommentsOpen] = useState(detail);
  const [comment, setComment] = useState("");
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const update = (next: SocialPost | ((current: SocialPost) => SocialPost)) => onChange(typeof next === "function" ? next(post) : next);
  const requireAuth = () => {
    if (authenticated) return true;
    window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname + window.location.search } }));
    return false;
  };
  const react = async (type: string) => {
    if (!requireAuth() || busy) return;
    const previous = post;
    const current = post.viewer.reaction;
    const count = current === type ? post.counts.reactions - 1 : current ? post.counts.reactions : post.counts.reactions + 1;
    update({ ...post, viewer: { ...post.viewer, reaction: current === type ? undefined : type }, counts: { ...post.counts, reactions: Math.max(0, count) } });
    setBusy("reaction"); setMessage("");
    try {
      const result = await requestSocial<{ active: boolean; type: string; count: number }>(`/api/v3/social/posts/${post.public_id}/reactions`, { method: "POST", body: JSON.stringify({ type }) });
      update((value) => ({ ...value, viewer: { ...value.viewer, reaction: result.data!.active ? result.data!.type : undefined }, counts: { ...value.counts, reactions: result.data!.count } }));
    } catch (error) { update(previous); setMessage(error instanceof Error ? error.message : "Action impossible."); } finally { setBusy(""); }
  };
  const bookmark = async () => {
    if (!requireAuth() || busy) return;
    const previous = post;
    update({ ...post, viewer: { ...post.viewer, bookmarked: !post.viewer.bookmarked } }); setBusy("bookmark");
    try { const result = await requestSocial<{ active: boolean }>(`/api/v3/social/posts/${post.public_id}/bookmark`, { method: "POST", body: "{}" }); update((value) => ({ ...value, viewer: { ...value.viewer, bookmarked: result.data!.active } })); }
    catch (error) { update(previous); setMessage(error instanceof Error ? error.message : "Action impossible."); } finally { setBusy(""); }
  };
  const addComment = async (body: string, parent = "") => {
    if (!requireAuth()) return;
    const result = await requestSocial<{ comment: SocialComment }>(`/api/v3/social/posts/${post.public_id}/comments`, { method: "POST", body: JSON.stringify({ body, parent_public_id: parent }) });
    update((value) => ({ ...value, comments: parent ? value.comments.map((item) => item.public_id === parent ? { ...item, replies: [...item.replies, result.data!.comment] } : item) : [...value.comments, result.data!.comment], counts: { ...value.counts, comments: result.meta?.counts?.comments ?? value.counts.comments + 1 } }));
    setCommentsOpen(true);
  };
  const submitComment = async (event: FormEvent) => {
    event.preventDefault();
    if (!comment.trim() || busy) return;
    setBusy("comment"); setMessage("");
    try { await addComment(comment.trim()); setComment(""); } catch (error) { setMessage(error instanceof Error ? error.message : "Commentaire impossible."); } finally { setBusy(""); }
  };
  const reactComment = async (id: string, type: string) => {
    if (!requireAuth()) return;
    const result = await requestSocial<{ active: boolean; type: string; count: number }>(`/api/v3/social/comments/${id}/reactions`, { method: "POST", body: JSON.stringify({ type }) });
    const apply = (items: SocialComment[]): SocialComment[] => items.map((item) => item.public_id === id ? { ...item, viewer_reaction: result.data!.active ? result.data!.type : undefined, reactions_count: result.data!.count } : { ...item, replies: apply(item.replies) });
    update((value) => ({ ...value, comments: apply(value.comments) }));
  };
  const share = async () => {
    const url = post.url || `${location.origin}/network/posts/${post.public_id}`;
    const canUseNativeShare = typeof Reflect.get(navigator, "share") === "function";
    try {
      if (canUseNativeShare) await navigator.share({ title: post.author.display_name, text: post.body, url });
      else await navigator.clipboard.writeText(url);
      if (authenticated) {
        const result = await requestSocial<{ count: number }>(`/api/v3/social/posts/${post.public_id}/shares`, { method: "POST", body: JSON.stringify({ type: canUseNativeShare ? "share" : "copy", destination: canUseNativeShare ? "native" : "copy" }) });
        update((value) => ({ ...value, counts: { ...value.counts, shares: result.data!.count } }));
      }
      setMessage(canUseNativeShare ? "Publication partagée." : "Lien copié.");
    } catch (error) { if ((error as DOMException)?.name !== "AbortError") setMessage("Le partage n’a pas abouti."); }
  };
  return <article className="social-post-card" data-post-id={post.public_id}><header className="social-post-card__header"><Avatar author={post.author} /><div className="social-post-card__identity"><strong>{post.author.display_name}</strong><small>{formatDate(post.published_at)} · {visibilityLabel(post.visibility)}</small></div><Popover label="Plus d’actions">{(close) => <><Link href={`/network/posts/${post.public_id}`} onClick={close} role="menuitem"><Icon name="eye" size={18} /><span>Ouvrir la publication</span></Link><button onClick={() => { close(); void share(); }} role="menuitem" type="button"><Icon name="document-copy" size={18} /><span>Copier ou partager</span></button></>}</Popover></header>{post.body ? <ExpandableText detail={detail} text={post.body} /> : null}<MediaGallery media={post.media} /><div className="social-post-card__counts"><span>{post.counts.reactions > 0 ? `${post.counts.reactions} réaction${post.counts.reactions > 1 ? "s" : ""}` : ""}</span><span>{post.counts.comments > 0 ? `${post.counts.comments} commentaire${post.counts.comments > 1 ? "s" : ""}` : ""}{post.counts.shares > 0 ? ` · ${post.counts.shares} partage${post.counts.shares > 1 ? "s" : ""}` : ""}</span></div><div className="social-post-card__actions"><Popover active={!!post.viewer.reaction} icon="heart" label={post.viewer.reaction ? "Changer de réaction" : "Réagir"} text={reactionLabel(post.viewer.reaction)}>{(close) => <>{reactionChoices.map((choice) => <button className={post.viewer.reaction === choice.type ? "is-active" : ""} key={choice.type} onClick={() => { close(); void react(choice.type); }} role="menuitem" type="button"><Icon name={choice.icon} size={19} /><span>{choice.label}</span></button>)}</>}</Popover><button onClick={() => setCommentsOpen((value) => !value)} type="button"><Icon name="message-text" size={20} /><span>Commenter</span></button><button className={post.viewer.bookmarked ? "is-active" : ""} disabled={busy === "bookmark"} onClick={() => void bookmark()} type="button"><Icon name="bookmark" size={20} /><span>Enregistrer</span></button><button onClick={() => void share()} type="button"><Icon name="share" size={20} /><span>Partager</span></button></div>{message ? <p className="social-status" role="status">{message}</p> : null}{commentsOpen ? <section className="social-comments" aria-label="Commentaires">{post.comments_enabled ? <form className="social-comment-form" onSubmit={submitComment}><input aria-label="Votre commentaire" maxLength={5000} onChange={(event) => setComment(event.target.value)} placeholder={authenticated ? "Écrire un commentaire…" : "Connectez-vous pour commenter"} readOnly={!authenticated} value={comment} /><button aria-label="Envoyer" disabled={busy === "comment" || !comment.trim()} type="submit"><Icon name="send-2" size={19} /></button></form> : <p>Les commentaires sont désactivés.</p>}{post.comments.map((item) => <CommentItem authenticated={authenticated} comment={item} key={item.public_id} onReact={reactComment} onReply={addComment} />)}</section> : null}</article>;
}

function StoryRail({ stories }: { stories: SocialStory[] }) {
  const [active, setActive] = useState<SocialStory | null>(null);
  if (!stories.length) return null;
  return <><div className="social-stories" aria-label="Stories">{stories.map((story) => <button key={story.public_id} onClick={() => setActive(story)} type="button"><span><img alt="" src={story.media_url} /></span><strong>{story.author.display_name}</strong></button>)}</div>{active ? <div className="social-story-viewer" role="dialog" aria-modal="true"><button aria-label="Fermer" className="social-story-viewer__backdrop" onClick={() => setActive(null)} type="button" /><div>{active.media_type === "video" ? <video autoPlay controls playsInline src={active.media_url} /> : <img alt={active.caption ?? ""} src={active.media_url} />}<strong>{active.author.display_name}</strong><button aria-label="Fermer" onClick={() => setActive(null)} type="button"><Icon name="close-circle" size={26} /></button></div></div> : null}</>;
}

function Composer({ onCreated }: { onCreated: (post: SocialPost) => void }) {
  const [body, setBody] = useState("");
  const [visibility, setVisibility] = useState("public");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const submit = async (event: FormEvent) => {
    event.preventDefault();
    if (!body.trim() || busy) return;
    setBusy(true); setMessage("");
    try {
      const result = await requestSocial<{ post: SocialPost }>("/api/v3/social/posts", { method: "POST", body: JSON.stringify({ body: body.trim(), language: document.documentElement.lang || "fr", visibility, comments_enabled: true }) });
      onCreated(result.data!.post); setBody("");
    } catch (error) { setMessage(error instanceof Error ? error.message : "Publication impossible."); } finally { setBusy(false); }
  };
  return <form className="social-composer" onSubmit={submit}><div className="social-composer__body"><span className="social-composer__avatar"><Icon name="profile-circle" size={28} /></span><textarea aria-label="Votre publication" maxLength={10000} onChange={(event) => setBody(event.target.value)} placeholder="Quoi de neuf dans votre parcours ?" rows={2} value={body} /></div><footer><span><Icon name="document" size={19} /> Texte</span><select aria-label="Visibilité" onChange={(event) => setVisibility(event.target.value)} value={visibility}><option value="public">Public</option><option value="connections">Connexions</option><option value="private">Privé</option></select><button className="btn btn-primary" disabled={busy || !body.trim()} type="submit"><Icon name="send-2" size={18} /><span>{busy ? "Publication…" : "Publier"}</span></button></footer>{message ? <p className="social-status" role="alert">{message}</p> : null}</form>;
}

export function SocialFeed({ initial, search = "" }: { initial: SocialInitialData; search?: string }) {
  const [data, setData] = useState(initial.feed);
  const [authenticated, setAuthenticated] = useState(initial.authenticated);
  const [loading, setLoading] = useState(false);
  const loadingRef = useRef(false);
  const sentinel = useRef<HTMLDivElement>(null);
  const dataRef = useRef(data);
  useEffect(() => { dataRef.current = data; }, [data]);
  const load = useCallback(async (append = false, tab = dataRef.current.tab) => {
    if (loadingRef.current || (append && !dataRef.current.has_more)) return;
    loadingRef.current = true;
    setLoading(true);
    try {
      const query = new URLSearchParams({ tab, limit: "12" });
      if (search.trim()) query.set("search", search.trim());
      if (append && dataRef.current.next_cursor) query.set("cursor", dataRef.current.next_cursor);
      const result = await requestSocial<SocialFeedData>(`/api/v3/social/feed?${query}`);
      setAuthenticated(result.meta?.authenticated === true);
      setData((current) => ({ ...result.data!, posts: append ? [...current.posts, ...result.data!.posts.filter((post) => !current.posts.some((old) => old.public_id === post.public_id))] : result.data!.posts }));
      if (!append) {
        const locationQuery = new URLSearchParams();
        if (tab !== "for_you") locationQuery.set("tab", tab);
        if (search.trim()) locationQuery.set("search", search.trim());
        history.replaceState({ socialTab: tab }, "", locationQuery.size ? `/?${locationQuery}` : "/");
      }
    } finally { loadingRef.current = false; setLoading(false); }
  }, [search]);
  useEffect(() => {
    const authenticatedHandler = () => { setAuthenticated(true); void load(false, dataRef.current.tab); };
    window.addEventListener("identity:authenticated", authenticatedHandler);
    return () => window.removeEventListener("identity:authenticated", authenticatedHandler);
  }, [load]);
  useEffect(() => {
    const observer = new IntersectionObserver(([entry]) => { if (entry.isIntersecting) void load(true); }, { rootMargin: "500px" });
    if (sentinel.current) observer.observe(sentinel.current);
    return () => observer.disconnect();
  }, [load]);
  useEffect(() => {
    let timer = 0;
    let stopped = false;
    const poll = async () => {
      if (stopped) return;
      if (document.visibilityState === "visible") {
        try {
          const result = await requestSocial<Array<{ id: number; type: string }>>(`/api/v3/social/events?after=${dataRef.current.last_event_id}&limit=50`);
          const last = result.meta?.last_event_id ?? dataRef.current.last_event_id;
          if (result.data!.length) await load(false, dataRef.current.tab);
          else setData((current) => ({ ...current, last_event_id: last }));
        } catch { /* polling is a transparent fallback */ }
      }
      timer = window.setTimeout(poll, 15_000);
    };
    timer = window.setTimeout(poll, 15_000);
    return () => { stopped = true; window.clearTimeout(timer); };
  }, [load]);
  const tabs = [{ id: "for_you", label: "Pour vous" }, { id: "following", label: "Abonnements" }, { id: "latest", label: "Récent" }, { id: "videos", label: "Vidéos" }, ...(authenticated ? [{ id: "drafts", label: "Brouillons" }] : [])];
  return <section className="social-feed" aria-busy={loading} aria-labelledby="social-feed-title"><h1 className="sr-only" id="social-feed-title">Accueil professionnel</h1><nav aria-label="Fil professionnel" className="social-feed-tabs">{tabs.map((tab) => <button className={data.tab === tab.id ? "is-active" : ""} key={tab.id} onClick={() => void load(false, tab.id)} type="button">{tab.label}</button>)}</nav>{loading ? <div className="social-feed-progress" /> : null}<StoryRail stories={data.stories} />{authenticated ? <Composer onCreated={(post) => setData((current) => ({ ...current, posts: [post, ...current.posts] }))} /> : <a className="social-signin" href="/login"><span><strong>Partagez votre progression</strong><small>Connectez-vous pour publier, commenter et créer des relations professionnelles.</small></span><span className="btn btn-primary">Connexion</span></a>}<div className="social-feed-list">{data.posts.map((post) => <PostCard authenticated={authenticated} key={post.public_id} post={post} onChange={(changed) => setData((current) => ({ ...current, posts: current.posts.map((item) => item.public_id === changed.public_id ? changed : item) }))} />)}</div>{!data.posts.length && !loading ? <div className="social-feed-empty"><Icon name="message-text" size={32} /><strong>Aucune publication ici pour le moment.</strong><span>Essayez un autre onglet ou publiez la première actualité.</span></div> : null}{data.has_more ? <button className="social-load-more" disabled={loading} onClick={() => void load(true)} type="button">{loading ? "Chargement…" : "Charger plus"}</button> : null}<div ref={sentinel} /></section>;
}

export function SocialPostDetail({ post, authenticated }: { post: SocialPost; authenticated: boolean }) {
  const [current, setCurrent] = useState(post);
  return <section className="social-feed social-post-detail"><h1 className="sr-only">Publication de {current.author.display_name}</h1><PostCard authenticated={authenticated} detail onChange={setCurrent} post={current} /></section>;
}

function formatDate(value: string) {
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? "" : new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(date);
}

function visibilityLabel(value: string) { return value === "connections" ? "connexions" : value === "private" ? "privé" : "public"; }
function reactionLabel(value?: string) { return reactionChoices.find((item) => item.type === value)?.label ?? "J’aime"; }
