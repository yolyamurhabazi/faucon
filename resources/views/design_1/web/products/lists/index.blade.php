@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="{{ getDesign1StylePath("products_lists") }}">
@endpush

@php
    $pageOverlayImage = getThemePageBackgroundSettings('products_lists_overlay_image');
@endphp

@section("content")
    <main class="pb-120">
        <div class="container">

            {{-- Header --}}
            <div class="products-lists-header catalog-header-without-hero position-relative z-index-2">
                <div class="products-lists-header__mask z-index-5"></div>
                <div class="position-relative d-flex align-items-start bg-white rounded-32 z-index-8">
                    <div class="d-flex flex-column p-32">
                        <div class="d-flex-center size-64 rounded-12 bg-accent-30">
                            <x-iconsax-bul-bag-happy class="icons text-accent" width="32px" height="32px"/>
                        </div>

                        <div class="d-flex align-items-center mt-16 text-gray-500">
                            <a href="/" class="text-gray-500">{{ getPlatformName() }}</a>
                            <x-iconsax-lin-arrow-right-1 class="mx-4" width="16px" height="16px"/>
                            <span class="">{{ trans('update.store') }}</span>
                        </div>

                        <h1 class="font-24 font-weight-bold mt-12">{{ trans('update.store') }}</h1>
                        <div class="font-12 text-gray-500 mt-8">{{ trans('update.buy_virtual_and_physical_products_in_the_easiest_way') }}</div>
                    </div>

                    @if(!empty($pageOverlayImage))
                        <div class="products-lists-header__overlay-img">
                            <img src="{{ $pageOverlayImage }}" alt="{{ trans('update.overlay_image') }}" class="img-cover">
                        </div>
                    @endif
                </div>
            </div>

        </div>
        <div class="container mt-24">
            @include('design_1.web.discovery.partials.catalog_search', ['action' => $pageBasePath ?? '/products', 'value' => request('search'), 'resultCount' => $total, 'inputId' => 'productCatalogSearch'])
            <div class="row">
                <div class="col-12 mt-4">
                    <div id="listsContainer" class="" data-body=".js-lists-body" data-view-data-path="{{ $pageBasePath ?? '/products' }}">
                        <div class="js-lists-body row">
                            @include("design_1.web.products.components.cards.grids.index", ['products' => $products, 'gridCardClassName' => 'col-12 col-lg-6 mt-24'])
                        </div>

                        {{-- Pagination --}}
                        <div id="pagination" class="js-ajax-pagination" data-container-id="listsContainer" data-container-items=".js-lists-body">
                            {!! $pagination !!}
                        </div>
                    </div>


                    {{-- Seo Content --}}
                    <div class="js-page-bottom-seo-content">
                        @include('design_1.web.products.lists.includes.bottom_seo_content', ['seoContent' => !empty($pageBottomSeoContent) ? $pageBottomSeoContent : null])
                    </div>
                </div>

            </div>
        </div>

    </main>
@endsection
