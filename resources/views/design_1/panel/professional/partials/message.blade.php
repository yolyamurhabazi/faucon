<div class="ui-message-row {{ $message->sender_id === auth()->id() ? 'ui-message-row--mine' : '' }}" data-message-id="{{ $message->id }}">
    @if($message->type !== 'system')<x-user-avatar :user="$message->sender" :size="32" />@endif
    <div class="ui-message-row__bubble {{ $message->type === 'system' ? 'bg-warning' : '' }}">
        @if($message->sender_id !== auth()->id() && $message->sender)<div class="font-10 font-weight-bold text-dark mb-4">{{ $message->sender->full_name }}</div>@endif
        <div class="font-12 white-space-pre-wrap">{{ $message->body }}</div>
        <div class="font-9 text-gray-500 mt-4">{{ $message->created_at->format('H:i') }}</div>
    </div>
</div>
