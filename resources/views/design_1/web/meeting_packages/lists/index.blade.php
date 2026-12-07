@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="{{ getDesign1StylePath("meeting_packages_lists") }}">
@endpush

@section("content")
    <main class="pb-120">
        @php
            $pageOverlayImage = getThemePageBackgroundSettings('meeting_packages_lists_overlay_image');
        @endphp

        {{-- Header --}}
        <div class="container">
            <div class="meeting-packages-lists-header catalog-header-without-hero position-relative">
                <div class="meeting-packages-lists-header__mask"></div>
                <div class="position-relative d-flex align-items-start bg-white rounded-32 z-index-2">
                    <div class="d-flex flex-column p-32">
                        <div class="d-flex-center size-64 rounded-12 bg-primary-30">
                            <x-iconsax-bul-video-play class="icons text-primary" width="32px" height="32px"/>
                        </div>

                        <div class="d-flex align-items-center mt-16 text-gray-500">
                            <a href="/" class="text-gray-500">{{ getPlatformName() }}</a>
                            <x-iconsax-lin-arrow-right-1 class="mx-4" width="16px" height="16px"/>
                            <span class="">{{ trans('update.events') }}</span>
                        </div>

                        <h1 class="font-24 font-weight-bold mt-12">{{ trans('update.events') }}</h1>
                        <div class="font-12 text-gray-500 mt-8">{{ trans('update.all_meeting_packages_list_hint') }}</div>
                    </div>

                    @if(!empty($pageOverlayImage))
                        <div class="meeting-packages-lists-header__overlay-img">
                            <img src="{{ $pageOverlayImage }}" alt="{{ $pageTitle }}" class="img-cover">
                        </div>
                    @endif
                </div>
            </div>
        </div>


        <div class="container mt-24">
            @include('design_1.web.discovery.partials.catalog_search', ['action' => $pageBasePath, 'resultCount' => $total ?? null, 'inputId' => 'meetingPackagesSearch'])

            <div class="row">
                <div class="col-12 mt-4">
                    <div id="listsContainer" class="" data-body=".js-lists-body" data-view-data-path="{{ $pageBasePath }}">
                        <div class="js-lists-body row">
                            @include('design_1.web.meeting_packages.components.cards.grids.index',['meetingPackages' => $meetingPackages, 'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-24"])
                        </div>

                        {{-- Pagination --}}
                        <div id="pagination" class="js-ajax-pagination" data-container-id="listsContainer" data-container-items=".js-lists-body">
                            {!! $pagination !!}
                        </div>
                    </div>


                    {{-- Seo Content --}}
                </div>
            </div>
        </div>
    </main>
@endsection


@push('scripts_bottom')
    <script src="{{ getDesign1ScriptPath("get_view_data") }}"></script>
@endpush
