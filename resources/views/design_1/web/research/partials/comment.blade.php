<div class="ui-comment {{ ($isReply ?? false) ? 'ui-comment--reply' : 'mt-16 pt-16 border-top-gray-200' }}" id="research-comment-{{ $comment->id }}">
    <x-user-avatar :user="$comment->user" :size="($isReply ?? false) ? 32 : 36" />
    <div class="ui-comment__content">
        <div class="ui-comment__bubble">
            <div class="ui-comment__header"><strong class="font-13 text-dark">{{ $comment->user->full_name }}</strong><span class="font-10 text-gray-500">{{ $comment->created_at->diffForHumans() }}</span></div>
            <x-expandable-text :text="$comment->body" content-class="font-13 mt-4" />
        </div>
    @if(!($isReply ?? false))
        <div id="research-replies-{{ $comment->id }}">
            @foreach($comment->replies as $reply)
                @include('design_1.web.research.partials.comment', ['record' => $record, 'comment' => $reply, 'isReply' => true])
            @endforeach
        </div>
        @auth
            <form action="/research/{{ $record->public_id }}/comments" method="post" class="d-flex gap-8 mt-8" data-ajax data-ajax-append="#research-replies-{{ $comment->id }}" data-ajax-reset>
                @csrf
                <input type="hidden" name="parent_id" value="{{ $comment->id }}">
                <input name="body" class="form-control" maxlength="5000" placeholder="{{ trans('research.reply_placeholder') }}" required>
                <x-action-button icon="send-2" :label="trans('research.reply')" compact class="btn btn-sm btn-outline-primary" icon-size="16" />
            </form>
        @endauth
    @endif
    </div>
</div>
