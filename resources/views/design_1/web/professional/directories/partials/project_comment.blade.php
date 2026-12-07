<div class="ui-comment mt-12" id="project-comment-{{ $comment->id }}">
    <x-user-avatar :user="$comment->user" :size="36" />
    <div class="ui-comment__content">
        <div class="ui-comment__bubble">
            <div class="ui-comment__header"><strong class="font-13 text-dark">{{ $comment->user->full_name }}</strong><span class="font-10 text-gray-500">{{ $comment->created_at->diffForHumans() }}</span></div>
            <div class="font-13 mt-4">{{ $comment->body }}</div>
        </div>
    </div>
</div>
