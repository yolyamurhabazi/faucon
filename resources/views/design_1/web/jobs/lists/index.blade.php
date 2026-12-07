@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="{{ getDesign1StylePath("jobs_lists") }}">
@endpush

@section("content")
    <main class="pb-120">
        {{-- Hero --}}
        @include("design_1.web.jobs.lists.includes.hero")

        <div class="container mt-40">
            @include('design_1.web.discovery.partials.catalog_search', ['action' => $pageBasePath, 'value' => request('search'), 'placeholder' => trans('update.what_job_are_you_looking_for?'), 'resultCount' => $total, 'inputId' => 'jobCatalogSearch'])
            <div class="row">
                <div class="col-12 mt-4">
                    <div id="listsContainer" class="" data-body=".js-lists-body" data-view-data-path="{{ $pageBasePath }}">
                        <div class="js-lists-body row">
                            @include('design_1.web.jobs.components.cards.grids.index',['jobs' => $jobs, 'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-24"])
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

