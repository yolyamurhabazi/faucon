@extends('design_1.web.layouts.app')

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
            <span class="d-inline-flex-center gap-6 py-8 px-16 rounded-8 border-primary bg-primary-20 font-12 text-primary"><x-iconsax-lin-archive-book width="18px" height="18px" />{{ trans('research.scholarship_and_learning') }}</span>
            <h1 class="font-40 font-weight-bold text-dark mt-16">{{ $pageTitle }}</h1>
            <p class="font-16 text-gray-500 mt-12 mb-0">{{ $pageDescription }}</p>
            @auth<x-action-button tag="a" icon="document" :label="trans('research.deposit_a_work')" href="/panel/research" class="btn btn-primary mt-24" />@endauth
        </div>
    </section>

    <div class="container mt-40">
        @include('design_1.web.discovery.partials.catalog_search', ['action' => '/research', 'value' => request('search'), 'placeholder' => trans('research.search_placeholder'), 'resultCount' => $records->total(), 'inputId' => 'researchCatalogSearch'])
        <div id="researchLists" class="mt-16" data-body=".js-lists-body" data-view-data-path="/research">
            <div class="js-lists-body row">@include('design_1.web.research.cards')</div>
            <div class="js-no-search-result {{ $records->isEmpty() ? '' : 'd-none' }} bg-white rounded-16 p-40 mt-24 text-center text-gray-500"><x-iconsax-lin-search-status width="32px" height="32px" class="text-primary mb-8" /><div>{{ trans('research.no_results') }}</div></div>
            <div id="pagination" class="js-ajax-pagination mt-32" data-container-id="researchLists" data-container-items=".js-lists-body">{!! $records->links('vendor.pagination.design_1') !!}</div>
        </div>
    </div>
    @auth<div class="container mt-16"><details class="bg-white rounded-16 p-16"><summary class="font-13 text-primary cursor-pointer">{{ trans('research.save_search') }}</summary><form action="/research/saved-searches" method="post" class="row align-items-end mt-8">@csrf
        @if(request('search'))<input type="hidden" name="filters[search]" value="{{ request('search') }}">@endif
        <div class="col-12 col-md-5"><label class="form-label">{{ trans('research.search_name') }}</label><input name="name" class="form-control" maxlength="120" required></div>
        <div class="col-12 col-md-4 mt-12 mt-md-0"><label class="d-flex align-items-center"><input type="checkbox" name="alerts_enabled" value="1"><span class="ml-8 font-12">{{ trans('research.enable_alerts') }}</span></label></div>
        <div class="col-12 col-md-3 mt-12 mt-md-0"><x-action-button icon="bookmark" :label="trans('research.save_search')" class="btn btn-outline-primary btn-block" /></div>
    </form></details></div>@endauth
</main>
@endsection
