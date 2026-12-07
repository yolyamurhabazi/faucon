<div class="js-social-comment social-comment mt-8 {{ $comment->parent_id ? 'social-comment--reply' : '' }}" data-comment-id="{{ $comment->id }}">
    <div class="d-flex align-items-start">
        <img src="{{ $comment->user->getAvatar($comment->parent_id ? 28 : 32) }}" width="{{ $comment->parent_id ? 28 : 32 }}" height="{{ $comment->parent_id ? 28 : 32 }}" class="social-comment__avatar rounded-circle img-cover" alt="{{ $comment->user->full_name }}">
        <div class="social-comment-content ml-8 min-width-0">
            <div class="social-comment-bubble bg-gray-100 rounded-16 px-12 py-8">
                <div class="d-flex align-items-center justify-content-between gap-8">
                    <span class="font-weight-bold font-12 text-dark">{{ $comment->user->full_name }}</span>
                </div>
                @if(trim((string) $comment->body) !== '')
                    <x-expandable-text :text="$comment->body" content-class="font-12 text-gray-600 mt-3" />
                @endif
                @if($comment->gif_url)
                    <a href="{{ $comment->gif_url }}" target="_blank" rel="nofollow noopener noreferrer" class="social-comment-gif d-block mt-7" data-no-shell>
                        <img src="{{ $comment->gif_url }}" loading="lazy" alt="{{ trans('social.gif_shared_by', ['name' => $comment->user->full_name]) }}">
                    </a>
                @endif
            </div>

            <div class="social-comment-meta d-flex align-items-center gap-8 mt-3 px-8">
                <span class="font-10 text-gray-500">{{ $comment->created_at->diffForHumans() }}</span>
                @auth
                    <form action="/network/comments/{{ $comment->id }}/reactions" method="post" data-social-ajax data-comment-reaction data-optimistic-toggle>
                        @csrf
                        <input type="hidden" name="type" value="like">
                        <x-action-button icon="heart" :label="trans('social.like')" :count="$comment->reactions_count ?? $comment->reactions()->count()" class="btn-transparent font-10 text-primary" icon-size="15" />
                    </form>
                    @if(!$comment->parent_id)
                        <x-action-button icon="message-text" :label="trans('social.reply')" type="button" class="js-social-reply-toggle btn-transparent font-10 text-primary" icon-size="15" aria-expanded="false" />
                    @endif
                @endauth
            </div>
        </div>
    </div>

    @if(!$comment->parent_id)
        <div class="js-social-replies social-comment-replies" data-replies-for="{{ $comment->id }}">
            @foreach($comment->replies ?? [] as $reply)
                @include('design_1.web.network.partials.comment', ['comment' => $reply, 'post' => $post])
            @endforeach
        </div>
        @auth
            @include('design_1.web.network.partials.comment_composer', ['post' => $post, 'replyTarget' => $comment->id])
        @endauth
    @endif
</div>
