import { useEffect, useState } from 'react';
import { createRoot } from 'react-dom/client';
import { ErrorBoundary } from '../react-shared/ErrorBoundary';
import { request } from '../react-shared/http';
import type { MessagingWorkspaceData } from '../inertia/types';
import { MessengerWorkspace, type MessengerLabels } from './MessengerWorkspace';
import './messenger.css';

export interface MessengerConfig {
    username: string;
    labels: MessengerLabels;
    realtime: { enabled: boolean; pollingSeconds: number } | null;
}

function MessengerOverlay({ config, onUnreadChange }: { config: MessengerConfig; onUnreadChange: (count: number) => void }) {
    const [open, setOpen] = useState(true);
    const [expanded, setExpanded] = useState(false);
    const [data, setData] = useState<MessagingWorkspaceData | null>(null);
    const [error, setError] = useState('');

    const load = async () => {
        try {
            const result = await request<MessagingWorkspaceData>('/panel/professional/messages/data');
            setData(result.data);
            onUnreadChange(result.data.unreadTotal);
        } catch (caught) {
            setError((caught as Error).message);
        }
    };

    useEffect(() => {
        load();
        const toggle = () => setOpen(value => !value);
        window.addEventListener('messenger:toggle', toggle);
        return () => window.removeEventListener('messenger:toggle', toggle);
    }, []);

    useEffect(() => {
        const close = (event: KeyboardEvent) => { if (event.key === 'Escape') setOpen(false); };
        document.addEventListener('keydown', close);
        document.body.classList.toggle('messenger-overlay-open', open && expanded);
        document.querySelectorAll<HTMLElement>('[data-messenger-launcher]').forEach(button => button.setAttribute('aria-expanded', open ? 'true' : 'false'));
        return () => {
            document.removeEventListener('keydown', close);
            document.body.classList.remove('messenger-overlay-open');
        };
    }, [expanded, open]);

    if (!open) return null;

    return <div className={`messenger-overlay ${expanded ? 'is-expanded' : 'is-compact'}`} onMouseDown={event => {
        if (expanded && event.target === event.currentTarget) setOpen(false);
    }}>
        <div className="messenger-overlay__window">
            {data ? <MessengerWorkspace
                initialData={data}
                labels={config.labels}
                username={config.username}
                realtime={config.realtime}
                presentation={expanded ? 'expanded' : 'compact'}
                onClose={() => setOpen(false)}
                onExpand={() => setExpanded(true)}
                onCompact={() => setExpanded(false)}
                onUnreadChange={onUnreadChange}
            /> : <div className="messenger-loading" role="status"><span /><p>{config.labels.loading}</p>{error && <><small>{error}</small><button type="button" onClick={load}>{config.labels.retry}</button></>}</div>}
        </div>
    </div>;
}

export function mountMessenger(root: HTMLElement, config: MessengerConfig, onUnreadChange: (count: number) => void) {
    createRoot(root).render(<ErrorBoundary fallbackUrl="/panel/professional/messages?react=0"><MessengerOverlay config={config} onUnreadChange={onUnreadChange} /></ErrorBoundary>);
}
