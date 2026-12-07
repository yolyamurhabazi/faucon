<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Models\ProfessionalConversation;
use App\Models\ProfessionalMessage;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Professional\SocialIdempotencyService;
use App\Services\Professional\ProfessionalMessagingService;
use App\Support\ReactModules;
use App\Events\ProfessionalMessageSent;
use App\Events\ProfessionalConversationRead;
use App\Events\ProfessionalInboxUpdated;
use App\Http\Requests\Professional\UpdateConversationPreferenceRequest;
use App\Http\Requests\Professional\StoreProfessionalMessageRequest;
use App\User;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Inertia\Inertia;

class ProfessionalConversationController extends Controller
{
    public function index(Request $request, ProfessionalMessagingService $messaging, ?string $publicId = null)
    {
        abort_if(empty(getFeaturesSettings('professional_messaging')), 404);
        $this->authorize('panel_professional_messages');
        if (ReactModules::enabled('react_messaging') && $request->query('react') !== '0') {
            return Inertia::render('ProfessionalMessages', $messaging->workspace($request->user(), $publicId) + [
                'permissions' => ['sendMessages' => true],
                'labels' => $this->labels(),
            ]);
        }
        $conversations = auth()->user()->professionalConversations()->with(['participants', 'messages' => fn ($q) => $q->latest()->limit(1)])->latest('professional_conversations.updated_at')->get();
        $active = $publicId ? $conversations->firstWhere('public_id', $publicId) : $conversations->first();
        if ($active) {
            $active->load(['messages.sender', 'messages.replyTo', 'participants']);
            $active->participants()->updateExistingPivot(auth()->id(), ['last_read_at' => now()]);
        }
        return view('design_1.panel.professional.messages', ['pageTitle' => trans('professional.messages'), 'conversations' => $conversations, 'activeConversation' => $active]);
    }

    public function data(Request $request, ProfessionalMessagingService $messaging)
    {
        $this->enabled();
        return response()->json(['success' => true, 'data' => $messaging->workspace($request->user(), null, $request->query('cursor')), 'meta' => []]);
    }

    public function unreadCount(Request $request, ProfessionalMessagingService $messaging)
    {
        $this->enabled();

        return response()->json(['success' => true, 'data' => ['unread' => $messaging->unreadCount($request->user())], 'meta' => []]);
    }

    public function conversationData(Request $request, string $publicId, ProfessionalMessagingService $messaging)
    {
        $this->enabled();
        $conversation = ProfessionalConversation::query()->where('public_id', $publicId)
            ->whereHas('participants', fn ($query) => $query->where('users.id', $request->user()->id))->firstOrFail();
        return response()->json(['success' => true, 'data' => $messaging->conversationWithMessages($conversation, $request->user(), $request->query('before')), 'meta' => []]);
    }

    public function recipients(Request $request, ProfessionalAccessService $access)
    {
        $this->enabled();
        $data = $request->validate(['search' => ['required', 'string', 'min:2', 'max:80']]);
        $search = str_replace(['\\', '%', '_'], ['\\\\', '\\%', '\\_'], trim($data['search']));
        $contactIds = $access->messagingContactIds((int) $request->user()->id);

        $users = User::query()
            ->where('status', User::$active)
            ->whereIn('id', $contactIds)
            ->where(fn ($query) => $query->where('full_name', 'like', "%{$search}%")
                ->orWhere('username', 'like', "%{$search}%"))
            ->with('professionalProfile')
            ->orderBy('full_name')
            ->limit(12)
            ->get()
            ->map(fn (User $user) => [
                'username' => $user->username,
                'name' => $user->full_name,
                'avatar' => url($user->getAvatar(48)),
                'professionalTitle' => $user->professionalProfile?->professional_title,
            ])->values()->all();

        return response()->json(['success' => true, 'data' => ['recipients' => $users], 'meta' => []]);
    }

    public function search(Request $request, string $publicId, ProfessionalMessagingService $messaging)
    {
        $this->enabled();
        $data = $request->validate(['search' => ['required', 'string', 'min:2', 'max:120']]);
        $conversation = $this->conversationFor($request, $publicId);
        $search = str_replace(['\\', '%', '_'], ['\\\\', '\\%', '\\_'], trim($data['search']));
        $messages = $conversation->messages()->with(['sender.professionalProfile', 'replyTo.sender'])
            ->where('body', 'like', "%{$search}%")
            ->latest('id')->limit(30)->get()
            ->map(fn (ProfessionalMessage $message) => $messaging->message($message, $request->user()))->values()->all();

        return response()->json(['success' => true, 'data' => ['messages' => $messages], 'meta' => []]);
    }

    public function read(Request $request, string $publicId)
    {
        $this->enabled();
        $conversation = ProfessionalConversation::query()->where('public_id', $publicId)
            ->whereHas('participants', fn ($query) => $query->where('users.id', $request->user()->id))->firstOrFail();
        $conversation->participants()->updateExistingPivot($request->user()->id, ['last_read_at' => now()]);
        ProfessionalConversationRead::dispatch($conversation->public_id, (int) $request->user()->id);
        ProfessionalInboxUpdated::dispatch((string) $request->user()->username, $conversation->public_id);
        return response()->json(['success' => true, 'data' => ['read' => true], 'meta' => []]);
    }

    public function readAll(Request $request)
    {
        $this->enabled();
        DB::table('professional_conversation_participants')->where('user_id', $request->user()->id)
            ->update(['last_read_at' => now()]);
        ProfessionalInboxUpdated::dispatch((string) $request->user()->username, 'all');

        return response()->json(['success' => true, 'data' => ['read' => true], 'meta' => []]);
    }

    public function preferences(UpdateConversationPreferenceRequest $request, string $publicId)
    {
        $this->enabled();
        $conversation = $this->conversationFor($request, $publicId);
        $data = $request->validated();
        $participant = $conversation->participants()->where('users.id', $request->user()->id)->firstOrFail();
        $muted = array_key_exists('muted', $data) ? (bool) $data['muted'] : !empty($participant->pivot->muted_until);
        $archived = array_key_exists('archived', $data) ? (bool) $data['archived'] : !empty($participant->pivot->archived_at);
        $updates = [];
        if (array_key_exists('muted', $data)) $updates['muted_until'] = $muted ? now()->addYears(10) : null;
        if (array_key_exists('archived', $data)) $updates['archived_at'] = $archived ? now() : null;
        $conversation->participants()->updateExistingPivot($request->user()->id, $updates);
        ProfessionalInboxUpdated::dispatch((string) $request->user()->username, $conversation->public_id);

        return response()->json(['success' => true, 'data' => [
            'publicId' => $conversation->public_id,
            'muted' => $muted,
            'archived' => $archived,
        ], 'meta' => [], 'message' => trans('professional.conversation_updated')]);
    }

    public function start(Request $request, User $user, ProfessionalAccessService $access, ProfessionalAuditService $audit)
    {
        return $this->startConversation($request, $user, $access, $audit);
    }

    public function startByUsername(Request $request, string $username, ProfessionalAccessService $access, ProfessionalAuditService $audit)
    {
        $user = User::query()->where('username', $username)->where('status', User::$active)->firstOrFail();

        return $this->startConversation($request, $user, $access, $audit);
    }

    public function reply(StoreProfessionalMessageRequest $request, string $publicId, ProfessionalAccessService $access, ProfessionalAuditService $audit, SocialIdempotencyService $idempotency, ProfessionalMessagingService $messaging)
    {
        $this->enabled();
        $conversation = ProfessionalConversation::query()->where('public_id', $publicId)->whereHas('participants', fn ($q) => $q->where('users.id', auth()->id()))->firstOrFail();
        foreach ($conversation->participants()->where('users.id', '!=', auth()->id())->pluck('users.id') as $participantId) {
            abort_if($access->usersAreBlocked(auth()->id(), (int) $participantId), 403);
        }
        $data = $request->validated();
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'conversation.message:'.$conversation->public_id, function () use ($conversation, $data, $audit, $messaging) {
            $replyToId = null;
            if (!empty($data['reply_to_id']) || !empty($data['reply_to_public_id'])) {
                $replyToId = $conversation->messages()->where(function ($query) use ($data) {
                    if (!empty($data['reply_to_id'])) $query->whereKey((int) $data['reply_to_id']);
                    if (!empty($data['reply_to_public_id'])) $query->where('public_id', $data['reply_to_public_id']);
                })->value('id');
                abort_unless($replyToId, 422);
            }
            $message = ProfessionalMessage::query()->create(['conversation_id' => $conversation->id, 'sender_id' => auth()->id(), 'body' => $data['body'], 'reply_to_id' => $replyToId]);
            $conversation->touch();
            $audit->record('professional.message.sent', $message);
            $message->load(['sender.professionalProfile', 'replyTo']);
            ProfessionalMessageSent::dispatch($conversation->public_id, $messaging->message($message, auth()->user()));
            $conversation->participants()->where('users.id', '!=', auth()->id())->pluck('users.username')
                ->each(fn ($username) => ProfessionalInboxUpdated::dispatch((string) $username, $conversation->public_id));
            return ['success' => true, 'data' => ['message' => $messaging->message($message, auth()->user())], 'html' => ['fragment' => (string) view('design_1.panel.professional.partials.message', compact('message'))], 'meta' => [], 'message' => trans('professional.message_sent')];
        });
        if ($request->expectsJson() || $request->ajax()) return response()->json($result, 201);
        return back();
    }

    private function labels(): array
    {
        return [
            'title' => trans('professional.messages'), 'noConversations' => trans('professional.no_conversations'),
            'selectConversation' => trans('professional.select_conversation'), 'writeMessage' => trans('professional.write_message'),
            'send' => trans('public.send'), 'search' => trans('public.search'), 'loadOlder' => trans('social.load_more'),
            'reply' => trans('public.reply'), 'sending' => trans('public.loading'),
            'all' => trans('professional.all_conversations'), 'unread' => trans('professional.unread_conversations'),
            'groups' => trans('professional.group_conversations'), 'archived' => trans('professional.archived_conversations'),
            'selectConversationHint' => trans('professional.select_conversation_hint'), 'retry' => trans('professional.retry'),
            'more' => trans('professional.more_options'), 'expand' => trans('professional.expand_messenger'),
            'reduce' => trans('professional.reduce_messenger'), 'close' => trans('public.close'),
            'newConversation' => trans('professional.new_conversation'), 'markAllRead' => trans('professional.mark_all_read'),
            'filters' => trans('professional.conversation_filters'), 'startDiscussion' => trans('professional.start_discussion'),
            'viewAll' => trans('professional.view_all_messenger'), 'back' => trans('professional.back_to_conversations'),
            'loadMoreConversations' => trans('professional.load_more_conversations'),
            'professionalConversation' => trans('professional.professional_conversation'), 'mute' => trans('professional.mute_conversation'),
            'unmute' => trans('professional.unmute_conversation'), 'archive' => trans('professional.archive_conversation'),
            'unarchive' => trans('professional.unarchive_conversation'), 'searchConversation' => trans('professional.search_conversation'),
            'conversationInfo' => trans('professional.conversation_information'), 'noResults' => trans('professional.no_results'),
            'sharedContent' => trans('professional.shared_content'), 'sharedFilesAvailable' => trans('professional.shared_files_available'),
            'noSharedContent' => trans('professional.no_shared_content'), 'privacy' => trans('professional.privacy_and_support'),
            'searchPeople' => trans('professional.search_people'), 'loading' => trans('professional.loading_messenger'),
        ];
    }

    private function startConversation(Request $request, User $user, ProfessionalAccessService $access, ProfessionalAuditService $audit)
    {
        $this->enabled();
        abort_if($user->id === auth()->id(), 422);
        abort_if($access->usersAreBlocked(auth()->id(), $user->id), 403);
        abort_unless($access->usersCanMessage((int) auth()->id(), (int) $user->id), 403, trans('professional.messaging_contacts_only'));
        $existing = ProfessionalConversation::query()->where('type', 'direct')
            ->whereHas('participants', fn ($query) => $query->where('users.id', auth()->id()))
            ->whereHas('participants', fn ($query) => $query->where('users.id', $user->id))
            ->withCount('participants')->get()->firstWhere('participants_count', 2);
        if (!$existing) {
            $existing = ProfessionalConversation::query()->create(['type' => 'direct', 'created_by' => auth()->id()]);
            $existing->participants()->attach([auth()->id() => ['role' => 'owner'], $user->id => ['role' => 'member']]);
            $audit->record('professional.conversation.created', $existing);
        }
        $url = url('/panel/professional/messages/' . $existing->public_id);
        ProfessionalInboxUpdated::dispatch((string) auth()->user()->username, $existing->public_id);
        ProfessionalInboxUpdated::dispatch((string) $user->username, $existing->public_id);
        if ($request->expectsJson() || $request->ajax()) {
            return response()->json(['success' => true, 'data' => ['redirect_url' => $url, 'conversation_public_id' => $existing->public_id], 'html' => [], 'meta' => [], 'message' => null]);
        }

        return redirect($url);
    }

    private function conversationFor(Request $request, string $publicId): ProfessionalConversation
    {
        return ProfessionalConversation::query()->where('public_id', $publicId)
            ->whereHas('participants', fn ($query) => $query->where('users.id', $request->user()->id))->firstOrFail();
    }

    private function enabled(): void
    {
        abort_if(empty(getFeaturesSettings('professional_messaging')), 404);
        $this->authorize('panel_professional_messages');
    }
}
