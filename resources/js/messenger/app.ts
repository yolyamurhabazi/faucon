import type { MessengerConfig } from './mount';

const root = document.getElementById('react-messenger-overlay');
const dataNode = document.getElementById('react-messenger-overlay-data');

if (root && dataNode?.textContent) {
    const config = JSON.parse(dataNode.textContent) as MessengerConfig;
    let mounted = false;

    const updateBadges = (count: number) => {
        document.querySelectorAll<HTMLElement>('[data-messenger-unread]').forEach(badge => {
            badge.textContent = count > 99 ? '99+' : String(count);
            badge.hidden = count < 1;
        });
    };

    const loadUnread = async () => {
        if (document.hidden) return;
        try {
            const response = await fetch('/panel/professional/messages/unread-count', {
                credentials: 'same-origin',
                headers: { Accept: 'application/json', 'X-Requested-With': 'XMLHttpRequest' },
            });
            if (!response.ok) return;
            const payload = await response.json() as { data?: { unread?: number } };
            updateBadges(Number(payload.data?.unread || 0));
        } catch { /* A later poll or realtime event will retry. */ }
    };

    const launch = async (event: Event) => {
        event.preventDefault();
        if (mounted) {
            window.dispatchEvent(new CustomEvent('messenger:toggle'));
            return;
        }
        mounted = true;
        const { mountMessenger } = await import('./mount');
        mountMessenger(root, config, updateBadges);
    };

    document.querySelectorAll<HTMLElement>('[data-messenger-launcher]').forEach(button => button.addEventListener('click', launch));
    loadUnread();

    if (window.Echo && config.realtime?.enabled) {
        window.Echo.private(`professional-inbox.${config.username}`).listen('.professional.inbox.updated', loadUnread);
    }
    window.setInterval(loadUnread, Math.max(30, config.realtime?.pollingSeconds || 60) * 1000);
}
