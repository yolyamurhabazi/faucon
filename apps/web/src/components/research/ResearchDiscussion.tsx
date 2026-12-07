"use client";

import { useState, type FormEvent } from "react";

import { Icon, type IconName } from "@/components/theme/Icon";
import type { ResearchComment, ResearchMetrics, ResearchRecord } from "@/lib/research-api";

type ActionResult = { active: boolean; type?: string; count: number; reused: boolean };
type CommentResult = { comment: ResearchComment; count: number; reused: boolean };
type Envelope<T> = { success: boolean; data?: T; error?: { message?: string }; meta?: { counts?: Partial<ResearchMetrics> } };

const reactions: Array<{ type: string; label: string; icon: IconName }> = [
  { type: "like", label: "J’aime", icon: "heart" },
  { type: "celebrate", label: "Bravo", icon: "award" },
  { type: "support", label: "Soutien", icon: "people" },
  { type: "insightful", label: "Pertinent", icon: "magic-star" },
];

function csrfToken() {
  const item = document.cookie.split("; ").find((value) => value.startsWith("lms_csrf_v3="));
  return item ? decodeURIComponent(item.slice(item.indexOf("=") + 1)) : "";
}

async function mutate<T>(path: string, body: unknown) {
  const response = await fetch(path, {
    method: "POST",
    credentials: "same-origin",
    cache: "no-store",
    headers: {
      Accept: "application/json",
      "Content-Type": "application/json",
      "X-CSRF-Token": csrfToken(),
      "Idempotency-Key": crypto.randomUUID(),
    },
    body: JSON.stringify(body),
  });
  const payload = await response.json() as Envelope<T>;
  if (response.status === 401) openLogin();
  if (!response.ok || !payload.success || payload.data === undefined) {
    throw new Error(payload.error?.message ?? "Action impossible pour le moment.");
  }
  return payload;
}

function openLogin() {
  window.dispatchEvent(new CustomEvent("auth:open", { detail: { mode: "login", redirect: window.location.pathname + window.location.search } }));
}

export function ResearchDiscussion({ record }: { record: Pick<ResearchRecord, "public_id" | "comments" | "metrics" | "viewer"> }) {
  const [comments, setComments] = useState(record.comments ?? []);
  const [metrics, setMetrics] = useState(record.metrics);
  const [viewer, setViewer] = useState(record.viewer);
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState("");
  const [message, setMessage] = useState("");
  const [reportTarget, setReportTarget] = useState<{ kind: "record" | "comment"; id: string } | null>(null);

  async function react(type: string) {
    if (!viewer.authenticated) return openLogin();
    if (busy) return;
    const previousViewer = viewer;
    const previousMetrics = metrics;
    const nextCount = viewer.reaction === type ? metrics.reactions - 1 : viewer.reaction ? metrics.reactions : metrics.reactions + 1;
    setViewer((value) => ({ ...value, reaction: value.reaction === type ? undefined : type }));
    setMetrics((value) => ({ ...value, reactions: Math.max(0, nextCount) }));
    setBusy("reaction");
    setMessage("");
    try {
      const result = await mutate<ActionResult>(`/api/v3/research/${record.public_id}/reactions`, { type });
      setViewer((value) => ({ ...value, reaction: result.data!.active ? result.data!.type : undefined }));
      setMetrics((value) => ({ ...value, reactions: result.data!.count }));
    } catch (error) {
      setViewer(previousViewer);
      setMetrics(previousMetrics);
      setMessage(error instanceof Error ? error.message : "Réaction impossible.");
    } finally {
      setBusy("");
    }
  }

  async function bookmark() {
    if (!viewer.authenticated) return openLogin();
    if (busy) return;
    const previousViewer = viewer;
    const previousMetrics = metrics;
    setViewer((value) => ({ ...value, bookmarked: !value.bookmarked }));
    setMetrics((value) => ({ ...value, bookmarks: Math.max(0, value.bookmarks + (viewer.bookmarked ? -1 : 1)) }));
    setBusy("bookmark");
    setMessage("");
    try {
      const result = await mutate<ActionResult>(`/api/v3/research/${record.public_id}/bookmark`, {});
      setViewer((value) => ({ ...value, bookmarked: result.data!.active }));
      setMetrics((value) => ({ ...value, bookmarks: result.data!.count }));
    } catch (error) {
      setViewer(previousViewer);
      setMetrics(previousMetrics);
      setMessage(error instanceof Error ? error.message : "Enregistrement impossible.");
    } finally {
      setBusy("");
    }
  }

  async function addComment(value: string, parentID = "") {
    const result = await mutate<CommentResult>(`/api/v3/research/${record.public_id}/comments`, { body: value, parent_public_id: parentID });
    setComments((current) => parentID
      ? current.map((comment) => comment.public_id === parentID ? { ...comment, replies: [...comment.replies, result.data!.comment] } : comment)
      : [...current, result.data!.comment]);
    setMetrics((current) => ({ ...current, comments: result.data!.count }));
  }

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!viewer.authenticated) return openLogin();
    const value = body.trim();
    if (!value || busy) return;
    setBusy("comment");
    setMessage("");
    try {
      await addComment(value);
      setBody("");
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Commentaire impossible.");
    } finally {
      setBusy("");
    }
  }

  async function reactComment(commentID: string, type: string) {
    if (!viewer.authenticated) return openLogin();
    const result = await mutate<ActionResult>(`/api/v3/research/comments/${commentID}/reactions`, { type });
    const update = (items: ResearchComment[]): ResearchComment[] => items.map((item) => item.public_id === commentID
      ? { ...item, reactions: result.data!.count, viewer_reaction: result.data!.active ? result.data!.type : undefined }
      : { ...item, replies: update(item.replies) });
    setComments(update);
  }

  return (
    <section className="bg-white rounded-24 p-24 mt-24" aria-labelledby="research-discussion-title">
      <h2 className="ui-module-heading font-20 font-weight-bold" id="research-discussion-title"><Icon name="messages" size={22} />Discussion</h2>
      <div className="d-flex flex-wrap align-items-center gap-8 mt-16 border-bottom-gray-200 pb-16">
        {reactions.map((reaction) => (
          <button aria-pressed={viewer.reaction === reaction.type} className={`ui-action btn btn-sm ${viewer.reaction === reaction.type ? "btn-primary" : "btn-outline-primary"}`} disabled={busy === "reaction"} key={reaction.type} onClick={() => void react(reaction.type)} type="button">
            <Icon className="ui-action__icon icons" name={reaction.icon} size={17} /><span className="ui-action__label">{reaction.label}</span>
          </button>
        ))}
        <button aria-pressed={viewer.bookmarked} className={`ui-action btn btn-sm ${viewer.bookmarked ? "btn-primary" : "btn-outline-primary"}`} disabled={busy === "bookmark"} onClick={() => void bookmark()} type="button">
          <Icon className="ui-action__icon icons" name="bookmark" size={17} /><span className="ui-action__label">{viewer.bookmarked ? "Enregistré" : "Enregistrer"}</span>
        </button>
        {!viewer.owner ? <button className="ui-action btn btn-sm btn-outline-danger" onClick={() => viewer.authenticated ? setReportTarget({ kind: "record", id: record.public_id }) : openLogin()} type="button"><Icon className="ui-action__icon icons" name="flag" size={17} /><span className="ui-action__label">Signaler</span></button> : null}
        <span className="font-11 text-gray-500 ml-auto">{metrics.reactions} réactions · {metrics.bookmarks} favoris · {metrics.comments} commentaires</span>
      </div>

      {viewer.authenticated ? (
        <form className="d-flex align-items-center gap-8 mt-16" onSubmit={submit}>
          <label className="sr-only" htmlFor="research-comment-body">Votre commentaire</label>
          <textarea className="form-control" id="research-comment-body" maxLength={5000} onChange={(event) => setBody(event.target.value)} placeholder="Posez une question ou partagez une analyse…" rows={2} value={body} />
          <button aria-label="Envoyer le commentaire" className="ui-action btn btn-primary size-44" disabled={busy === "comment" || !body.trim()} type="submit"><Icon className="ui-action__icon icons" name="send-2" size={19} /></button>
        </form>
      ) : (
        <button className="ui-action btn btn-outline-primary mt-16" onClick={openLogin} type="button"><Icon className="ui-action__icon icons" name="user-add" size={20} /><span className="ui-action__label">Connectez-vous pour participer</span></button>
      )}
      {message ? <p className="font-12 text-danger mt-8" role="alert">{message}</p> : null}
      <div aria-live="polite" id="research-comments">
        {comments.length ? comments.map((comment) => <CommentItem authenticated={viewer.authenticated} comment={comment} key={comment.public_id} onReact={reactComment} onReply={addComment} onReport={(id) => setReportTarget({ kind: "comment", id })} />) : <p className="font-13 text-gray-500 mt-16">Aucun commentaire pour le moment.</p>}
      </div>
      {reportTarget ? <ReportDialog onClose={() => setReportTarget(null)} target={reportTarget} /> : null}
    </section>
  );
}

function CommentItem({ comment, authenticated, reply = false, onReply, onReact, onReport }: { comment: ResearchComment; authenticated: boolean; reply?: boolean; onReply: (body: string, parentID: string) => Promise<void>; onReact: (commentID: string, type: string) => Promise<void>; onReport: (commentID: string) => void }) {
  const [replying, setReplying] = useState(false);
  const [body, setBody] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const initial = comment.author.display_name.trim().charAt(0).toUpperCase() || "U";

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (!authenticated) return openLogin();
    const value = body.trim();
    if (!value || busy) return;
    setBusy(true);
    setMessage("");
    try {
      await onReply(value, comment.public_id);
      setBody("");
      setReplying(false);
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Réponse impossible.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <article className={`ui-comment ${reply ? "ui-comment--reply" : "mt-16 pt-16 border-top-gray-200"}`} id={`research-comment-${comment.public_id}`}>
      <div className={`${reply ? "size-32" : "size-36"} rounded-circle bg-primary text-white d-flex align-items-center justify-content-center font-weight-bold`} aria-hidden="true">{initial}</div>
      <div className="ui-comment__content">
        <div className="ui-comment__bubble">
          <div className="ui-comment__header"><strong className="font-13 text-dark">{comment.author.display_name}</strong><time className="font-10 text-gray-500" dateTime={comment.created_at}>{formatCommentDate(comment.created_at)}</time></div>
          <div className="font-13 mt-4 preserve-lines">{comment.body}</div>
          <div className="d-flex flex-wrap align-items-center gap-8 mt-6">
            <button aria-pressed={comment.viewer_reaction === "like"} className={`ui-action ui-action--compact btn btn-sm ${comment.viewer_reaction === "like" ? "btn-primary" : "btn-outline-primary"}`} onClick={() => authenticated ? void onReact(comment.public_id, "like") : openLogin()} type="button"><Icon name="heart" size={14} /><span>J’aime{comment.reactions > 0 ? ` · ${comment.reactions}` : ""}</span></button>
            {!reply ? <button className="ui-action ui-action--compact btn btn-sm btn-outline-primary" onClick={() => authenticated ? setReplying((value) => !value) : openLogin()} type="button"><Icon name="message-text" size={14} /><span>Répondre</span></button> : null}
            {!comment.owner ? <button aria-label="Signaler ce commentaire" className="ui-action ui-action--compact btn btn-sm btn-outline-danger" onClick={() => authenticated ? onReport(comment.public_id) : openLogin()} type="button"><Icon name="flag" size={14} /><span>Signaler</span></button> : null}
          </div>
        </div>
        {replying ? <form className="d-flex gap-6 mt-8" onSubmit={submit}><input aria-label="Votre réponse" autoFocus className="form-control" maxLength={5000} onChange={(event) => setBody(event.target.value)} placeholder="Écrire une réponse…" value={body} /><button aria-label="Envoyer la réponse" className="btn btn-primary size-40" disabled={busy || !body.trim()} type="submit"><Icon name="send-2" size={17} /></button></form> : null}
        {message ? <p className="font-11 text-danger mt-6" role="alert">{message}</p> : null}
        {comment.replies.map((child) => <CommentItem authenticated={authenticated} comment={child} key={child.public_id} onReact={onReact} onReply={onReply} onReport={onReport} reply />)}
      </div>
    </article>
  );
}

const reportReasons = [
  ["spam", "Spam ou contenu répétitif"], ["harassment", "Harcèlement"], ["dangerous_link", "Lien dangereux"],
  ["copyright", "Droit d’auteur"], ["misinformation", "Information trompeuse"], ["privacy", "Vie privée"], ["other", "Autre motif"],
] as const;

function ReportDialog({ target, onClose }: { target: { kind: "record" | "comment"; id: string }; onClose: () => void }) {
  const [reason, setReason] = useState("spam");
  const [details, setDetails] = useState("");
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (busy || (reason === "other" && details.trim().length < 10)) return;
    setBusy(true); setMessage("");
    try {
      const path = target.kind === "record" ? `/api/v3/research/${target.id}/reports` : `/api/v3/research/comments/${target.id}/reports`;
      await mutate<{ public_id: string; status: string; reused: boolean }>(path, { reason, details: details.trim() });
      onClose();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Signalement impossible.");
    } finally { setBusy(false); }
  }
  return <div aria-labelledby="research-report-title" aria-modal="true" className="ui-confirm-backdrop" role="dialog">
    <form className="ui-confirm-card bg-white rounded-24 p-24" onSubmit={submit}>
      <header className="d-flex align-items-center justify-content-between"><h3 className="font-18 mb-0" id="research-report-title"><Icon name="flag" size={20} /> Signaler ce contenu</h3><button aria-label="Fermer" className="btn btn-sm btn-outline-secondary" disabled={busy} onClick={onClose} type="button"><Icon name="close-circle" size={18} /></button></header>
      <p className="font-12 text-gray-500 mt-12">Le signalement sera examiné par un modérateur. L’auteur ne verra pas votre identité.</p>
      <label className="d-block mt-12"><span className="font-12 font-weight-bold">Motif</span><select className="form-control mt-6" onChange={(event) => setReason(event.target.value)} value={reason}>{reportReasons.map(([value, label]) => <option key={value} value={value}>{label}</option>)}</select></label>
      <label className="d-block mt-12"><span className="font-12 font-weight-bold">Précisions {reason === "other" ? "(obligatoires)" : "(facultatives)"}</span><textarea className="form-control mt-6" maxLength={2000} onChange={(event) => setDetails(event.target.value)} rows={4} value={details} /></label>
      {message ? <p className="font-12 text-danger mt-8" role="alert">{message}</p> : null}
      <footer className="d-flex justify-content-end gap-8 mt-16"><button className="btn btn-outline-secondary" disabled={busy} onClick={onClose} type="button">Annuler</button><button className="btn btn-danger" disabled={busy || (reason === "other" && details.trim().length < 10)} type="submit"><Icon name={busy ? "refresh-2" : "flag"} size={17} /> Envoyer</button></footer>
    </form>
  </div>;
}

function formatCommentDate(value: string) {
  return new Intl.DateTimeFormat("fr-FR", { dateStyle: "medium", timeStyle: "short" }).format(new Date(value));
}
