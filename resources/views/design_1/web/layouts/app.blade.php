@php
    $rtlLanguages = !empty($generalSettings['rtl_languages']) ? $generalSettings['rtl_languages'] : [];
    $isRtl = ((in_array(mb_strtoupper(app()->getLocale()), $rtlLanguages)) or (!empty($generalSettings['rtl_layout']) and $generalSettings['rtl_layout'] == 1));
    $themeCustomCssAndJs = getThemeCustomCssAndJs();
    $publicDiscoveryShell = app(\App\Services\Discovery\PublicDiscoveryShellService::class)->context(request());
    $designAppCssVersion = @filemtime(public_path('assets/design_1/css/app.min.css')) ?: '1';
    $designAppJsVersion = @filemtime(public_path('assets/design_1/js/app.min.js')) ?: '1';
@endphp

<!DOCTYPE html>
<html lang="{{ app()->getLocale() }}" class="{{ $publicDiscoveryShell['enabled'] ? 'public-discovery-shell-document' : '' }}">

<head>
    @include('design_1.web.includes.metas')
    @stack('meta')
    <title>{{ $pageTitle ?? '' }}{{ !empty($generalSettings['site_name']) ? (' | '.$generalSettings['site_name']) : '' }}</title>
    @if($publicDiscoveryShell['enabled'])
        <link rel="canonical" href="{{ url()->current() }}">
    @endif

    <!-- General CSS File -->
    <link rel="stylesheet" href="/assets/default/vendors/simplebar/simplebar.css">
    <link rel="stylesheet" href="/assets/design_1/css/app.min.css?v={{ $designAppCssVersion }}">

    @if($isRtl)
        <link rel="stylesheet" href="/assets/design_1/css/rtl-app.min.css">
    @endif

    @if(!isset($appHeader) && !empty($themeHeaderData['component_name']))
        <link rel="stylesheet" href="{{ getDesign1StylePath("theme/headers/{$themeHeaderData['component_name']}") }}">
        @if($themeHeaderData['component_name'] !== 'mobile')
            <link rel="stylesheet" href="{{ getDesign1StylePath('theme/headers/mobile') }}">
        @endif
    @endif

    @stack('styles_top')
    @stack('scripts_top')

    <style>
        html, body, #app { max-width: 100%; overflow-x: hidden; }

        {!! !empty($themeCustomCssAndJs['css']) ? $themeCustomCssAndJs['css'] : '' !!}

        {!! getThemeFontsSettings() !!}

        {!! getThemeColorsSettings(!empty($landingItem) ? $landingItem : null) !!}
    </style>

</head>

<body class="bg-gray {{ $isRtl ? 'rtl' : '' }} {{ "{$userThemeColorMode}-mode" }} {{ $publicDiscoveryShell['enabled'] ? 'public-discovery-shell-active' : '' }}">

<div id="app">

    @if(!$publicDiscoveryShell['enabled'] && !isset($appHeader) && !empty($floatingBar) and $floatingBar->position == 'top')
        <div id="appTopFloatingBarArea">
            @include('design_1.web.includes.floating_bar')
        </div>
    @endif

    @if($publicDiscoveryShell['enabled'])
        <div class="public-discovery-shell" data-public-discovery-shell data-shell-module="{{ $publicDiscoveryShell['module'] }}" data-shell-updated-label="{{ trans('discovery.content_updated') }}" data-shell-error-label="{{ trans('discovery.navigation_failed') }}">
            @include('design_1.web.discovery.shell.header')

            <div class="public-discovery-loader" data-shell-loader role="status" aria-label="{{ trans('discovery.loading') }}" hidden>
                <span class="public-discovery-loader__dots" aria-hidden="true">
                    <span></span><span></span><span></span>
                </span>
            </div>

            <div class="public-discovery-shell__grid">
                @include('design_1.web.discovery.shell.left_rail')

                <!-- PUBLIC_SHELL_CENTER_START -->
                <main id="publicDiscoveryCenter" class="public-discovery-shell__center" data-public-shell-center aria-live="polite" aria-busy="false">
                    @yield('content')
                </main>
                <!-- PUBLIC_SHELL_CENTER_END -->

                <!-- PUBLIC_SHELL_RIGHT_START -->
                <aside id="publicDiscoveryRight" class="public-discovery-right" data-public-shell-right aria-label="{{ trans('discovery.recommendations') }}">
                    @include('design_1.web.discovery.shell.right_rail')
                </aside>
                <!-- PUBLIC_SHELL_RIGHT_END -->
            </div>

            @include('design_1.web.discovery.shell.mobile_nav')
            <div class="sr-only" data-shell-announcer aria-live="assertive" aria-atomic="true"></div>
        </div>
    @else
    @if(!isset($appHeader) and !empty($themeHeaderData['component_name']))
        <div id="appHeaderArea">
            @include("design_1.web.theme.headers.{$themeHeaderData['component_name']}.index")
        </div>
    @endif

    {{-- Content --}}
    @yield('content')

    @if(!isset($appFooter))
        <div id="appFooterArea">
            @include("design_1.web.theme.footers.minimal")
        </div>
    @endif
    @endif

    @if(!$publicDiscoveryShell['enabled'] && !isset($appHeader))
        @include('design_1.web.includes.advertise_modal.index')
    @endif

    @if(!$publicDiscoveryShell['enabled'] && !isset($appHeader) && !empty($floatingBar) and $floatingBar->position == 'bottom')
        <div id="appBottomFloatingBarArea">
            @include('design_1.web.includes.floating_bar')
        </div>
    @endif

    @if(!isset($appHeader))
        {{-- Cart Drawer --}}
        @include('design_1.web.cart.drawer.index')
    @endif

    @guest
        @unless(request()->is('login', 'register', 'verification', 'forget-password', 'reset-password/*'))
            @include('design_1.web.auth.theme_1.modal')
        @endunless
    @endguest

    @include('design_1.shared.messenger_overlay')

</div>

<!-- Template JS File -->
<script>
    var siteDomain = '{{ url('') }}';
    window.uiActionTranslations = {!! json_encode([
        'confirm' => trans('ui.confirm'),
        'cancel' => trans('ui.cancel'),
        'confirmationTitle' => trans('ui.confirm_action'),
        'failed' => trans('ui.request_failed'),
        'forbidden' => trans('ui.forbidden'),
        'tooMany' => trans('ui.too_many_requests'),
        'copied' => trans('ui.link_copied'),
        'copyFailed' => trans('ui.copy_failed'),
    ], JSON_HEX_TAG | JSON_HEX_APOS | JSON_HEX_AMP | JSON_HEX_QUOT) !!};
    var deleteAlertTitle = '{{ trans('public.are_you_sure') }}';
    var deleteAlertHint = '{{ trans('public.deleteAlertHint') }}';
    var deleteAlertConfirm = '{{ trans('public.deleteAlertConfirm') }}';
    var deleteAlertCancel = '{{ trans('public.cancel') }}';
    var deleteAlertSuccess = '{{ trans('public.success') }}';
    var deleteAlertFail = '{{ trans('public.fail') }}';
    var deleteAlertFailHint = '{{ trans('public.deleteAlertFailHint') }}';
    var deleteAlertSuccessHint = '{{ trans('public.deleteAlertSuccessHint') }}';
    var forbiddenRequestToastTitleLang = '{{ trans('public.forbidden_request_toast_lang') }}';
    var forbiddenRequestToastMsgLang = '{{ trans('public.forbidden_request_toast_msg_lang') }}';
    var priceInvalidHintLang = '{{ trans('update.price_invalid_hint') }}';
    var clearLang = '{{ trans('clear') }}';
    var requestSuccessLang = '{{ trans('public.request_success') }}';
    var saveSuccessLang = '{{ trans('webinars.success_store') }}';
    var requestFailedLang = '{{ trans('public.request_failed') }}';
    var oopsLang = '{{ trans('update.oops') }}';
    var somethingWentWrongLang = '{{ trans('update.something_went_wrong') }}';
    var loadingDataPleaseWaitLang = '{{ trans('update.loading_data,_please_wait') }}';
    var deleteRequestLang = '{{ trans('update.delete_request') }}';
    var deleteRequestTitleLang = '{{ trans('update.delete_request_title') }}';
    var deleteRequestDescriptionLang = '{{ trans('update.delete_request_description') }}';
    var requestDetailsLang = '{{ trans('update.request_details') }}';
    var sendRequestLang = '{{ trans('update.send_request') }}';
    var closeLang = '{{ trans('public.close') }}';
    var generatedContentLang = '{{ trans('update.generated_content') }}';
    var copyLang = '{{ trans('public.copy') }}';
    var doneLang = '{{ trans('public.done') }}';
    var jsCurrentCurrency = '{{ $currency }}';
    var defaultLocale = '{{ getUserLocale() }}';
    var appLocale = '{{ app()->getLocale() }}';
    var dangerCloseIcon = `<x-iconsax-lin-add class="icons text-danger" width="24" height="24"/>`;
    var directSendIcon = `<x-iconsax-lin-direct-send class="icons text-primary" width="24" height="24"/>`;
    var closeIcon = `<x-iconsax-lin-add class="close-icon" width="25px" height="25px"/>`;
    var bulDangerIcon = `<x-iconsax-bul-danger class="icons text-white" width="32px" height="32px"/>`;
    var defaultAvatarPath = "{{ getDefaultAvatarPath() }}";
    var themeColorsMode = @json(getThemeColorsMode());
</script>

@if(!empty(getFeaturesSettings('professional_network')) && !empty(getFeaturesSettings('social_feed_v2')))
    <script>
        window.socialRealtimeConfig = {
            enabled: @json(!empty(getFeaturesSettings('social_realtime')) && config('broadcasting.default') === 'pusher'),
            key: @json(config('broadcasting.connections.pusher.key')),
            cluster: @json(config('broadcasting.connections.pusher.options.cluster')),
            wsHost: @json(config('broadcasting.connections.pusher.options.host')),
            wsPort: @json(config('broadcasting.connections.pusher.options.port')),
            wssPort: @json(config('broadcasting.connections.pusher.options.port')),
            forceTLS: @json(config('broadcasting.connections.pusher.options.useTLS')),
            authEndpoint: @json(url('/broadcasting/auth'))
        };
        window.socialNetworkConfig = {
            feedUrl: @json(url('/network/feed')),
            eventsUrl: @json(url('/network/events')),
            healthUrl: @json(url('/network/health')),
            gifsUrl: @json(url('/network/gifs')),
            loginUrl: @json(url('/login')),
            pollingSeconds: @json((int) app(\App\Services\Professional\ProfessionalSettingsService::class)->get('social.polling_seconds', 15)),
            autoplayVisibility: @json((int) app(\App\Services\Professional\ProfessionalSettingsService::class)->get('social.autoplay_visibility_percent', 65) / 100),
            translations: {
                error: @json(trans('update.something_went_wrong')),
                copied: @json(trans('social.copy_success')),
                follow: @json(trans('social.follow')),
                following: @json(trans('social.following_action')),
                like: @json(trans('social.like')),
                celebrate: @json(trans('social.celebrate')),
                support: @json(trans('social.support')),
                insightful: @json(trans('social.insightful')),
                storyPublished: @json(trans('social.story_published')),
                expiresSoon: @json(trans('social.expires_soon')),
                searchingGifs: @json(trans('social.searching_gifs')),
                noGifs: @json(trans('social.no_gifs')),
                gifUnavailable: @json(trans('social.gif_unavailable'))
            }
        };
    </script>
@endif

<script type="text/javascript" src="/assets/design_1/js/app.min.js?v={{ $designAppJsVersion }}"></script>
@if(!empty(getFeaturesSettings('professional_network')) && !empty(getFeaturesSettings('social_feed_v2')) && empty($reactHomeEnabled) && empty($reactPostEnabled))
    <script type="text/javascript" src="{{ getDesign1ScriptPath('social_network') }}"></script>
@endif
<script type="text/javascript" src="/assets/default/vendors/simplebar/simplebar.min.js"></script>
<script defer src="/assets/design_1/js/parts/content_delete.min.js"></script>

@if(empty($justMobileApp) and checkShowCookieSecurityDialog() and empty($dontShowCookieSecurity))
    @include('design_1.web.includes.cookie_security.cookie-security')
@endif

@if(session()->has('toast'))
    <script>
        (function () {
            "use strict";

            showToast('{{ session()->get('toast')['status'] }}', '{{ session()->get('toast')['title'] ?? '' }}', '{{ session()->get('toast')['msg'] ?? '' }}')
        })(jQuery)
    </script>
@endif

@if(!$publicDiscoveryShell['enabled'] && !isset($appHeader))
    @include('design_1.web.includes.purchase_notifications')
@endif


@stack('styles_bottom')
@stack('scripts_bottom')

@stack('scripts_bottom2')

<script>

    @if(session()->has('registration_package_limited'))
    (function () {
        "use strict";

        handleFireSwalModal('{!! session()->get('registration_package_limited') !!}', 32)
    })(jQuery)

    {{ session()->forget('registration_package_limited') }}
    @endif

    {!! !empty($themeCustomCssAndJs['js']) ? $themeCustomCssAndJs['js'] : '' !!}
</script>

<script src="/assets/design_1/js/parts/general.min.js"></script>

@stack('body_end')
</body>
</html>
