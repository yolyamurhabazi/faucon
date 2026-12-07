@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="/assets/default/vendors/swiper/swiper-bundle.min.css">
    <link rel="stylesheet" href="{{ getDesign1StylePath("swiperjs") }}">
    <link rel="stylesheet" href="{{ getDesign1StylePath("blog_lists") }}">
@endpush

@php
    $pageOverlayImage = getThemePageBackgroundSettings('blog_lists_overlay_image');
@endphp

@section("content")
    <main class="pb-56">
        {{-- Header --}}
        <div class="container">
            {{-- Header --}}
            @include('design_1.web.blog.lists.includes.header')

            {{-- Featured Categories --}}
            @include('design_1.web.blog.lists.includes.featured_categories')

            {{-- Featured Posts --}}
            @include('design_1.web.blog.lists.includes.featured_posts')


        </div>


        <div class="container mt-24">
            @include('design_1.web.discovery.partials.catalog_search', ['action' => request()->url(), 'resultCount' => $total ?? null, 'inputId' => 'blogSearch'])

            <div class="row">
                <div class="col-12 mt-12">
                    <div id="listsContainer" class="" data-body=".js-lists-body" data-view-data-path="/blog">
                        <div class="js-lists-body row">
                            @include('design_1.web.blog.components.cards.grids.index',['posts' => $posts, 'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-36"])
                        </div>

                        <!-- Pagination -->
                        <div id="pagination" class="js-ajax-pagination" data-container-id="listsContainer" data-container-items=".js-lists-body">
                            {!! $pagination !!}
                        </div>
                    </div>
                </div>

            </div>
        </div>

        {{-- Top Authors --}}
        <div class="container mt-104">
            @include('design_1.web.blog.lists.includes.top_authors')
        </div>

    </main>

@endsection

@push('scripts_bottom')
    <script src="/assets/default/vendors/swiper/swiper-bundle.min.js"></script>
    <script src="{{ getDesign1ScriptPath("swiper_slider") }}"></script>
    <script src="{{ getDesign1ScriptPath("get_view_data") }}"></script>
@endpush
