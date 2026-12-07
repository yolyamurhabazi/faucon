"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { Icon } from "@/components/theme/Icon";
import type {
  MessagingEnvelope,
  MessagingParticipant,
  MessagingRecipientPage,
  MessagingSendResult,
  MessagingWorkspaceData,
  ProfessionalConversation,
  ProfessionalMessage,
} from "@/lib/messaging-types";

const conversationPath = "/panel/professional/messages";

export function MessagingWorkspace({ initial }: { initial: MessagingWorkspaceData }) {
  const [workspace, setWorkspace] = useState(initial);
  const [draft, setDraft] = useState("");
  const [replyTo, setReplyTo] = useState<ProfessionalMessage>();
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [mobileChat, setMobileChat] = useState(Boolean(initial.active_conversation));
  const [showContacts, setShowContacts] = useState(false);
  const [contactQuery, setContactQuery] = useState("");
  const [recipients, setRecipients] = useState<MessagingParticipant[]>([]);
  const [messageQuery, setMessageQuery] = useState("");
  const [searchResults, setSearchResults] = useState<ProfessionalMessage[]>([]);
  const [showActions, setShowActions] = useState(false);
  const messageEnd = useRef<HTMLDivElement>(null);
  const active = workspace.active_conversation;
  const activeID = active?.public_id;

  const replaceConversation = useCallback((conversation: ProfessionalConversation) => {
    setWorkspace((current) => ({
      ...current,
      conversations: current.conversations.some((item) => item.public_id === conversation.public_id)
        ? current.conversations.map((item) => item.public_id === conversation.public_id ? { ...item, ...conversation, messages: undefined } : item)
        : [{ ...conversation, messages: undefined }, ...current.conversations],
      active_conversation: conversation,
      unread_total: Math.max(0, current.unread_total - (current.conversations.find((item) => item.public_id === conversation.public_id)?.unread ?? 0)),
    }));
  }, []);

  const markRead = useCallback(async (conversationID: string) => {
    try {
      await mutate<{ read: boolean }>(`/api/v3/me/conversations/${conversationID}/read`, { method: "POST", body: "{}" });
      setWorkspace((current) => ({
        ...current,
        unread_total: Math.max(0, current.unread_total - (current.conversations.find((item) => item.public_id === conversationID)?.unread ?? 0)),
        conversations: current.conversations.map((item) => item.public_id === conversationID ? { ...item, unread: 0 } : item),
        active_conversation: current.active_conversation?.public_id === conversationID ? { ...current.active_conversation, unread: 0 } : current.active_conversation,
      }));
      window.dispatchEvent(new Event("messaging:updated"));
    } catch {
      // Reading remains available even if the acknowledgement needs the next poll.
    }
  }, []);

  const selectConversation = useCallback(async (conversationID: string, pushHistory = true) => {
    setBusy(true);
    setNotice("");
    try {
      const conversation = await read<ProfessionalConversation>(`/api/v3/me/conversations/${conversationID}?limit=50`);
      replaceConversation(conversation);
      setMobileChat(true);
      setSearchResults([]);
      setMessageQuery("");
      setShowActions(false);
      if (pushHistory) window.history.pushState({ conversationID }, "", `${conversationPath}/${conversationID}`);
      void markRead(conversationID);
    } catch (error) {
      setNotice((error as Error).message);
    } finally {
      setBusy(false);
    }
  }, [markRead, replaceConversation]);

  const refresh = useCallback(async () => {
    if (document.visibilityState === "hidden") return;
    const query = activeID ? `?active=${activeID}&limit=40` : "?limit=40";
    try {
      const updated = await read<MessagingWorkspaceData>(`/api/v3/me/conversations${query}`);
      setWorkspace(updated);
    } catch {
      // The current state remains usable while polling retries later.
    }
  }, [activeID]);

  useEffect(() => {
    messageEnd.current?.scrollIntoView({ block: "end" });
  }, [active?.public_id, active?.messages?.length]);

  useEffect(() => {
    const interval = window.setInterval(() => void refresh(), 15_000);
    const visibility = () => { if (document.visibilityState === "visible") void refresh(); };
    document.addEventListener("visibilitychange", visibility);
    return () => { window.clearInterval(interval); document.removeEventListener("visibilitychange", visibility); };
  }, [refresh]);

  useEffect(() => {
    const popstate = () => {
      const match = window.location.pathname.match(/\/panel\/professional\/messages\/([0-9a-f-]{36})$/i);
      if (match) void selectConversation(match[1], false);
      else setMobileChat(false);
    };
    window.addEventListener("popstate", popstate);
    return () => window.removeEventListener("popstate", popstate);
  }, [selectConversation]);

  const send = async (event: React.FormEvent) => {
    event.preventDefault();
    const body = draft.trim();
    if (!active || !body || busy) return;
    const idempotencyKey = crypto.randomUUID();
    const temporaryID = `pending-${idempotencyKey}`;
    const pending: ProfessionalMessage = { public_id: temporaryID, body, type: "text", sent_at: new Date().toISOString(), mine: true, reply_to: replyTo ? { public_id: replyTo.public_id, body: replyTo.body } : undefined };
    setBusy(true);
    setNotice("");
    setWorkspace((current) => current.active_conversation ? { ...current, active_conversation: { ...current.active_conversation, messages: [...(current.active_conversation.messages ?? []), pending] } } : current);
    try {
      const result = await mutate<MessagingSendResult>(`/api/v3/me/conversations/${active.public_id}/messages`, {
        method: "POST",
        headers: { "Idempotency-Key": idempotencyKey },
        body: JSON.stringify({ body, reply_to_public_id: replyTo?.public_id || undefined }),
      });
      setWorkspace((current) => {
        const selected = current.active_conversation;
        if (!selected) return current;
        const messages = (selected.messages ?? []).map((item) => item.public_id === temporaryID ? result.message : item);
        const updated = { ...selected, messages, last_message: result.message.body, updated_at: result.message.sent_at };
        return { ...current, active_conversation: updated, conversations: current.conversations.map((item) => item.public_id === updated.public_id ? { ...item, last_message: updated.last_message, updated_at: updated.updated_at } : item) };
      });
      setDraft("");
      setReplyTo(undefined);
      window.dispatchEvent(new Event("messaging:updated"));
    } catch (error) {
      setWorkspace((current) => current.active_conversation ? { ...current, active_conversation: { ...current.active_conversation, messages: (current.active_conversation.messages ?? []).filter((item) => item.public_id !== temporaryID) } } : current);
      setNotice((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const loadOlder = async () => {
    if (!active?.next_before || busy) return;
    setBusy(true);
    try {
      const older = await read<ProfessionalConversation>(`/api/v3/me/conversations/${active.public_id}?before=${active.next_before}&limit=50`);
      const known = new Set(active.messages?.map((item) => item.public_id));
      setWorkspace((current) => current.active_conversation ? { ...current, active_conversation: { ...current.active_conversation, messages: [...(older.messages ?? []).filter((item) => !known.has(item.public_id)), ...(current.active_conversation.messages ?? [])], has_more: older.has_more, next_before: older.next_before } } : current);
    } catch (error) { setNotice((error as Error).message); }
    finally { setBusy(false); }
  };

  const updatePreference = async (change: { muted?: boolean; archived?: boolean }) => {
    if (!active) return;
    setBusy(true);
    try {
      const updated = await mutate<ProfessionalConversation>(`/api/v3/me/conversations/${active.public_id}/preferences`, { method: "PATCH", body: JSON.stringify(change) });
      replaceConversation({ ...updated, messages: updated.messages?.length ? updated.messages : active.messages });
      setNotice(change.archived === true ? "Conversation archivée." : change.archived === false ? "Conversation restaurée." : change.muted ? "Notifications mises en sourdine." : "Notifications réactivées.");
    } catch (error) { setNotice((error as Error).message); }
    finally { setBusy(false); setShowActions(false); }
  };

  const findContacts = async (event: React.FormEvent) => {
    event.preventDefault();
    if (contactQuery.trim().length < 2) return;
    setBusy(true);
    try { setRecipients((await read<MessagingRecipientPage>(`/api/v3/me/conversations/recipients?search=${encodeURIComponent(contactQuery.trim())}`)).recipients); }
    catch (error) { setNotice((error as Error).message); }
    finally { setBusy(false); }
  };

  const startConversation = async (recipient: MessagingParticipant) => {
    setBusy(true);
    try {
      const conversation = await mutate<ProfessionalConversation>(`/api/v3/me/messaging/contacts/${encodeURIComponent(recipient.public_id)}/conversation`, { method: "POST", body: "{}" });
      setShowContacts(false);
      setRecipients([]);
      setContactQuery("");
      replaceConversation(conversation);
      setMobileChat(true);
      window.history.pushState({ conversationID: conversation.public_id }, "", `${conversationPath}/${conversation.public_id}`);
    } catch (error) { setNotice((error as Error).message); }
    finally { setBusy(false); }
  };

  const searchMessages = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!active || messageQuery.trim().length < 2) { setSearchResults([]); return; }
    setBusy(true);
    try {
      const result = await read<{ messages: ProfessionalMessage[] }>(`/api/v3/me/conversations/${active.public_id}/search?search=${encodeURIComponent(messageQuery.trim())}`);
      setSearchResults(result.messages);
    } catch (error) { setNotice((error as Error).message); }
    finally { setBusy(false); }
  };

  const mobileBack = () => {
    setMobileChat(false);
    window.history.pushState({}, "", conversationPath);
  };

  return <main className={`messaging-workspace ${mobileChat ? "is-mobile-chat" : ""}`}>
    <section className="messaging-sidebar" aria-label="Conversations">
      <header className="messaging-sidebar__header">
        <div><small>Votre espace</small><h1>Messages</h1></div>
        <button aria-label="Nouvelle conversation" className="messaging-icon-button is-primary" onClick={() => setShowContacts((value) => !value)} title="Nouvelle conversation" type="button"><Icon name="message" size={21}/></button>
      </header>
      {showContacts ? <div className="messaging-contact-search">
        <form onSubmit={findContacts}><Icon name="search-normal" size={18}/><input aria-label="Rechercher un contact" autoFocus maxLength={80} onChange={(event) => setContactQuery(event.target.value)} placeholder="Nom ou métier…" value={contactQuery}/><button aria-label="Rechercher" disabled={busy || contactQuery.trim().length < 2} type="submit"><Icon name="search-status" size={18}/></button></form>
        <div className="messaging-contact-results">{recipients.map((recipient) => <button key={recipient.public_id} onClick={() => void startConversation(recipient)} type="button"><Initials name={recipient.display_name}/><span><strong>{recipient.display_name}</strong><small>{recipient.professional_title || `@${recipient.username || "profil"}`}</small></span><Icon name="send-2" size={18}/></button>)}{recipients.length === 0 && contactQuery.length >= 2 && !busy ? <p>Aucun contact autorisé trouvé.</p> : null}</div>
      </div> : null}
      <div className="messaging-sidebar__summary"><span><Icon name="message-notif" size={17}/> Discussions</span>{workspace.unread_total > 0 ? <strong>{workspace.unread_total} non lu{workspace.unread_total > 1 ? "s" : ""}</strong> : <small>À jour</small>}</div>
      <div className="messaging-conversation-list">
        {workspace.conversations.length ? workspace.conversations.map((conversation) => <button aria-current={active?.public_id === conversation.public_id ? "page" : undefined} className={active?.public_id === conversation.public_id ? "is-active" : ""} key={conversation.public_id} onClick={() => void selectConversation(conversation.public_id)} type="button">
          <Initials name={conversation.title}/><span className="messaging-conversation-list__body"><span><strong>{conversation.title}</strong><time>{shortDate(conversation.updated_at)}</time></span><span><small>{conversation.last_message || "Commencez la discussion"}</small>{conversation.unread > 0 ? <b>{conversation.unread}</b> : conversation.muted ? <Icon name="volume-slash" size={14}/> : null}</span></span>
        </button>) : <div className="messaging-empty-list"><Icon name="messages" size={35}/><strong>Aucune discussion</strong><p>Recherchez un contact professionnel pour commencer.</p></div>}
      </div>
    </section>

    <section className="messaging-thread" aria-label={active ? `Discussion avec ${active.title}` : "Discussion"}>
      {active ? <>
        <header className="messaging-thread__header">
          <button aria-label="Retour aux conversations" className="messaging-icon-button messaging-mobile-back" onClick={mobileBack} type="button"><Icon name="arrow-left" size={21}/></button>
          <Initials name={active.title}/><div><h2>{active.title}</h2><span>{active.participants[0]?.professional_title || "Contact professionnel"}{active.muted ? " · en sourdine" : ""}</span></div>
          <form className="messaging-message-search" onSubmit={searchMessages}><input aria-label="Rechercher dans la discussion" maxLength={120} onChange={(event) => setMessageQuery(event.target.value)} placeholder="Rechercher…" value={messageQuery}/><button aria-label="Rechercher dans la discussion" type="submit"><Icon name="message-search" size={19}/></button></form>
          <div className="messaging-actions"><button aria-expanded={showActions} aria-label="Options de la conversation" className="messaging-icon-button" onClick={() => setShowActions((value) => !value)} type="button"><Icon name="more" size={22}/></button>{showActions ? <div className="messaging-actions__menu"><button onClick={() => void updatePreference({ muted: !active.muted })} type="button"><Icon name="volume-slash" size={17}/>{active.muted ? "Réactiver les notifications" : "Mettre en sourdine"}</button><button onClick={() => void updatePreference({ archived: !active.archived })} type="button"><Icon name="archive" size={17}/>{active.archived ? "Restaurer la conversation" : "Archiver la conversation"}</button></div> : null}</div>
        </header>
        {searchResults.length > 0 ? <div className="messaging-search-results"><header><strong>{searchResults.length} résultat{searchResults.length > 1 ? "s" : ""}</strong><button aria-label="Fermer les résultats" onClick={() => { setSearchResults([]); setMessageQuery(""); }} type="button"><Icon name="close-circle" size={18}/></button></header>{searchResults.map((message) => <button key={message.public_id} onClick={() => setReplyTo(message)} type="button"><span>{message.body}</span><time>{longDate(message.sent_at)}</time></button>)}</div> : null}
        <div className="messaging-thread__messages" role="log" aria-live="polite">
          {active.has_more ? <button className="messaging-load-older" disabled={busy} onClick={() => void loadOlder()} type="button"><Icon name="refresh-2" size={17}/> Charger les messages précédents</button> : null}
          {(active.messages ?? []).length ? active.messages?.map((message) => <MessageBubble key={message.public_id} message={message} onReply={setReplyTo}/>) : <div className="messaging-thread__empty"><Icon name="message-text" size={38}/><h3>Commencez la conversation</h3><p>Vos messages sont visibles uniquement par les membres autorisés.</p></div>}
          <div ref={messageEnd}/>
        </div>
        <footer className="messaging-composer">
          {replyTo ? <div className="messaging-reply-preview"><Icon name="message-text" size={17}/><span><strong>Répondre</strong><small>{replyTo.body}</small></span><button aria-label="Annuler la réponse" onClick={() => setReplyTo(undefined)} type="button"><Icon name="close-circle" size={18}/></button></div> : null}
          <form onSubmit={send}><textarea aria-label="Votre message" maxLength={10000} onChange={(event) => setDraft(event.target.value)} onKeyDown={(event) => { if (event.key === "Enter" && !event.shiftKey) { event.preventDefault(); event.currentTarget.form?.requestSubmit(); } }} placeholder="Écrivez votre message…" rows={1} value={draft}/><button aria-label="Envoyer le message" className="messaging-send-button" disabled={busy || draft.trim().length === 0} title="Envoyer" type="submit"><Icon name="send-2" size={21}/></button></form>
        </footer>
      </> : <div className="messaging-thread__placeholder"><span><Icon name="messages" size={45}/></span><h2>Vos discussions professionnelles</h2><p>Sélectionnez une conversation ou contactez une relation vérifiée.</p><button className="btn btn-primary" onClick={() => setShowContacts(true)} type="button"><Icon name="user-add" size={18}/> Nouveau message</button></div>}
    </section>
    {notice ? <div aria-live="polite" className="messaging-toast"><Icon name="message-text" size={18}/>{notice}<button aria-label="Fermer" onClick={() => setNotice("")} type="button"><Icon name="close-circle" size={17}/></button></div> : null}
  </main>;
}

function MessageBubble({ message, onReply }: { message: ProfessionalMessage; onReply: (message: ProfessionalMessage) => void }) {
  const pending = message.public_id.startsWith("pending-");
  return <article className={`messaging-bubble ${message.mine ? "is-mine" : ""} ${pending ? "is-pending" : ""}`}>
    {!message.mine ? <Initials name={message.sender?.display_name || "Contact"}/> : null}
    <div>{message.reply_to ? <blockquote>{message.reply_to.body}</blockquote> : null}<p>{message.body}</p><footer><time>{pending ? "Envoi…" : longDate(message.sent_at)}</time><button aria-label="Répondre à ce message" onClick={() => onReply(message)} title="Répondre" type="button"><Icon name="message-text" size={14}/></button>{message.mine && !pending ? <Icon name="tick-circle" size={14}/> : null}</footer></div>
  </article>;
}

function Initials({ name }: { name: string }) {
  const label = useMemo(() => name.split(/\s+/).filter(Boolean).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("") || "?", [name]);
  return <span aria-hidden="true" className="messaging-avatar">{label}</span>;
}

async function read<T>(url: string): Promise<T> {
  return request<T>(url, { method: "GET" });
}

async function mutate<T>(url: string, init: RequestInit): Promise<T> {
  return request<T>(url, { ...init, credentials: "same-origin", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrfToken(), ...init.headers } });
}

async function request<T>(url: string, init: RequestInit): Promise<T> {
  const response = await fetch(url, { ...init, credentials: "same-origin", cache: "no-store", headers: { Accept: "application/json", ...init.headers } });
  const payload = await response.json() as MessagingEnvelope<T>;
  if (!response.ok || !payload.success || payload.data === undefined) throw new Error(payload.error?.message || "La messagerie est momentanément indisponible.");
  return payload.data;
}

function csrfToken() {
  const raw = document.cookie.split(";").map((value) => value.trim()).find((value) => value.startsWith("lms_csrf_v3="))?.split("=").slice(1).join("=") ?? "";
  try { return decodeURIComponent(raw); } catch { return raw; }
}

function shortDate(value: string) {
  const date = new Date(value);
  const now = new Date();
  return date.toDateString() === now.toDateString() ? new Intl.DateTimeFormat("fr-FR", { hour: "2-digit", minute: "2-digit" }).format(date) : new Intl.DateTimeFormat("fr-FR", { day: "2-digit", month: "2-digit" }).format(date);
}

function longDate(value: string) {
  return new Intl.DateTimeFormat("fr-FR", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" }).format(new Date(value));
}
