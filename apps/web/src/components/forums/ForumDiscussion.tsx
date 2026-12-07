"use client";

import { useRef, useState, type FormEvent } from "react";

import { Icon } from "@/components/theme/Icon";
import { formatForumDate, forumPlainText } from "@/lib/forum-format";
import type { ForumEnvelope, ForumPost, ForumTopicDetail } from "@/lib/forum-types";

export function ForumDiscussion({ initial }: { initial: ForumTopicDetail }) {
  const [detail, setDetail] = useState(initial);
  const [body, setBody] = useState("");
  const [replyTo, setReplyTo] = useState<ForumPost | null>(null);
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const requestID = useRef(crypto.randomUUID());
  const topic = detail.topic;

  async function toggleTopic(action: "like" | "bookmark") {
    if (busy) return;
    const previous = detail;
    const active = action === "like" ? !topic.viewer.liked : !topic.viewer.bookmarked;
    setDetail((value) => ({ ...value, topic: { ...value.topic, viewer: { ...value.topic.viewer, [action === "like" ? "liked" : "bookmarked"]: active }, metrics: action === "like" ? { ...value.topic.metrics, likes: Math.max(0, value.topic.metrics.likes + (active ? 1 : -1)) } : value.topic.metrics } }));
    setBusy(`topic-${action}`); setMessage("");
    try {
      const result = await mutate<{ active: boolean; count?: number }>(`/api/v3/forums/topics/${topic.public_id}/${action}`, {});
      setDetail((value) => ({ ...value, topic: { ...value.topic, viewer: { ...value.topic.viewer, [action === "like" ? "liked" : "bookmarked"]: result.active }, metrics: action === "like" ? { ...value.topic.metrics, likes: result.count ?? value.topic.metrics.likes } : value.topic.metrics } }));
    } catch (caught) { setDetail(previous); setMessage(errorMessage(caught)); } finally { setBusy(""); }
  }

  async function togglePost(post: ForumPost) {
    if (busy) return;
    const previous = detail.posts;
    const active = !post.viewer.liked;
    setDetail((value) => ({ ...value, posts: value.posts.map((item) => item.public_id === post.public_id ? { ...item, likes: Math.max(0, item.likes + (active ? 1 : -1)), viewer: { ...item.viewer, liked: active } } : item) }));
    setBusy(`post-${post.public_id}`); setMessage("");
    try {
      const result = await mutate<{ active: boolean; count?: number }>(`/api/v3/forums/posts/${post.public_id}/like`, {});
      setDetail((value) => ({ ...value, posts: value.posts.map((item) => item.public_id === post.public_id ? { ...item, likes: result.count ?? item.likes, viewer: { ...item.viewer, liked: result.active } } : item) }));
    } catch (caught) { setDetail((value) => ({ ...value, posts: previous })); setMessage(errorMessage(caught)); } finally { setBusy(""); }
  }

  async function submitReply(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy || body.trim().length < 3) return;
    setBusy("reply"); setMessage("");
    try {
      const response = await fetch(`/api/v3/forums/${encodeURIComponent(topic.forum.slug)}/topics/${encodeURIComponent(topic.slug)}/posts`, { method: "POST", credentials: "same-origin", headers: mutationHeaders(requestID.current), body: JSON.stringify({ body: body.trim(), ...(replyTo ? { parent_public_id: replyTo.public_id } : {}) }) });
      const payload = await response.json() as ForumEnvelope<{ post: ForumPost; reused: boolean }>;
      if (response.status === 401) openLogin();
      if (!response.ok || !payload.success || !payload.data?.post) throw new Error(payload.error?.message ?? "La réponse n’a pas été publiée.");
      const post = payload.data.post;
      setDetail((value) => ({ ...value, posts: value.posts.some((item) => item.public_id === post.public_id) ? value.posts : [...value.posts, post], topic: { ...value.topic, metrics: { ...value.topic.metrics, posts: payload.meta?.counts?.posts ?? value.topic.metrics.posts + 1 } } }));
      setBody(""); setReplyTo(null); requestID.current = crypto.randomUUID(); setMessage(payload.data.reused ? "Cette réponse était déjà enregistrée." : "Votre réponse est publiée.");
    } catch (caught) { setMessage(errorMessage(caught)); } finally { setBusy(""); }
  }

  async function share() {
    const url = window.location.href;
    try {
      if (navigator.share) await navigator.share({ title: topic.title, url });
      else { await navigator.clipboard.writeText(url); setMessage("Lien copié."); }
    } catch (caught) { if ((caught as Error).name !== "AbortError") setMessage("Le lien n’a pas pu être partagé."); }
  }

  return <div className="forum-discussion">
    <article className="forum-discussion__topic bg-white rounded-20">
      <header><span className="forum-topic-card__avatar"><Icon name="profile-circle" size={26} /></span><div><strong>{topic.author.display_name}</strong><small>{formatForumDate(topic.created_at)} · {topic.forum.title}</small></div>{topic.pinned ? <span className="forum-pinned"><Icon name="bookmark" size={15} />Épinglée</span> : null}</header>
      <h1>{topic.title}</h1><p>{forumPlainText(topic.description)}</p>
      <div className="forum-discussion__stats"><span><Icon name="eye" size={16} />{topic.metrics.views} vues</span><span><Icon name="message-text" size={16} />{topic.metrics.posts} réponses</span><span><Icon name="people" size={16} />{topic.metrics.participants} participants</span></div>
      <div className="forum-discussion__actions">
        <button aria-pressed={topic.viewer.liked} className={topic.viewer.liked ? "is-active" : ""} disabled={busy !== ""} onClick={() => void toggleTopic("like")} type="button"><Icon name="heart" size={19} /><span>J’aime</span><b>{topic.metrics.likes}</b></button>
        <button aria-pressed={topic.viewer.bookmarked} className={topic.viewer.bookmarked ? "is-active" : ""} disabled={busy !== ""} onClick={() => void toggleTopic("bookmark")} type="button"><Icon name="bookmark" size={19} /><span>Enregistrer</span></button>
        <button onClick={() => void share()} type="button"><Icon name="share" size={19} /><span>Partager</span></button>
      </div>
    </article>
    <section aria-label="Réponses" className="forum-post-list">
      {detail.posts.map((post) => <article className={`forum-post bg-white rounded-20 ${post.parent_public_id ? "is-reply" : ""}`} id={`post-${post.public_id}`} key={post.public_id}>
        <header><span className="forum-topic-card__avatar"><Icon name="profile-circle" size={23} /></span><div><strong>{post.author.display_name}</strong><small>{formatForumDate(post.created_at)}</small></div>{post.pinned ? <span className="forum-pinned"><Icon name="bookmark" size={14} />Épinglée</span> : null}</header>
        {post.parent_public_id ? <small className="forum-post__reply-label"><Icon name="repeat" size={14} />En réponse à un message</small> : null}
        <p>{forumPlainText(post.body)}</p>
        <footer><button aria-pressed={post.viewer.liked} className={post.viewer.liked ? "is-active" : ""} disabled={busy !== ""} onClick={() => void togglePost(post)} type="button"><Icon name="heart" size={17} /><span>J’aime</span><b>{post.likes}</b></button><button disabled={topic.closed} onClick={() => { setReplyTo(post); document.getElementById("forum-reply-body")?.focus(); }} type="button"><Icon name="repeat" size={17} /><span>Répondre</span></button></footer>
      </article>)}
      {detail.posts.length === 0 ? <div className="forum-empty bg-white rounded-20"><Icon name="message-text" size={36} /><strong>Soyez le premier à répondre</strong><span>Partagez une réponse utile et respectueuse.</span></div> : null}
    </section>
    {topic.closed ? <div className="forum-closed-label"><Icon name="archive" size={18} />Cette discussion est fermée.</div> : <form className="forum-reply-composer bg-white rounded-20" onSubmit={submitReply}>
      <div className="forum-composer__heading"><span><Icon name="message-text" size={21} />Votre réponse</span>{replyTo ? <button onClick={() => setReplyTo(null)} type="button"><Icon name="close-circle" size={17} />Annuler la réponse à {replyTo.author.display_name}</button> : null}</div>
      <textarea aria-label="Votre réponse" className="form-control" id="forum-reply-body" maxLength={5000} minLength={3} onChange={(event) => setBody(event.target.value)} placeholder={replyTo ? `Répondre à ${replyTo.author.display_name}…` : "Écrivez une réponse constructive…"} required rows={4} value={body} />
      <div className="forum-composer__actions"><span>{body.length}/5000</span><button className="btn btn-primary" disabled={busy !== "" || body.trim().length < 3} type="submit"><Icon name="send-2" size={18} /><span>{busy === "reply" ? "Envoi…" : "Répondre"}</span></button></div>
    </form>}
    {message ? <p aria-live="polite" className="forum-feedback">{message}</p> : null}
  </div>;
}

async function mutate<T>(url: string, body: object) {
  const response = await fetch(url, { method: "POST", credentials: "same-origin", headers: { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken() }, body: JSON.stringify(body) });
  const payload = await response.json() as ForumEnvelope<T>;
  if (response.status === 401) openLogin();
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message ?? "Action impossible pour le moment.");
  return payload.data;
}
function mutationHeaders(idempotencyKey: string) { return { Accept: "application/json", "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), "Idempotency-Key": idempotencyKey }; }
function csrfToken() { const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? ""; try { return decodeURIComponent(raw); } catch { return raw; } }
function openLogin() { window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname + window.location.search } })); }
function errorMessage(value: unknown) { return value instanceof Error ? value.message : "Action impossible pour le moment."; }
