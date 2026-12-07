import { Head } from '@inertiajs/react';
import { MessengerWorkspace, type MessengerLabels } from '../../messenger/MessengerWorkspace';
import type { ConversationDetail, ConversationSummary, FrontendPageProps } from '../types';
import '../../messenger/messenger.css';

interface Props extends FrontendPageProps {
    conversations: ConversationSummary[];
    activeConversation: ConversationDetail | null;
    unreadTotal: number;
    nextCursor?: string | null;
    labels: MessengerLabels;
}

export default function ProfessionalMessages({ conversations, activeConversation, unreadTotal, nextCursor, labels, realtime, auth }: Props) {
    return <>
        <Head title={labels.title} />
        <MessengerWorkspace
            initialData={{ conversations, activeConversation, unreadTotal, nextCursor }}
            labels={labels}
            username={auth?.username ?? ''}
            realtime={realtime}
            presentation="page"
            syncUrl
        />
    </>;
}
