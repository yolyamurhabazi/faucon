@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="{{ getDesign1StylePath("courses_lists") }}">
@endpush

@section("content")
    <main class="pb-120">

        @php
            $pageOverlayImage = getThemePageBackgroundSettings('reward_courses_overlay_image');
        @endphp


        {{-- Header --}}
        <div class="container">
            <div class="courses-lists-header catalog-header-without-hero position-relative">
                <div class="courses-lists-header__mask"></div>
                <div class="position-relative d-flex align-items-start bg-white rounded-32 z-index-2">
                    <div class="d-flex flex-column p-32">
                        <div class="d-flex-center size-64 rounded-12 bg-success-30">
                            <x-iconsax-bul-cpu-charge class="icons text-success" width="32px" height="32px"/>
                        </div>

                        <div class="d-flex align-items-center mt-16 text-gray-500">
                            <a href="/" class="text-gray-500">{{ getPlatformName() }}</a>
                            <x-iconsax-lin-arrow-right-1 class="mx-4" width="16px" height="16px"/>
                            <span class="">{{ trans('update.courses') }}</span>
                        </div>

                        <h1 class="font-24 font-weight-bold mt-12">{{ $pageTitle }}</h1>
                        <div class="font-12 text-gray-500 mt-8">All things about programming, development, web and mobile apps and other stuff</div>
                    </div>

                    @if(!empty($pageOverlayImage))
                        <div class="courses-lists-header__overlay-img">
                            <img src="{{ $pageOverlayImage }}" alt="{{ $pageTitle }}" class="img-cover">
                        </div>
                    @endif
                </div>
            </div>
        </div>


        <div class="container mt-24">
            @include('design_1.web.discovery.partials.catalog_search', ['action' => $pageBasePath, 'resultCount' => $total ?? null, 'inputId' => 'rewardCoursesSearch'])

            <div class="row">
                <div class="col-12 mt-4">
                    <div id="listsContainer" class="" data-body=".js-lists-body" data-view-data-path="{{ $pageBasePath }}">
                        <div class="js-lists-body row">
                            @include('design_1.web.courses.components.cards.grids.index',['courses' => $courses, 'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-24", 'showCoursePoints' => true])
                        </div>

                        {{-- Pagination --}}
                        <div id="pagination" class="js-ajax-pagination" data-container-id="listsContainer" data-container-items=".js-lists-body">
                            {!! $pagination !!}
                        </div>
                    </div>


                    {{-- Seo Content --}}
                    @if(isset($category) and !empty($category->bottom_seo_title) and !empty($category->bottom_seo_content))
                        <section class="bg-gray-100 p-16 rounded-24 border-gray-200 mt-48">
                            <h3 class="font-14">{{ $category->bottom_seo_title }}</h3>
                            <div class="mt-12 text-gray-500">{!! nl2br($category->bottom_seo_content) !!}</div>
                        </section>
                    @endif
                </div>
            </div>
        </div>
    </main>
@endsection


@push('scripts_bottom')
    <script src="{{ getDesign1ScriptPath("get_view_data") }}"></script>
@endpush
