<section class="social-home-feed social-network-page" data-social-network data-active-tab="{{ $tab }}" aria-labelledby="social-feed-title">
    <h1 id="social-feed-title" class="sr-only" tabindex="-1" data-shell-title>
        {{ $tab === 'drafts' ? trans('social.drafts') : $pageTitle }}
    </h1>

    <nav class="social-feed-tabs bg-white rounded-16 p-6 d-flex align-items-center gap-4 mb-16" aria-label="{{ trans('social.network') }}">
        @foreach(['for_you', 'following', 'latest'] as $feedTab)
            <a href="/?tab={{ $feedTab }}" data-social-tab="{{ $feedTab }}" class="flex-fill text-center rounded-12 py-10 font-12 {{ $tab === $feedTab ? 'bg-primary text-white' : 'text-gray-500' }}">{{ trans('social.'.$feedTab) }}</a>
        @endforeach
        @if(!empty(getFeaturesSettings('social_video')))
            <a href="/?tab=videos" data-social-tab="videos" class="flex-fill text-center rounded-12 py-10 font-12 {{ $tab === 'videos' ? 'bg-primary text-white' : 'text-gray-500' }}">{{ trans('social.videos') }}</a>
        @endif
    </nav>

    @include('design_1.web.network.partials.stories', ['stories' => $stories])

    @auth
        <section class="social-composer bg-white rounded-16 p-16 mb-16" aria-label="{{ trans('social.publish') }}">
            <form action="/network/posts" method="post" enctype="multipart/form-data" class="js-social-form" data-social-ajax data-reset-on-success="true">
                @csrf
                <div class="d-flex align-items-start">
                    <img src="{{ auth()->user()->getAvatar(44) }}" class="social-composer-avatar rounded-circle img-cover" alt="">
                    <textarea name="body" rows="2" maxlength="10000" class="form-control ml-10 js-social-body social-composer-input" placeholder="{{ trans('social.share_something') }}"></textarea>
                </div>

                <div class="js-social-media-preview social-media-preview d-flex flex-wrap gap-8 mt-10"></div>
                <div class="js-social-poll-options d-none mt-10">
                    <input name="poll_options[]" disabled class="form-control" placeholder="{{ trans('social.poll_option') }} 1">
                    <input name="poll_options[]" disabled class="form-control mt-8" placeholder="{{ trans('social.poll_option') }} 2">
                </div>
                <div class="js-social-link-field d-none mt-10">
                    <input name="link_url" disabled type="url" class="form-control" placeholder="https://example.org/resource">
                </div>

                <details class="social-composer-advanced mt-10">
                    <summary class="font-11 text-primary cursor-pointer">{{ trans('social.advanced_options') }}</summary>
                    <div class="row mt-8">
                        <div class="col-12 col-md-6">
                            <label class="font-11 text-gray-500">{{ trans('social.publisher') }}</label>
                            <select class="js-social-publisher form-control" name="publisher_public_id">
                                <option value="">{{ trans('social.personal_profile') }}</option>
                                @foreach($publisherOptions as $publisher)
                                    <option value="{{ $publisher['public_id'] }}" data-type="{{ $publisher['type'] }}">{{ ucfirst($publisher['type']) }} · {{ $publisher['label'] }}</option>
                                @endforeach
                            </select>
                            <input type="hidden" name="publisher_type" class="js-social-publisher-type">
                        </div>
                        <div class="col-6 col-md-3 mt-8 mt-md-0">
                            <label class="font-11 text-gray-500">{{ trans('social.scheduled_at') }}</label>
                            <input type="datetime-local" name="scheduled_at" class="form-control">
                        </div>
                        <div class="col-6 col-md-3 mt-8 mt-md-0">
                            <label class="font-11 text-gray-500">{{ trans('social.language') }}</label>
                            <select name="language" class="form-control"><option value="fr">Français</option><option value="en">English</option></select>
                        </div>
                        <div class="col-6 col-md-3 mt-8">
                            <label class="font-11 text-gray-500">{{ trans('social.publication_status') }}</label>
                            <select name="lifecycle_status" class="form-control"><option value="published">{{ trans('social.publish') }}</option><option value="draft">{{ trans('social.save_draft') }}</option></select>
                        </div>
                        <div class="col-12 mt-8">
                            <label class="font-11 text-gray-500">{{ trans('social.linked_skills') }}</label>
                            <select name="skill_ids[]" class="form-control" multiple>
                                @foreach($skills as $skill)<option value="{{ $skill->public_id }}">{{ $skill->title }}</option>@endforeach
                            </select>
                            <div class="font-10 text-gray-500 mt-4">{{ trans('social.linked_skills_hint') }}</div>
                        </div>
                        <div class="col-12 mt-8">
                            <label class="d-flex align-items-center gap-8">
                                <input type="hidden" name="comments_enabled" value="0">
                                <input type="checkbox" name="comments_enabled" value="1" checked>
                                <span class="font-12">{{ trans('social.comments_enabled') }}</span>
                            </label>
                        </div>
                    </div>
                </details>

                <div class="social-composer-actions d-flex align-items-center justify-content-between mt-12 pt-10 border-top-gray-200">
                    <div class="d-flex align-items-center min-width-0">
                        <label class="ui-action social-composer-action mb-0 cursor-pointer">
                            <input type="file" name="media[]" class="js-social-media-input d-none" accept="image/*,video/mp4,video/webm,video/quicktime,.pdf,.doc,.docx,.ppt,.pptx,.xls,.xlsx" multiple>
                            @svg('iconsax-lin-gallery-add', ['width' => '20px', 'height' => '20px', 'class' => 'text-success'])
                            <span class="ui-action__label">{{ trans('social.media') }}</span>
                        </label>
                        <x-action-button icon="video" :label="trans('social.video')" type="button" class="js-social-open-video social-composer-action text-danger" icon-size="20" />
                        <x-action-button icon="chart" :label="trans('social.poll')" type="button" class="js-social-toggle-poll social-composer-action text-warning" icon-size="20" />
                        <x-action-button icon="link-21" :label="trans('social.link')" type="button" class="js-social-toggle-link social-composer-action text-primary" icon-size="20" />
                    </div>
                    <div class="d-flex align-items-center gap-6">
                        <select name="visibility" class="form-control social-composer-visibility">
                            <option value="public">{{ trans('social.public') }}</option>
                            <option value="connections">{{ trans('social.connections') }}</option>
                            <option value="private">{{ trans('social.private') }}</option>
                        </select>
                        <x-action-button icon="send-2" :label="trans('social.publish')" class="btn btn-primary js-social-submit" />
                    </div>
                </div>
                <div class="js-social-form-errors invalid-feedback d-block"></div>
            </form>
        </section>
    @else
        <a href="/login?redirect=%2F" data-no-shell class="social-network-signin bg-white rounded-16 p-16 mb-16 d-flex align-items-center justify-content-between">
            <span class="font-13 text-dark">{{ trans('social.sign_in_to_publish') }}</span>
            <span class="btn btn-primary btn-sm">{{ trans('auth.login') }}</span>
        </a>
    @endauth

    @if($tab === 'videos')
        <div class="d-flex justify-content-end mb-12"><x-action-button icon="play" :label="trans('social.autoplay_setting')" type="button" class="js-social-autoplay-toggle btn btn-sm btn-outline-primary" /></div>
    @endif

    <x-action-button icon="repeat" :label="trans('social.new_posts')" type="button" class="js-social-new-posts btn btn-primary btn-block rounded-16 mb-16 d-none" />
    <div class="js-social-feed" aria-live="polite">
        @include('design_1.web.network.partials.posts', ['posts' => $posts, 'videos' => $videosOnly, 'discoveryBlocks' => $discoveryBlocks, 'feedSeed' => $feedSeed])
    </div>
    <div class="js-social-empty {{ $posts->isEmpty() ? '' : 'd-none' }} bg-white rounded-16 p-32 text-center text-gray-500">{{ trans('social.no_posts') }}</div>
    <div class="d-flex-center mt-16">
        <x-action-button icon="repeat" :label="trans('social.load_more')" type="button" class="js-social-load-more btn btn-outline-primary {{ $posts->hasMorePages() ? '' : 'd-none' }}" data-next-cursor="{{ $posts->nextCursor()?->encode() }}" />
    </div>
    <div class="js-social-infinite-sentinel" aria-hidden="true"></div>

    <div class="js-social-story-viewer social-story-viewer d-none" role="dialog" aria-modal="true" aria-labelledby="social-story-viewer-name">
        <button type="button" class="js-social-story-close social-story-backdrop" aria-label="{{ trans('public.close') }}"></button>
        <div class="social-story-viewer-panel">
            <div class="social-story-progress"><span></span></div>
            <div class="social-story-viewer-header d-flex align-items-center">
                <img class="js-social-story-avatar rounded-circle img-cover" width="36" height="36" alt="">
                <div class="ml-8 min-width-0"><strong id="social-story-viewer-name" class="js-social-story-name d-block font-13 text-white text-truncate"></strong><span class="js-social-story-expiry font-10 text-white-70"></span></div>
                <x-action-button icon="close-circle" :label="trans('public.close')" compact type="button" class="js-social-story-close btn-transparent text-white ml-auto" />
            </div>
            <div class="js-social-story-stage social-story-viewer-stage"></div>
            <p class="js-social-story-caption social-story-viewer-caption d-none"></p>
        </div>
    </div>
</section>
