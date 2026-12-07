@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="{{ getDesign1StylePath("organizations_lists") }}">
@endpush

@php
    $pageOverlayImage = getThemePageBackgroundSettings('organizations_header_overlay_image');
@endphp

@section("content")
    <main class="pb-56">
        {{-- Header --}}
        <div class="container">
            {{-- Header --}}
            @include('design_1.web.organizations.includes.header')

            {{-- Top organizations --}}
            @include('design_1.web.organizations.includes.top_organizations')
        </div>

        <div class="container mt-24">
            @include('design_1.web.discovery.partials.catalog_search', ['action' => '/organizations', 'resultCount' => $total ?? null, 'inputId' => 'organizationsSearch'])

            <div class="row">
                <div class="col-12 mt-12">
                    <div id="listsContainer" class="" data-body=".js-lists-body" data-view-data-path="/organizations">

                        <div class="js-lists-body d-grid grid-columns-auto grid-lg-columns-3 gap-24 mt-28">
                            @include('design_1.web.organizations.components.cards.grids.index', ['organizations' => $users, 'gridCardClassName' => ""])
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
