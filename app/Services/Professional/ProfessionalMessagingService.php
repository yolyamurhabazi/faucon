<?php

namespace App\Services\Professional;

use App\Models\ProfessionalConversation;
use App\Models\ProfessionalMessage;
use App\User;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\DB;
use Illuminate\Pagination\Cursor;

class ProfessionalMessagingService
{
    public function unreadCount(User $user): int
    {
        return (int) DB::table('professional_messages as message')
            ->join('professional_conversation_participants as participant', function ($join) use ($user) {
                $join->on('participant.conversation_id', '=', 'message.conversation_id')
                    ->where('participant.user_id', '=', $user->id);
            })
            ->where('message.sender_id', '!=', $user->id)
            ->whereNull('message.deleted_at')
            ->where(fn ($query) => $query->whereNull('participant.last_read_at')
                ->orWhereColumn('message.created_at', '>', 'participant.last_read_at'))
            ->count();
    }

    public function workspace(User $user, ?string $activePublicId = null, ?string $cursor = null): array
    {
        $paginator = $user->professionalConversations()
            ->with(['participants.professionalProfile', 'latestMessage'])
            ->orderByDesc('professional_conversations.updated_at')
            ->orderByDesc('professional_conversations.id')
            ->cursorPaginate(40, ['professional_conversations.*'], 'cursor', $cursor ? Cursor::fromEncoded($cursor) : null);
        $conversations = collect($paginator->items());
        $this->attachUnreadCounts($conversations, $user);
        $active = $activePublicId ? $conversations->firstWhere('public_id', $activePublicId) : $conversations->first();
        if ($activePublicId && !$active) {
            $active = $user->professionalConversations()->where('public_id', $activePublicId)
                ->with(['participants.professionalProfile', 'latestMessage'])->first();
            if ($active) $this->attachUnreadCounts(collect([$active]), $user);
        }

        return [
            'conversations' => $conversations->map(fn (ProfessionalConversation $conversation) => $this->conversation($conversation, $user))->values()->all(),
            'activeConversation' => $active ? $this->conversationWithMessages($active, $user) : null,
            'unreadTotal' => $this->unreadCount($user),
            'nextCursor' => $paginator->nextCursor()?->encode(),
        ];
    }

    public function conversationWithMessages(ProfessionalConversation $conversation, User $viewer, ?string $before = null): array
    {
        $this->attachUnreadCounts(collect([$conversation]), $viewer);
        $query = $conversation->messages()->with(['sender.professionalProfile', 'replyTo.sender'])->latest('id');
        if ($before) $query->where('public_id', '!=', $before)->where('id', '<', ProfessionalMessage::query()->where('public_id', $before)->value('id') ?: PHP_INT_MAX);
        $messages = $query->limit(50)->get()->reverse()->values();

        return $this->conversation($conversation->loadMissing(['participants.professionalProfile', 'latestMessage']), $viewer) + [
            'messages' => $messages->map(fn (ProfessionalMessage $message) => $this->message($message, $viewer))->all(),
            'hasMore' => $messages->count() === 50,
            'nextBefore' => $messages->first()?->public_id,
        ];
    }

    public function message(ProfessionalMessage $message, User $viewer): array
    {
        return [
            'publicId' => $message->public_id, 'body' => $message->body, 'type' => $message->type ?? 'text',
            'sentAt' => $message->created_at?->toIso8601String(), 'mine' => (int) $message->sender_id === (int) $viewer->id,
            'sender' => $message->sender ? ['username' => $message->sender->username, 'name' => $message->sender->full_name, 'avatar' => url($message->sender->getAvatar(36))] : null,
            'replyTo' => $message->replyTo ? ['publicId' => $message->replyTo->public_id, 'body' => $message->replyTo->body] : null,
        ];
    }

    private function conversation(ProfessionalConversation $conversation, User $viewer): array
    {
        $others = $conversation->participants->where('id', '!=', $viewer->id);
        $last = $conversation->latestMessage;
        $participant = $others->first();
        $viewerParticipant = $conversation->participants->firstWhere('id', $viewer->id)?->pivot;

        return [
            'publicId' => $conversation->public_id,
            'title' => $conversation->title ?: $others->pluck('full_name')->join(', '),
            'avatar' => $participant ? url($participant->getAvatar(40)) : url($viewer->getAvatar(40)),
            'lastMessage' => $last?->body, 'updatedAt' => $conversation->updated_at?->toIso8601String(),
            'unread' => (int) $conversation->getAttribute('react_unread_count'),
            'type' => $conversation->type,
            'muted' => !empty($viewerParticipant?->muted_until) && now()->lt($viewerParticipant->muted_until),
            'archived' => !empty($viewerParticipant?->archived_at),
            'participants' => $others->map(fn (User $participant) => [
                'username' => $participant->username,
                'name' => $participant->full_name,
                'avatar' => url($participant->getAvatar(64)),
                'profileUrl' => $participant->username ? url('/portfolio/'.$participant->username) : null,
                'professionalTitle' => $participant->professionalProfile?->professional_title,
            ])->values()->all(),
        ];
    }

    private function attachUnreadCounts(Collection $conversations, User $viewer): void
    {
        $ids = $conversations->pluck('id')->filter()->values();
        if ($ids->isEmpty()) return;

        $counts = DB::table('professional_messages as message')
            ->join('professional_conversation_participants as participant', function ($join) use ($viewer) {
                $join->on('participant.conversation_id', '=', 'message.conversation_id')
                    ->where('participant.user_id', '=', $viewer->id);
            })
            ->whereIn('message.conversation_id', $ids)
            ->where('message.sender_id', '!=', $viewer->id)
            ->where(fn ($query) => $query->whereNull('participant.last_read_at')
                ->orWhereColumn('message.created_at', '>', 'participant.last_read_at'))
            ->selectRaw('message.conversation_id, COUNT(*) as aggregate')
            ->groupBy('message.conversation_id')
            ->pluck('aggregate', 'message.conversation_id');

        $conversations->each(fn (ProfessionalConversation $conversation) => $conversation->setAttribute(
            'react_unread_count', (int) ($counts[$conversation->id] ?? 0)
        ));
    }
}
