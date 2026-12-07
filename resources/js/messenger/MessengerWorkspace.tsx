import { FormEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Icon } from '../inertia/components/Icon';
import { formData, request } from '../react-shared/http';
import type {
    ConversationDetail,
    ConversationMessage,
    ConversationSummary,
    MessageRecipient,
    MessagingWorkspaceData,
} from '../inertia/types';

type ConversationFilter = 'all' | 'unread' | 'groups' | 'archived';

export interface MessengerLabels extends Record<string, string> {
    title: string;
    search: string;
    all: string;
    unread: string;
    groups: string;
    archived: string;
    noConversations: string;
    selectConversation: string;
    writeMessage: string;
    send: string;
    loadOlder: string;
}

interface Props {
    initialData: MessagingWorkspaceData;
    labels: MessengerLabels;
    username: string;
    realtime?: { enabled: boolean; pollingSeconds: number } | null;
    presentation?: 'page' | 'compact' | 'expanded';
    onClose?: () => void;
    onExpand?: () => void;
    onCompact?: () => void;
    onUnreadChange?: (count: number) => void;
    syncUrl?: boolean;
}

const time = (value?: string | null) => value
    ? new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' }).format(new Date(value))
    : '';

export function MessengerWorkspace({
    initialData,
    labels,
    username,
    realtime,
    presentation = 'page',
    onClose,
    onExpand,
    onCompact,
    onUnreadChange,
    syncUrl = false,
}: Props) {
    const [conversations, setConversations] = useState(initialData.conversations);
    const [active, setActive] = useState(initialData.activeConversation);
    const [unreadTotal, setUnreadTotal] = useState(initialData.unreadTotal);
    const [nextCursor, setNextCursor] = useState(initialData.nextCursor ?? null);
    const [filter, setFilter] = useState<ConversationFilter>('all');
    const [search, setSearch] = useState('');
    const [body, setBody] = useState(() => active ? localStorage.getItem(`message-draft:${active.publicId}`) ?? '' : '');
    const [replyingTo, setReplyingTo] = useState<ConversationMessage | null>(null);
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState('');
    const [compactChat, setCompactChat] = useState(presentation === 'page' && !!initialData.activeConversation);
    const [detailsOpen, setDetailsOpen] = useState(presentation !== 'compact');
    const [menuOpen, setMenuOpen] = useState(false);
    const [composeOpen, setComposeOpen] = useState(false);
    const [recipientSearch, setRecipientSearch] = useState('');
    const [recipients, setRecipients] = useState<MessageRecipient[]>([]);
    const [conversationSearchOpen, setConversationSearchOpen] = useState(false);
    const [conversationSearch, setConversationSearch] = useState('');
    const [messageResults, setMessageResults] = useState<ConversationMessage[]>([]);
    const stream = useRef<HTMLDivElement>(null);
    const pollTimer = useRef<number | undefined>(undefined);

    const updateUnread = useCallback((next: ConversationSummary[]) => {
        const total = next.reduce((sum, item) => sum + item.unread, 0);
        setUnreadTotal(total);
        onUnreadChange?.(total);
    }, [onUnreadChange]);

    const refreshWorkspace = useCallback(async () => {
        const result = await request<MessagingWorkspaceData>('/panel/professional/messages/data');
        setConversations(result.data.conversations);
        setNextCursor(result.data.nextCursor ?? null);
        setUnreadTotal(result.data.unreadTotal);
        onUnreadChange?.(result.data.unreadTotal);
        return result.data;
    }, [onUnreadChange]);

    const loadConversation = useCallback(async (publicId: string, updateAddress = true, silent = false) => {
        if (!silent) setBusy(true);
        setError('');
        try {
            const result = await request<ConversationDetail>(`/panel/professional/messages/${publicId}/data`);
            setActive(result.data);
            setCompactChat(true);
            setBody(localStorage.getItem(`message-draft:${publicId}`) ?? '');
            setReplyingTo(null);
            setConversations(current => {
                const next = current.map(item => item.publicId === publicId ? { ...item, ...result.data, unread: 0 } : item);
                updateUnread(next);
                return next;
            });
            request(`/panel/professional/messages/${publicId}/read`, { method: 'POST' }).catch(() => undefined);
            if (syncUrl && updateAddress) history.pushState({ conversation: publicId }, '', `/panel/professional/messages/${publicId}`);
        } catch (caught) {
            setError((caught as Error).message);
        } finally {
            if (!silent) setBusy(false);
        }
    }, [syncUrl, updateUnread]);

    useEffect(() => {
        onUnreadChange?.(unreadTotal);
    }, []);

    useEffect(() => {
        if (!active) return;
        requestAnimationFrame(() => stream.current?.scrollTo({ top: stream.current.scrollHeight }));
    }, [active?.publicId, active?.messages.length]);

    useEffect(() => {
        if (active) localStorage.setItem(`message-draft:${active.publicId}`, body);
    }, [active?.publicId, body]);

    useEffect(() => {
        if (!recipientSearch.trim() || recipientSearch.trim().length < 2) {
            setRecipients([]);
            return;
        }
        const controller = new AbortController();
        const timer = window.setTimeout(() => {
            request<{ recipients: MessageRecipient[] }>(`/panel/professional/messages/recipients?search=${encodeURIComponent(recipientSearch.trim())}`, { signal: controller.signal })
                .then(result => setRecipients(result.data.recipients))
                .catch(caught => { if ((caught as Error).name !== 'AbortError') setError((caught as Error).message); });
        }, 300);
        return () => { window.clearTimeout(timer); controller.abort(); };
    }, [recipientSearch]);

    useEffect(() => {
        if (!active || !conversationSearchOpen || conversationSearch.trim().length < 2) {
            setMessageResults([]);
            return;
        }
        const controller = new AbortController();
        const timer = window.setTimeout(() => {
            request<{ messages: ConversationMessage[] }>(`/panel/professional/messages/${active.publicId}/search?search=${encodeURIComponent(conversationSearch.trim())}`, { signal: controller.signal })
                .then(result => setMessageResults(result.data.messages))
                .catch(caught => { if ((caught as Error).name !== 'AbortError') setError((caught as Error).message); });
        }, 300);
        return () => { window.clearTimeout(timer); controller.abort(); };
    }, [active?.publicId, conversationSearch, conversationSearchOpen]);

    useEffect(() => {
        if (!active) return;
        const channel = `professional-conversation.${active.publicId}`;
        if (window.Echo && realtime?.enabled) {
            window.Echo.private(channel).listen('.professional.message.sent', (event: { message: ConversationMessage }) => {
                const incoming = { ...event.message, mine: event.message.sender?.username === username } as ConversationMessage;
                setActive(current => current && !current.messages.some(item => item.publicId === incoming.publicId)
                    ? { ...current, messages: [...current.messages, incoming] }
                    : current);
                refreshWorkspace().catch(() => undefined);
            });
        }
        return () => window.Echo?.leave(channel);
    }, [active?.publicId, realtime?.enabled, refreshWorkspace, username]);

    useEffect(() => {
        const inbox = `professional-inbox.${username}`;
        if (window.Echo && realtime?.enabled) {
            window.Echo.private(inbox).listen('.professional.inbox.updated', (event: { conversationPublicId: string }) => {
                refreshWorkspace().then(() => {
                    if (active && event.conversationPublicId === active.publicId) loadConversation(active.publicId, false, true);
                }).catch(() => undefined);
            });
        }
        return () => window.Echo?.leave(inbox);
    }, [active?.publicId, loadConversation, realtime?.enabled, refreshWorkspace, username]);

    useEffect(() => {
        let cancelled = false;
        const poll = async () => {
            if (!cancelled && !document.hidden) {
                try {
                    await refreshWorkspace();
                    if (active) await loadConversation(active.publicId, false, true);
                } catch { /* The interface remains usable while polling recovers. */ }
            }
            if (!cancelled) pollTimer.current = window.setTimeout(poll, (realtime?.pollingSeconds || 15) * 1000);
        };
        pollTimer.current = window.setTimeout(poll, (realtime?.pollingSeconds || 15) * 1000);
        return () => { cancelled = true; if (pollTimer.current) window.clearTimeout(pollTimer.current); };
    }, [active?.publicId, loadConversation, realtime?.pollingSeconds, refreshWorkspace]);

    useEffect(() => {
        if (!syncUrl) return;
        const pop = () => {
            const id = location.pathname.split('/').pop();
            if (id && id !== 'messages') loadConversation(id, false);
        };
        addEventListener('popstate', pop);
        return () => removeEventListener('popstate', pop);
    }, [loadConversation, syncUrl]);

    const visibleConversations = useMemo(() => conversations.filter(item => {
        const matches = item.title.toLowerCase().includes(search.toLowerCase()) || (item.lastMessage ?? '').toLowerCase().includes(search.toLowerCase());
        if (!matches) return false;
        if (filter === 'archived') return item.archived;
        if (item.archived) return false;
        if (filter === 'unread') return item.unread > 0;
        if (filter === 'groups') return item.type === 'group';
        return true;
    }), [conversations, filter, search]);

    const send = async (event: FormEvent) => {
        event.preventDefault();
        if (!active || !body.trim() || busy) return;
        const value = body;
        setBusy(true);
        setError('');
        try {
            const result = await request<{ message: ConversationMessage }>(`/panel/professional/messages/${active.publicId}`, {
                method: 'POST',
                body: formData({ body: value, reply_to_public_id: replyingTo?.publicId }),
            });
            setActive(current => current ? { ...current, messages: [...current.messages.filter(item => item.publicId !== result.data.message.publicId), result.data.message] } : current);
            setConversations(current => current.map(item => item.publicId === active.publicId
                ? { ...item, lastMessage: result.data.message.body, updatedAt: result.data.message.sentAt }
                : item));
            setBody('');
            setReplyingTo(null);
            localStorage.removeItem(`message-draft:${active.publicId}`);
        } catch (caught) {
            setBody(value);
            setError((caught as Error).message);
        } finally {
            setBusy(false);
        }
    };

    const loadOlder = async () => {
        if (!active?.nextBefore || busy) return;
        setBusy(true);
        try {
            const result = await request<ConversationDetail>(`/panel/professional/messages/${active.publicId}/data?before=${active.nextBefore}`);
            setActive(current => current ? {
                ...current,
                messages: [...result.data.messages, ...current.messages],
                hasMore: result.data.hasMore,
                nextBefore: result.data.nextBefore,
            } : current);
        } finally {
            setBusy(false);
        }
    };

    const loadMoreConversations = async () => {
        if (!nextCursor || busy) return;
        setBusy(true);
        try {
            const result = await request<MessagingWorkspaceData>(`/panel/professional/messages/data?cursor=${encodeURIComponent(nextCursor)}`);
            setConversations(current => {
                const known = new Set(current.map(item => item.publicId));
                return [...current, ...result.data.conversations.filter(item => !known.has(item.publicId))];
            });
            setNextCursor(result.data.nextCursor ?? null);
        } catch (caught) {
            setError((caught as Error).message);
        } finally {
            setBusy(false);
        }
    };

    const startConversation = async (recipient: MessageRecipient) => {
        setBusy(true);
        setError('');
        try {
            const result = await request<{ conversation_public_id: string }>(`/panel/professional/messages/start/username/${encodeURIComponent(recipient.username)}`, { method: 'POST' });
            setComposeOpen(false);
            setRecipientSearch('');
            await refreshWorkspace();
            await loadConversation(result.data.conversation_public_id, syncUrl);
        } catch (caught) {
            setError((caught as Error).message);
        } finally {
            setBusy(false);
        }
    };

    const togglePreference = async (preference: 'muted' | 'archived') => {
        if (!active) return;
        const value = !active[preference];
        const previous = active;
        setActive({ ...active, [preference]: value });
        setConversations(current => current.map(item => item.publicId === active.publicId ? { ...item, [preference]: value } : item));
        try {
            await request(`/panel/professional/messages/${active.publicId}/preferences`, { method: 'PATCH', body: formData({ [preference]: value }) });
            if (preference === 'archived') {
                setCompactChat(false);
                setActive(null);
            }
        } catch (caught) {
            setActive(previous);
            setConversations(current => current.map(item => item.publicId === previous.publicId ? previous : item));
            setError((caught as Error).message);
        }
    };

    const markAllRead = async () => {
        const previous = conversations;
        const next = conversations.map(item => ({ ...item, unread: 0 }));
        setConversations(next);
        updateUnread(next);
        setMenuOpen(false);
        try {
            await request('/panel/professional/messages/read-all', { method: 'POST' });
        } catch (caught) {
            setConversations(previous);
            updateUnread(previous);
            setError((caught as Error).message);
        }
    };

    const listPane = (
        <aside className="messenger-list" aria-label={labels.title}>
            <header className="messenger-list__header">
                <h1>{labels.title}{unreadTotal > 0 && <span>{unreadTotal > 99 ? '99+' : unreadTotal}</span>}</h1>
                <div className="messenger-actions">
                    <button type="button" onClick={() => setMenuOpen(value => !value)} aria-label={labels.more} aria-expanded={menuOpen}><Icon name="more" width="22" /></button>
                    {presentation === 'compact' && <button type="button" onClick={onExpand} aria-label={labels.expand}><Icon name="maximize" width="21" /></button>}
                    {presentation === 'expanded' && <button type="button" onClick={onCompact} aria-label={labels.reduce}><Icon name="minimize" width="21" /></button>}
                    <button type="button" onClick={() => setComposeOpen(true)} aria-label={labels.newConversation}><Icon name="edit" width="21" /></button>
                    {onClose && <button type="button" onClick={onClose} aria-label={labels.close}><Icon name="close" width="21" /></button>}
                </div>
                {menuOpen && <div className="messenger-menu" role="menu">
                    <button type="button" role="menuitem" onClick={markAllRead}><Icon name="check" width="18" />{labels.markAllRead}</button>
                    <button type="button" role="menuitem" onClick={() => { setFilter('archived'); setMenuOpen(false); }}><Icon name="archive" width="18" />{labels.archived}</button>
                </div>}
            </header>
            <label className="messenger-search"><Icon name="search" width="21" /><input value={search} onChange={event => setSearch(event.target.value)} placeholder={labels.search} /></label>
            <nav className="messenger-tabs" aria-label={labels.filters}>
                {(['all', 'unread', 'groups'] as ConversationFilter[]).map(key => <button type="button" key={key} className={filter === key ? 'is-active' : ''} onClick={() => setFilter(key)}>{labels[key]}</button>)}
            </nav>
            <div className="messenger-conversations">
                {visibleConversations.map(item => <button type="button" key={item.publicId} className={active?.publicId === item.publicId ? 'is-active' : ''} onClick={() => loadConversation(item.publicId)}>
                    <span className="messenger-avatar"><img src={item.avatar} alt="" /></span>
                    <span className="messenger-conversation-copy"><strong>{item.title}</strong><small>{item.lastMessage || labels.startDiscussion}</small></span>
                    <span className="messenger-conversation-meta"><time>{time(item.updatedAt)}</time>{item.unread > 0 && <b>{item.unread > 99 ? '99+' : item.unread}</b>}</span>
                </button>)}
                {nextCursor && filter === 'all' && !search && <button type="button" className="messenger-load-conversations" onClick={loadMoreConversations} disabled={busy}>{labels.loadMoreConversations}</button>}
                {!visibleConversations.length && <p className="messenger-empty">{labels.noConversations}</p>}
            </div>
            {presentation === 'compact' && <button type="button" className="messenger-see-all" onClick={onExpand}>{labels.viewAll}</button>}
        </aside>
    );

    const chatPane = (
        <main className="messenger-chat" aria-label={active?.title || labels.selectConversation}>
            {active ? <>
                <header className="messenger-chat__header">
                    <button type="button" className="messenger-back" onClick={() => setCompactChat(false)} aria-label={labels.back}><Icon name="back" width="21" /></button>
                    <img src={active.avatar} alt="" />
                    <span><strong>{active.title}</strong><small>{active.participants[0]?.professionalTitle || labels.professionalConversation}</small></span>
                    <div className="messenger-actions">
                        <button type="button" className={active.muted ? 'is-active' : ''} onClick={() => togglePreference('muted')} aria-label={active.muted ? labels.unmute : labels.mute}><Icon name="bell" width="20" /></button>
                        <button type="button" onClick={() => setConversationSearchOpen(value => !value)} aria-label={labels.searchConversation}><Icon name="search" width="20" /></button>
                        {presentation !== 'compact' && <button type="button" className={detailsOpen ? 'is-active' : ''} onClick={() => setDetailsOpen(value => !value)} aria-label={labels.conversationInfo}><Icon name="info" width="20" /></button>}
                    </div>
                </header>
                {conversationSearchOpen && <div className="messenger-message-search">
                    <label><Icon name="search" width="18" /><input autoFocus value={conversationSearch} onChange={event => setConversationSearch(event.target.value)} placeholder={labels.searchConversation} /></label>
                    {conversationSearch.trim().length >= 2 && <div>{messageResults.map(message => <button type="button" key={message.publicId} onClick={() => setConversationSearchOpen(false)}><strong>{message.sender?.name}</strong><span>{message.body}</span><time>{time(message.sentAt)}</time></button>)}{!messageResults.length && <p>{labels.noResults}</p>}</div>}
                </div>}
                <div ref={stream} className="messenger-stream">
                    {active.hasMore && <button type="button" className="messenger-load-older" onClick={loadOlder} disabled={busy}>{labels.loadOlder}</button>}
                    {active.messages.map(message => <article data-message-id={message.publicId} key={message.publicId} className={message.mine ? 'is-mine' : ''}>
                        {!message.mine && message.sender?.avatar && <img src={message.sender.avatar} alt="" />}
                        <div className="messenger-bubble">
                            {message.replyTo && <small>{message.replyTo.body}</small>}
                            <p>{message.body}</p>
                            <footer><time>{time(message.sentAt)}</time>{message.mine && <Icon name="check" width="14" />}</footer>
                            <button type="button" onClick={() => setReplyingTo(message)} aria-label={labels.reply}>{labels.reply}</button>
                        </div>
                    </article>)}
                    {!active.messages.length && <p className="messenger-empty">{labels.startDiscussion}</p>}
                </div>
                <form className="messenger-composer" onSubmit={send}>
                    {replyingTo && <div className="messenger-replying"><span><strong>{labels.reply}</strong>{replyingTo.body}</span><button type="button" onClick={() => setReplyingTo(null)} aria-label={labels.close}><Icon name="close" width="17" /></button></div>}
                    <div><textarea rows={1} value={body} onChange={event => setBody(event.target.value)} maxLength={10000} placeholder={labels.writeMessage} onKeyDown={event => { if (event.key === 'Enter' && !event.shiftKey) { event.preventDefault(); event.currentTarget.form?.requestSubmit(); } }} /><button type="submit" disabled={busy || !body.trim()} aria-label={labels.send}><Icon name="send" width="21" /></button></div>
                </form>
            </> : <div className="messenger-welcome"><span><Icon name="message" width="42" /></span><h2>{labels.selectConversation}</h2><p>{labels.selectConversationHint}</p><button type="button" onClick={() => setComposeOpen(true)}>{labels.newConversation}</button></div>}
        </main>
    );

    const detailsPane = active && detailsOpen && presentation !== 'compact' ? <aside className="messenger-details">
        <header><img src={active.avatar} alt="" /><h2>{active.title}</h2><p>{active.participants[0]?.professionalTitle || labels.professionalConversation}</p></header>
        <details open><summary>{labels.conversationInfo}<Icon name="chevron" width="18" /></summary><div className="messenger-participants">{active.participants.map(participant => <a href={participant.profileUrl || '#'} key={participant.username}><img src={participant.avatar} alt="" /><span><strong>{participant.name}</strong><small>{participant.professionalTitle}</small></span></a>)}</div></details>
        <details><summary>{labels.sharedContent}<Icon name="chevron" width="18" /></summary><p>{active.messages.some(message => message.type === 'file') ? labels.sharedFilesAvailable : labels.noSharedContent}</p></details>
        <details><summary>{labels.privacy}<Icon name="chevron" width="18" /></summary><div className="messenger-detail-actions"><button type="button" onClick={() => togglePreference('muted')}><Icon name="bell" width="19" />{active.muted ? labels.unmute : labels.mute}</button><button type="button" onClick={() => togglePreference('archived')}><Icon name="archive" width="19" />{active.archived ? labels.unarchive : labels.archive}</button></div></details>
    </aside> : null;

    return <section className={`messenger-workspace messenger-workspace--${presentation} ${detailsOpen ? 'has-details' : ''} ${compactChat ? 'is-mobile-chat' : ''}`} aria-busy={busy}>
        {(presentation !== 'compact' || !compactChat) && listPane}
        {(presentation !== 'compact' || compactChat) && chatPane}
        {detailsPane}
        {error && <div className="messenger-error" role="alert">{error}<button type="button" onClick={() => setError('')} aria-label={labels.close}><Icon name="close" width="16" /></button></div>}
        {composeOpen && <div className="messenger-dialog-backdrop" role="presentation" onMouseDown={event => { if (event.target === event.currentTarget) setComposeOpen(false); }}><section className="messenger-dialog" role="dialog" aria-modal="true" aria-labelledby="messengerComposeTitle"><header><h2 id="messengerComposeTitle">{labels.newConversation}</h2><button type="button" onClick={() => setComposeOpen(false)} aria-label={labels.close}><Icon name="close" width="21" /></button></header><label className="messenger-search"><Icon name="search" width="20" /><input autoFocus value={recipientSearch} onChange={event => setRecipientSearch(event.target.value)} placeholder={labels.searchPeople} /></label><div className="messenger-recipients">{recipients.map(recipient => <button type="button" key={recipient.username} onClick={() => startConversation(recipient)}><img src={recipient.avatar} alt="" /><span><strong>{recipient.name}</strong><small>{recipient.professionalTitle || `@${recipient.username}`}</small></span><Icon name="message" width="20" /></button>)}{recipientSearch.length >= 2 && !recipients.length && <p>{labels.noResults}</p>}</div></section></div>}
    </section>;
}
