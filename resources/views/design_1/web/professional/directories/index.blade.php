@extends('design_1.web.layouts.app')

@php
    $directoryIcon = match($directoryType) {
        'startups' => 'building-4',
        'projects' => 'folder-open',
        'freelancers' => 'briefcase',
        default => 'profile-2user',
    };
@endphp

@push('meta')
    <meta name="description" content="{{ Str::limit(strip_tags($pageDescription), 160) }}">
    <meta property="og:title" content="{{ $pageTitle }}">
    <meta property="og:description" content="{{ Str::limit(strip_tags($pageDescription), 180) }}">
    <meta property="og:url" content="{{ url()->current() }}">
@endpush

@section('content')
    <main class="pb-120">
        <section class="bg-white py-56">
            <div class="container text-center">
                <span class="d-inline-flex-center gap-6 py-8 px-16 rounded-8 border-primary bg-primary-20 font-12 text-primary">@svg("iconsax-lin-{$directoryIcon}", ['width' => '18px', 'height' => '18px', 'class' => 'icons']){{ trans('ecosystem.ecosystem') }}</span>
                <h1 class="font-40 font-weight-bold text-dark mt-16">{{ $pageTitle }}</h1>
                <p class="font-16 text-gray-500 mt-12 mb-0">{{ $pageDescription }}</p>
            </div>
        </section>

        <div class="container mt-40">
            @include('design_1.web.discovery.partials.catalog_search', [
                'action' => $pageBasePath,
                'value' => request('search'),
                'placeholder' => trans('ecosystem.search_placeholder'),
                'resultCount' => $items->total(),
                'inputId' => 'professionalDirectorySearch',
            ])
            <div id="professionalDirectoryLists" class="mt-16" data-body=".js-lists-body" data-view-data-path="{{ $pageBasePath }}">
                <div class="js-lists-body row">
                    @include($cardView, ['items' => $items])
                </div>
                <div class="js-no-search-result {{ $items->isEmpty() ? '' : 'd-none' }} bg-white rounded-16 p-32 mt-24 text-center text-gray-500"><x-iconsax-lin-search-status width="32px" height="32px" class="text-primary mb-8" /><div>{{ trans('ecosystem.no_results') }}</div></div>
                <div id="pagination" class="js-ajax-pagination mt-32" data-container-id="professionalDirectoryLists" data-container-items=".js-lists-body">{!! $items->links('vendor.pagination.design_1') !!}</div>
            </div>
        </div>
    </main>
@endsection
