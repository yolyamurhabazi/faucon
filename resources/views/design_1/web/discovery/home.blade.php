@extends('design_1.web.layouts.app')

@section('content')
    @if(!empty($socialHomeEnabled))
        @if(!empty($reactHomeEnabled))
            <div id="react-home-feed-root"></div>
            <script type="application/json" id="react-home-feed-data">@json($reactHomeData)</script>
            <noscript><meta http-equiv="refresh" content="0;url=/?react=0"><p><a href="/?react=0">{{ trans('public.view') }}</a></p></noscript>
        @else
            @include('design_1.web.network.partials.home_feed')
        @endif
    @else
    <div class="public-discovery-home">
        <section class="public-discovery-welcome bg-white rounded-24">
            <div>
                <span class="public-discovery-welcome__eyebrow"><x-iconsax-lin-magic-star width="18px" height="18px" />{{ trans('discovery.for_you') }}</span>
                <h1 tabindex="-1" data-shell-title>{{ trans('discovery.discovery_title') }}</h1>
                <p>{{ trans('discovery.discovery_subtitle') }}</p>
            </div>
            <div class="public-discovery-welcome__art" aria-hidden="true"><x-iconsax-lin-discover-1 width="52px" height="52px" /></div>
        </section>

        <section class="public-discovery-quick bg-white rounded-24">
            <h2>{{ trans('discovery.quick_actions') }}</h2>
            <div class="public-discovery-quick__grid">
                <a href="/classes"><span><x-iconsax-lin-book-1 width="21px" height="21px" /></span>{{ trans('discovery.browse_courses') }}</a>
                @auth
                    @if(!empty(getFeaturesSettings('research_repository')))<a href="/panel/research" data-no-shell><span><x-iconsax-lin-archive-book width="21px" height="21px" /></span>{{ trans('discovery.deposit_research') }}</a>@endif
                    @if(!empty(getFeaturesSettings('professional_projects')))<a href="/panel/professional/projects" data-no-shell><span><x-iconsax-lin-folder-add width="21px" height="21px" /></span>{{ trans('discovery.create_project') }}</a>@endif
                    @if(!empty(getFeaturesSettings('startup_ecosystem')))<a href="/panel/startups" data-no-shell><span><x-iconsax-lin-building-4 width="21px" height="21px" /></span>{{ trans('discovery.create_startup') }}</a>@endif
                @else
                    <a href="/login" data-no-shell><span><x-iconsax-lin-login-1 width="21px" height="21px" /></span>{{ trans('discovery.login') }}</a>
                @endauth
            </div>
        </section>

        @forelse($discoverySections as $section)
            @include('design_1.web.discovery.partials.home_section', ['section' => $section])
        @empty
            <section class="public-discovery-empty bg-white rounded-24">
                <x-iconsax-lin-magic-star width="36px" height="36px" />
                <p>{{ trans('discovery.no_recommendations') }}</p>
            </section>
        @endforelse
    </div>
    @endif
@endsection

@if(!empty($reactHomeEnabled))
    @push('scripts_top')
        @viteReactRefresh
        @vite('resources/js/react-home/app.tsx')
    @endpush
@endif
