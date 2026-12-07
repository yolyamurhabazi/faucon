@php
    $replyTarget = $replyTarget ?? null;
    $isReply = !empty($replyTarget);
    $composerKey = $post->public_id.'-'.($replyTarget ?: 'root');
@endphp

<form action="/network/posts/{{ $post->public_id }}/comments" method="post"
      class="js-social-comment-form social-comment-composer {{ $isReply ? 'js-social-reply-form d-none ml-24' : '' }}"
      data-social-ajax data-comment-form @if($isReply) data-reply-target="{{ $replyTarget }}" @endif>
    @csrf
    @if($isReply)<input type="hidden" name="parent_id" value="{{ $replyTarget }}">@endif

    <div class="d-flex align-items-start">
        <img src="{{ auth()->user()->getAvatar($isReply ? 28 : 34) }}" width="{{ $isReply ? 28 : 34 }}" height="{{ $isReply ? 28 : 34 }}" class="social-comment-composer__avatar rounded-circle img-cover" alt="">
        <div class="social-comment-composer__surface ml-8 flex-grow-1 min-width-0">
            <textarea name="body" rows="1" maxlength="5000" class="js-social-comment-body social-comment-composer__input" placeholder="{{ trans('social.write_comment') }}" aria-label="{{ trans('social.write_comment') }}"></textarea>
            <input type="hidden" name="gif_url" class="js-social-gif-url">

            <div class="js-social-comment-gif-preview social-comment-gif-preview d-none" aria-live="polite">
                <img src="" alt="{{ trans('social.selected_gif') }}">
                <x-action-button icon="close-circle" :label="trans('social.remove_gif')" compact type="button" class="js-social-gif-remove social-comment-gif-preview__remove btn-transparent" icon-size="18" />
            </div>

            <div class="social-comment-composer__toolbar d-flex align-items-center">
                <x-action-button icon="emoji-happy" :label="trans('social.add_emoji')" compact type="button" class="js-social-emoji-toggle social-comment-tool btn-transparent text-gray-500" icon-size="18" aria-expanded="false" aria-controls="emoji-picker-{{ $composerKey }}" />
                <x-action-button icon="gallery-add" :label="trans('social.add_gif')" compact type="button" class="js-social-gif-toggle social-comment-tool btn-transparent text-gray-500" icon-size="18" aria-expanded="false" aria-controls="gif-picker-{{ $composerKey }}" />
                <x-action-button icon="send-2" :label="$isReply ? trans('social.reply') : trans('social.send')" compact class="social-comment-send btn-transparent text-primary ml-auto" icon-size="18" />
            </div>

            <div id="emoji-picker-{{ $composerKey }}" class="js-social-emoji-picker social-comment-popover social-emoji-picker" hidden>
                @foreach(['😀','😂','😍','👏','🎉','❤️','👍','🙏','💡','🔥','✅','🤝'] as $emoji)
                    <button type="button" class="js-social-emoji-option social-emoji-picker__option" data-emoji="{{ $emoji }}" aria-label="{{ trans('social.add_emoji') }} {{ $emoji }}">{{ $emoji }}</button>
                @endforeach
            </div>

            <div id="gif-picker-{{ $composerKey }}" class="js-social-gif-picker social-comment-popover social-gif-picker" hidden>
                <div class="social-gif-picker__search d-flex align-items-center">
                    <input type="search" class="js-social-gif-query form-control" maxlength="80" placeholder="{{ trans('social.search_gif') }}" aria-label="{{ trans('social.search_gif') }}">
                    <x-action-button icon="search-normal" :label="trans('public.search')" compact type="button" class="js-social-gif-search btn btn-primary ml-6" icon-size="17" />
                </div>
                <div class="js-social-gif-status social-gif-picker__status font-10 text-gray-500 mt-8" aria-live="polite"></div>
                <div class="js-social-gif-results social-gif-picker__results mt-8"></div>
                <div class="social-gif-picker__attribution font-9 text-gray-500 mt-6">{{ trans('social.powered_by_tenor') }}</div>
            </div>
        </div>
    </div>
    <div class="js-social-form-errors invalid-feedback d-block ml-42"></div>
</form>
