<section class="social-stories-shell bg-white rounded-16 mb-16" aria-labelledby="social-stories-title">
    <div class="d-flex align-items-center justify-content-between px-16 pt-14">
        <h2 id="social-stories-title" class="font-15 font-weight-bold text-dark mb-0">{{ trans('social.stories') }}</h2>
        <span class="font-11 text-gray-500">{{ trans('social.stories_expire') }}</span>
    </div>

    <div class="js-social-stories social-stories-track px-12 py-12">
        @auth
            <button type="button" class="js-social-story-create-toggle social-story-card social-story-create" aria-expanded="false" aria-controls="social-story-composer">
                <span class="social-story-media" aria-hidden="true"><img src="{{ auth()->user()->getAvatar(160) }}" alt=""></span>
                <span class="social-story-create-icon">@svg('iconsax-bul-add-circle', ['width' => '30px', 'height' => '30px'])</span>
                <span class="social-story-name">{{ trans('social.create_story') }}</span>
            </button>
        @endauth

        @foreach($stories as $story)
            @include('design_1.web.network.partials.story', compact('story'))
        @endforeach
    </div>

    @auth
        <form id="social-story-composer" action="/network/stories" method="post" enctype="multipart/form-data" class="js-social-story-form d-none border-top-gray-200 p-14" data-social-ajax data-story-form>
            @csrf
            <div class="row align-items-end">
                <div class="col-12 col-md-5">
                    <label class="font-11 text-gray-500">{{ trans('social.story_media') }}</label>
                    <input type="file" name="media" required accept="image/jpeg,image/png,image/webp,video/mp4,video/webm,video/quicktime" class="form-control js-social-story-file">
                </div>
                <div class="col-12 col-md-4 mt-8 mt-md-0">
                    <label class="font-11 text-gray-500">{{ trans('social.story_caption') }}</label>
                    <input type="text" name="caption" maxlength="2000" class="form-control" placeholder="{{ trans('social.story_caption_hint') }}">
                </div>
                <div class="col-7 col-md-2 mt-8 mt-md-0">
                    <label class="font-11 text-gray-500">{{ trans('social.visibility') }}</label>
                    <select name="visibility" class="form-control"><option value="public">{{ trans('social.public') }}</option><option value="connections">{{ trans('social.connections') }}</option></select>
                </div>
                <div class="col-5 col-md-1 mt-8 mt-md-0 d-flex justify-content-end">
                    <x-action-button icon="send-2" :label="trans('social.publish_story')" compact class="btn btn-primary" />
                </div>
            </div>
            <div class="js-social-form-errors invalid-feedback d-block"></div>
        </form>
    @endauth
</section>
