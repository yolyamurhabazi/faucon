@php
    $isOwner = auth()->check() && (int) auth()->id() === (int) $post->author_id;
    $profile = $post->author->professionalProfile;
    $displayName = $post->publisher ? ($post->publisher->name ?? $post->publisher->title) : $post->author->full_name;
    $isDetail = !empty($detailMode);
    $commentsPanelId = 'post-comments-'.$post->public_id;
@endphp

<article class="js-social-post social-post-card bg-white rounded-16 mb-16 {{ !empty($videoMode) ? 'social-video-mode' : '' }}" data-post-id="{{ $post->public_id }}" data-impression-url="/network/posts/{{ $post->public_id }}/impression">
    <div class="p-16">
        <div class="social-post-card__header d-flex align-items-center">
            <div class="d-flex align-items-center min-width-0 flex-grow-1">
                <a href="{{ $profile ? '/portfolio/'.$profile->slug : '#' }}" class="social-post-avatar-link">
                    <img src="{{ $post->author->getAvatar(44) }}" class="social-post-avatar rounded-circle img-cover" alt="{{ $post->author->full_name }}">
                </a>
                <div class="ml-12 min-width-0">
                    <div class="d-flex align-items-center min-width-0"><span class="font-14 font-weight-bold text-dark text-truncate">{{ $displayName }}</span>@if($post->publisher)<span class="social-publisher-badge ml-6">{{ class_basename($post->publisher_type) === 'Startup' ? trans('social.startup') : trans('social.project') }}</span>@endif</div>
                    <div class="font-11 text-gray-500 d-flex align-items-center gap-4"><span>{{ optional($post->published_at ?? $post->created_at)->diffForHumans() }}</span><span>·</span>@svg($post->visibility === 'public' ? 'iconsax-lin-global' : 'iconsax-lin-people', ['width' => '13px', 'height' => '13px'])@if($post->edited_at)<span>· {{ trans('social.updated') }}</span>@endif</div>
                </div>
            </div>

            <div class="social-post-header-actions d-flex align-items-center gap-8 flex-shrink-0 align-self-start">
                <div class="dropdown">
                    <x-action-button icon="more" :label="trans('social.more_actions')" compact type="button" class="btn-transparent text-gray-500" data-toggle="dropdown" aria-haspopup="true" aria-expanded="false" />
                    <div class="dropdown-menu dropdown-menu-right p-8 social-post-menu">
                        @auth
                            @if(!$isOwner)
                                <form action="/network/posts/{{ $post->public_id }}/preference" method="post" data-social-ajax data-remove-post="true">
                                    @csrf<input type="hidden" name="preference" value="hidden">
                                    <x-action-button icon="close-circle" :label="trans('social.hide_post')" class="dropdown-item justify-content-start" />
                                </form>
                                <form action="/network/posts/{{ $post->public_id }}/preference" method="post" data-social-ajax>
                                    @csrf<input type="hidden" name="preference" value="interested">
                                    <x-action-button icon="lamp" :label="trans('social.show_more_like_this')" :active="($post->viewer_preference ?? null) === 'interested'" class="dropdown-item justify-content-start" />
                                </form>
                                <form action="/network/posts/{{ $post->public_id }}/preference" method="post" data-social-ajax data-remove-post="true">
                                    @csrf<input type="hidden" name="preference" value="not_interested">
                                    <x-action-button icon="close-circle" :label="trans('social.show_less_like_this')" class="dropdown-item justify-content-start" />
                                </form>
                            @endif
                        @else
                            <x-action-button icon="close-circle" :label="trans('social.hide_post')" type="button" class="js-social-hide-post dropdown-item justify-content-start" />
                        @endauth
                        @auth
                            @if(!$isOwner)
                                @if($profile)
                                    <form action="/panel/professional/follow/profile/{{ $profile->public_id }}" method="post" data-social-ajax data-toggle-active data-optimistic-toggle data-active="{{ !empty($post->viewer_following_author) ? 1 : 0 }}">
                                        @csrf
                                        <x-action-button icon="user-add" :label="!empty($post->viewer_following_author) ? trans('social.following_action') : trans('social.follow')" :active="!empty($post->viewer_following_author)" class="dropdown-item justify-content-start" />
                                    </form>
                                @endif
                                <form action="/panel/professional/block/username/{{ $post->author->username }}" method="post" data-social-ajax data-block-user data-ajax-confirm="{{ trans('ui.block_confirm') }}">
                                    @csrf
                                    <x-action-button icon="close-circle" :label="trans('social.block_user')" variant="danger" class="dropdown-item justify-content-start" />
                                </form>
                                <form action="/network/posts/{{ $post->public_id }}/report" method="post" data-social-ajax class="p-8 border-top mt-6" data-ajax-confirm="{{ trans('ui.report_confirm') }}">
                                    @csrf
                                    <select name="reason" class="form-control form-control-sm" required>
                                        <option value="spam">{{ trans('social.spam') }}</option>
                                        <option value="harassment">{{ trans('social.harassment') }}</option>
                                        <option value="dangerous_link">{{ trans('social.dangerous_link') }}</option>
                                        <option value="fraud">{{ trans('social.fraud') }}</option>
                                        <option value="illegal">{{ trans('social.illegal') }}</option>
                                        <option value="other">{{ trans('social.other') }}</option>
                                    </select>
                                    <x-action-button icon="flag" :label="trans('social.report')" variant="danger" class="btn btn-sm btn-outline-danger btn-block mt-6" />
                                </form>
                            @else
                                <x-action-button icon="edit-2" :label="trans('social.edit')" type="button" class="js-social-edit-toggle dropdown-item justify-content-start" />
                                <form action="/network/posts/{{ $post->public_id }}" method="post" data-social-ajax data-remove-post="true" data-ajax-confirm="{{ trans('ui.delete_confirm') }}">
                                    @csrf
                                    @method('delete')
                                    <x-action-button icon="trash" :label="trans('public.delete')" variant="danger" class="dropdown-item justify-content-start" />
                                </form>
                            @endif
                            <form action="/network/posts/{{ $post->public_id }}/bookmark" method="post" data-social-ajax data-toggle-active data-optimistic-toggle data-active="{{ !empty($post->viewer_bookmarked) ? 1 : 0 }}">
                                @csrf
                                <x-action-button icon="bookmark" :label="!empty($post->viewer_bookmarked) ? trans('social.saved') : trans('social.save')" :active="!empty($post->viewer_bookmarked)" class="dropdown-item justify-content-start" />
                            </form>
                        @endauth
                    </div>
                </div>
            </div>
        </div>

        @if($isOwner)
            <form action="/network/posts/{{ $post->public_id }}" method="post" class="js-social-edit-form d-none mt-16" data-social-ajax data-edit-post>
                @csrf
                @method('put')
                <textarea name="body" class="form-control" rows="3" maxlength="10000">{{ $post->body }}</textarea>
                <div class="d-flex gap-8 mt-8">
                    <select name="visibility" class="form-control">
                        <option value="public" @selected($post->visibility === 'public')>{{ trans('social.public') }}</option>
                        <option value="connections" @selected($post->visibility === 'connections')>{{ trans('social.connections') }}</option>
                        <option value="private" @selected($post->visibility === 'private')>{{ trans('social.private') }}</option>
                    </select>
                    <input type="hidden" name="language" value="{{ $post->language ?: app()->getLocale() }}">
                    <input type="hidden" name="comments_enabled" value="{{ $post->comments_enabled ? 1 : 0 }}">
                    <x-action-button icon="edit-2" :label="trans('public.save')" class="btn btn-primary" />
                </div>
            </form>
        @endif

        @if($post->body)
            <div class="js-social-post-body social-post-body font-14 text-dark mt-16">
                <x-expandable-text :text="$post->body" :expanded="$isDetail" />
            </div>
        @endif

        @if($post->hashtags->isNotEmpty())
            <div class="d-flex flex-wrap gap-6 mt-12">@foreach($post->hashtags as $tag)<a href="/search?search={{ urlencode('#'.$tag->label) }}" class="social-hashtag-link font-12">#{{ $tag->label }}</a>@endforeach</div>
        @endif
        @if($post->skills->isNotEmpty())
            <div class="d-flex flex-wrap gap-6 mt-12">@foreach($post->skills as $skill)<a href="/?skill={{ $skill->public_id }}" class="badge badge-gray">{{ $skill->title }}</a>@endforeach</div>
        @endif
        @if($post->repostOf)
            <div class="border rounded-12 p-12 mt-16">
                <a href="{{ optional($post->repostOf->author->professionalProfile)->public_url ?: '/network/posts/'.$post->repostOf->public_id }}" class="d-inline-flex align-items-center gap-8 text-dark">
                    <img src="{{ $post->repostOf->author->getAvatar(32) }}" width="32" height="32" class="rounded-circle img-cover" alt="">
                    <span class="font-12 font-weight-bold">{{ $post->repostOf->author->full_name }}</span>
                </a>
                <div class="font-13 mt-6"><x-expandable-text :text="$post->repostOf->body" /></div>
                <a class="font-11 text-primary mt-6 d-inline-block" href="/network/posts/{{ $post->repostOf->public_id }}">{{ trans('social.view_original') }}</a>
            </div>
        @endif
    </div>

    @if($post->media->isNotEmpty())
        <div class="social-post-media-grid social-media-count-{{ min($post->media->count(), 4) }}">
            @foreach($post->media->take(4) as $media)
                <div class="social-post-media-item position-relative">
                    @if($media->type === 'link')
                        <a href="{{ $media->url }}" target="_blank" rel="nofollow noopener noreferrer" class="d-flex-center flex-column h-100 bg-gray-100 p-24 text-primary">
                            <x-iconsax-lin-link-21 class="icons" width="24px" height="24px" />
                            <strong class="font-14 mt-8 text-center">{{ $media->caption ?: parse_url($media->url, PHP_URL_HOST) }}</strong>
                            <span class="font-11 text-gray-500 mt-6 text-truncate mw-100">{{ $media->url }}</span>
                        </a>
                    @elseif($media->status === 'scanning' || $media->status === 'processing')
                        <div class="d-flex-center h-100 bg-gray-100 text-gray-500">{{ trans('social.processing_media') }}</div>
                    @elseif($media->status === 'failed')
                        <div class="d-flex-center h-100 bg-danger-20 text-danger">{{ trans('social.media_failed') }}</div>
                    @elseif($media->type === 'image')
                        <img loading="lazy" src="/network/media/{{ $media->public_id }}/original" alt="{{ $media->alt_text ?: $media->caption ?: trans('social.publication') }}" class="w-100 h-100 img-cover">
                    @elseif($media->type === 'video')
                        <video class="js-social-video w-100 h-100" controls muted playsinline preload="metadata" @if($media->poster_path)poster="/network/media/{{ $media->public_id }}/poster.jpg"@endif data-hls="{{ $media->hls_path ? '/network/media/'.$media->public_id.'/master.m3u8' : '' }}" data-progress-url="/network/posts/{{ $post->public_id }}/media/{{ $media->public_id }}/progress">
                            <source src="/network/media/{{ $media->public_id }}/original" type="{{ $media->mime_type ?: 'video/mp4' }}">
                        </video>
                    @else
                        <a href="/network/media/{{ $media->public_id }}/original" target="_blank" class="d-flex-center flex-column h-100 bg-gray-100 p-24 text-primary">
                            <x-iconsax-lin-document-download width="32px" height="32px" />
                            <span class="font-12 mt-8 text-center">{{ $media->original_name }}</span>
                        </a>
                    @endif
                </div>
            @endforeach
        </div>
    @endif

    @if($post->post_type === 'poll' && $post->pollOptions->isNotEmpty())
        <div class="js-social-poll px-20 pb-16">
            @foreach($post->pollOptions as $option)
                <form action="/network/posts/{{ $post->public_id }}/vote" method="post" data-social-ajax class="mt-8">
                    @csrf
                    <input type="hidden" name="option_public_id" value="{{ $option->public_id }}">
                    <x-action-button icon="chart" :label="$option->label" :count="$option->votes_count" count-class="js-social-poll-count" class="btn btn-outline-primary btn-block justify-content-between" />
                </form>
            @endforeach
        </div>
    @endif

    @if($post->lifecycle_status === 'published')
        <div class="px-16 pb-14">
            <div class="social-post-counters d-flex justify-content-between py-9 border-bottom-gray-200 font-11 text-gray-500">
                <span class="d-inline-flex align-items-center gap-5"><span class="social-reaction-summary-icon d-flex-center">@svg('iconsax-bul-like-1', ['width' => '13px', 'height' => '13px'])</span><span><span class="js-social-reaction-count">{{ $post->reactions_count }}</span> {{ trans('social.reactions') }}</span></span>
                <span class="d-inline-flex align-items-center flex-wrap justify-content-end gap-6">
                    <span class="d-inline-flex align-items-center gap-3"><x-iconsax-lin-eye width="15px" height="15px" /><span class="js-social-view-count">{{ $post->views_count }}</span></span>
                    <span class="d-inline-flex align-items-center gap-3"><x-iconsax-lin-message-text width="15px" height="15px" /><span class="js-social-comment-count">{{ $post->comments_count }}</span></span>
                    <span class="d-inline-flex align-items-center gap-3"><x-iconsax-lin-share width="15px" height="15px" /><span class="js-social-share-count">{{ $post->shares_count }}</span></span>
                </span>
            </div>

            <div class="social-post-actions d-flex align-items-center justify-content-around py-6 border-bottom-gray-200">
                @auth
                    <div class="dropdown js-social-reactions" data-current-reaction="{{ $post->viewer_reaction }}">
                        <x-action-button icon="heart" :label="$post->viewer_reaction ? trans('social.'.$post->viewer_reaction) : trans('social.like')" :active="!empty($post->viewer_reaction)" type="button" class="btn-transparent {{ !empty($post->viewer_reaction) ? 'text-primary' : 'text-gray-500' }}" data-toggle="dropdown" />
                        <div class="dropdown-menu p-6 social-reaction-menu">
                            @foreach(['like' => 'like-1', 'celebrate' => 'award', 'support' => 'lovely', 'insightful' => 'lamp'] as $reaction => $reactionIcon)
                                <form action="/network/posts/{{ $post->public_id }}/reactions" method="post" data-social-ajax data-reaction-type="{{ $reaction }}">
                                    @csrf
                                    <input type="hidden" name="type" value="{{ $reaction }}">
                                    <x-action-button :icon="$reactionIcon" :label="trans('social.'.$reaction)" compact class="btn-transparent p-8 {{ $post->viewer_reaction === $reaction ? 'bg-primary-20 text-primary' : 'text-gray-500' }}" icon-size="21" />
                                </form>
                            @endforeach
                        </div>
                    </div>
                    <x-action-button icon="message-text" :label="trans('social.comment')" type="button" class="js-social-focus-comment btn-transparent text-gray-500" data-comments-toggle aria-controls="{{ $commentsPanelId }}" aria-expanded="{{ $isDetail ? 'true' : 'false' }}" />
                    <div class="dropdown">
                        <x-action-button icon="share" :label="trans('social.share')" type="button" class="btn-transparent text-gray-500" data-toggle="dropdown" />
                        <div class="dropdown-menu dropdown-menu-right p-8">
                            <form action="/network/posts/{{ $post->public_id }}/share" method="post" data-social-ajax data-social-share>@csrf<input type="hidden" name="type" value="share"><x-action-button icon="share" :label="trans('social.share_external')" class="dropdown-item justify-content-start" /></form>
                            <form action="/network/posts/{{ $post->public_id }}/share" method="post" data-social-ajax data-social-copy>@csrf<input type="hidden" name="type" value="copy"><x-action-button icon="document-copy" :label="trans('social.copy_link')" class="dropdown-item justify-content-start" /></form>
                            <form action="/network/posts/{{ $post->public_id }}/share" method="post" data-social-ajax>@csrf<input type="hidden" name="type" value="repost"><x-action-button icon="repeat" :label="trans('social.repost')" class="dropdown-item justify-content-start" /></form>
                            @if(!$isOwner)
                                @if($profile)
                                    <form action="/panel/professional/follow/profile/{{ $profile->public_id }}" method="post" data-social-ajax data-toggle-active data-optimistic-toggle data-active="{{ !empty($post->viewer_following_author) ? 1 : 0 }}">
                                        @csrf<x-action-button icon="user-add" :label="!empty($post->viewer_following_author) ? trans('social.following_action') : trans('social.follow')" :active="!empty($post->viewer_following_author)" class="dropdown-item justify-content-start" />
                                    </form>
                                @endif
                                <form action="/network/posts/{{ $post->public_id }}/preference" method="post" data-social-ajax>
                                    @csrf<input type="hidden" name="preference" value="interested"><x-action-button icon="lamp" :label="trans('social.show_more_like_this')" :active="($post->viewer_preference ?? null) === 'interested'" class="dropdown-item justify-content-start" />
                                </form>
                            @endif
                        </div>
                    </div>
                @else
                    <x-action-button tag="a" icon="like-1" :label="trans('social.like')" href="/login?redirect=/network/posts/{{ $post->public_id }}" class="btn-transparent text-gray-500" />
                    <x-action-button tag="a" icon="message-text" :label="trans('social.comment')" href="/login?redirect=/network/posts/{{ $post->public_id }}" class="btn-transparent text-gray-500" />
                    <x-action-button tag="a" icon="share" :label="trans('social.share')" href="/login?redirect=/network/posts/{{ $post->public_id }}" class="btn-transparent text-gray-500" />
                @endauth
            </div>

            <section id="{{ $commentsPanelId }}" class="js-social-comments-panel social-comments-panel" aria-label="{{ trans('social.comments') }}" @if(!$isDetail) hidden @endif>
                <div class="social-comments-panel__header d-flex align-items-center justify-content-between pt-12">
                    <strong class="font-12 text-dark">{{ trans('social.most_relevant') }}</strong>
                    <span class="font-10 text-gray-500"><span class="js-social-comment-count">{{ $post->comments_count }}</span> {{ trans('social.comments') }}</span>
                </div>
                <div class="js-social-comments social-comments-list">@foreach($post->comments->take(3)->reverse() as $comment)@include('design_1.web.network.partials.comment', compact('comment', 'post'))@endforeach</div>
                @auth
                    @if($post->comments_enabled)
                        @include('design_1.web.network.partials.comment_composer', ['post' => $post])
                    @endif
                @endauth
            </section>
        </div>
    @else
        <div class="px-20 pb-20">
            <div class="d-flex align-items-center justify-content-between border-top-gray-200 pt-12">
                <span class="badge badge-gray">{{ trans('social.draft') }}</span>
                <form action="/network/posts/{{ $post->public_id }}/publish" method="post" data-social-ajax data-remove-post="true">@csrf<x-action-button icon="send-2" :label="trans('social.publish_now')" class="btn btn-primary" /></form>
            </div>
        </div>
    @endif
</article>
