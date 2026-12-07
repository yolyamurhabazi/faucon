@extends('design_1.web.layouts.app')

@section('content')
    @if(!empty($reactPostEnabled))
        <div id="react-post-detail-root"></div>
        <script type="application/json" id="react-post-detail-data">@json($reactPostData)</script>
        <noscript><meta http-equiv="refresh" content="0;url={{ request()->url() }}?react=0"><p><a href="{{ request()->url() }}?react=0">{{ trans('public.view') }}</a></p></noscript>
    @else
        <section class="social-home-feed social-network-page" data-social-network data-active-tab="latest" aria-labelledby="social-post-detail-title">
            <h1 id="social-post-detail-title" class="sr-only" tabindex="-1" data-shell-title>{{ $pageTitle }}</h1>
            @include('design_1.web.network.partials.post', ['post' => $post, 'detailMode' => true])
        </section>
    @endif
@endsection

@if(!empty($reactPostEnabled))
    @push('scripts_top')
        @viteReactRefresh
        @vite('resources/js/react-home/app.tsx')
    @endpush
@endif
