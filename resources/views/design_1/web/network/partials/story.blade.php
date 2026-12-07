@php
    $storyProfile = $story->author->professionalProfile;
@endphp

<a href="/network/stories/{{ $story->public_id }}/media"
   class="js-social-story social-story-card"
   data-story-open="/network/stories/{{ $story->public_id }}"
   data-story-view="/network/stories/{{ $story->public_id }}/view"
   data-story-id="{{ $story->public_id }}"
   aria-label="{{ trans('social.view_story_by', ['name' => $story->author->full_name]) }}">
    <span class="social-story-media" aria-hidden="true">
        @if($story->media_type === 'image')
            <img loading="lazy" src="/network/stories/{{ $story->public_id }}/media" alt="">
        @else
            <img loading="lazy" src="{{ $story->author->getAvatar(160) }}" alt="">
            <span class="social-story-video-icon">@svg('iconsax-bul-video', ['width' => '28px', 'height' => '28px'])</span>
        @endif
    </span>
    <span class="social-story-avatar"><img src="{{ $story->author->getAvatar(36) }}" alt=""></span>
    <span class="social-story-name">{{ $story->author->full_name }}</span>
</a>
