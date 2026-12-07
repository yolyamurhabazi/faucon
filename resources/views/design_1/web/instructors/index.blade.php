@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="{{ getDesign1StylePath("instructors_lists") }}">
@endpush

@php
    $pageOverlayImage = getThemePageBackgroundSettings('instructors_header_overlay_image');
@endphp

@section("content")
    <main class="pb-104">
        {{-- Header --}}
        <div class="container">
            {{-- Header --}}
            @include('design_1.web.instructors.includes.header')

            {{-- Top Instructors --}}
            @include('design_1.web.instructors.includes.top_instructors')
        </div>

        <div class="container mt-24">
            @include('design_1.web.discovery.partials.catalog_search', ['action' => '/instructors', 'resultCount' => $total ?? null, 'inputId' => 'instructorsSearch'])

            <div class="row">
                <div class="col-12 mt-12">
                    <div id="listsContainer" class="" data-body=".js-lists-body" data-view-data-path="/instructors">

                        <div class="js-lists-body d-grid grid-columns-auto grid-lg-columns-2 gap-24 mt-28">
                            @include('design_1.web.instructors.components.cards.grids.index', ['instructors' => $users, 'gridCardClassName' => ""])
                        </div>

                        <!-- Pagination -->
                        <div id="pagination" class="js-ajax-pagination" data-container-id="listsContainer" data-container-items=".js-lists-body">
                            {!! $pagination !!}
                        </div>
                    </div>
                </div>

            </div>
        </div>

    </main>
@endsection

@push('scripts_bottom')
    <script src="{{ getDesign1ScriptPath("get_view_data") }}"></script>
@endpush
