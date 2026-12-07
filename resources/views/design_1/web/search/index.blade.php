@extends("design_1.web.layouts.app")

@push("styles_top")
    <link rel="stylesheet" href="{{ getDesign1StylePath("search") }}">
@endpush

@section("content")
    @php($searchHeroImage = getThemePageBackgroundSettings('search'))
    <main class="pb-80">
        <section class="search-hero {{ empty($searchHeroImage) ? 'search-hero--without-image' : '' }} position-relative">
            @if(!empty($searchHeroImage))
                <img src="{{ $searchHeroImage }}" class="img-cover" alt="{{ trans('public.search') }}"/>
            @endif
            <div class="search-hero__mask"></div>

            <div class="container position-relative d-flex-center flex-column z-index-3">
                <h1 class="font-24 font-weight-bold text-white">{{ trans('update.search_results') }}</h1>

                @if(!empty(request()->get('search')))
                    <div class="mt-8 font-12 text-white opacity-75">{{ trans('update.n_results_found_for_search', ['count' => $resultCount, 'search' => request()->get('search')]) }}</div>
                @endif

                <div class="row justify-content-center w-100">
                    <div class="col-12 col-lg-6">
                        <div class="search-form-box bg-white p-12 mt-20 rounded-16 w-100">
                            <form action="/search" method="get">
                                <div class="form-group d-flex align-items-center mb-0">
                                    <input type="text" name="search" class="form-control border-0 p-12" value="{{ request()->get('search','') }}" placeholder="{{ trans('home.slider_search_placeholder') }}"/>
                                    <button type="submit" class="btn btn-primary btn-lg">{{ trans('public.search') }}</button>
                                </div>
                            </form>
                        </div>
                    </div>
                </div>

                <div class="d-flex-center gap-16 mt-24 w-100">
                    @if(!empty($webinars) and $webinars->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionWebinars">{{ trans('update.courses') }} ({{ count($webinars) }})</div>
                    @endif

                    @if(!empty($bundles) and $bundles->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionBundles">{{ trans('update.bundles') }} ({{ count($bundles) }})</div>
                    @endif

                    @if(!empty($products) and $products->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionProducts">{{ trans('update.products') }} ({{ count($products) }})</div>
                    @endif

                    @if(!empty($upcomingCourses) and $upcomingCourses->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionUpcomingCourses">{{ trans('update.upcoming_courses') }} ({{ count($upcomingCourses) }})</div>
                    @endif

                    @if(!empty($posts) and $posts->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionPosts">{{ trans('update.posts') }} ({{ count($posts) }})</div>
                    @endif

                    @if(!empty($jobs) and $jobs->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionJobs">{{ trans('update.jobs') }} ({{ count($jobs) }})</div>
                    @endif

                    @if(!empty($publications) and $publications->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionResearch">{{ trans('research.nav_title') }} ({{ count($publications) }})</div>
                    @endif

                    @if(!empty($socialPosts) and $socialPosts->isNotEmpty())
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionSocialPosts">{{ trans('social.publications') }} ({{ count($socialPosts) }})</div>
                    @endif

                    @if(!empty($instructors) and !empty($organizations) and (count($instructors) + count($organizations)) > 0)
                        <div class="js-content-anchor search-hero__content-anchor p-10 rounded-8 cursor-pointer font-12 text-white" data-anchor-id="sectionUsers">{{ trans('panel.users') }} ({{ (count($instructors) + count($organizations)) }})</div>
                    @endif

                </div>

            </div>

        </section>

        {{-- Courses Section --}}
        @if(!empty($webinars) and $webinars->isNotEmpty())
            <section id="sectionWebinars" class="container mt-48">
                <h3 class="font-24 font-weight-bold">{{ trans('update.courses') }}</h3>

                <div class="row">
                    @include('design_1.web.courses.components.cards.grids.index',['courses' => $webinars, 'gridCardClassName' => "col-12 col-md-6 col-lg-3 mt-16"])
                </div>
            </section>
        @endif

        {{-- Bundles Section --}}
        @if(!empty($bundles) and $bundles->isNotEmpty())
            <section id="sectionBundles" class="container mt-48">
                <h3 class="font-24 font-weight-bold">{{ trans('update.bundles') }}</h3>

                <div class="row">
                    @include('design_1.web.bundles.components.cards.grids.index',['bundles' => $bundles, 'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-16"])
                </div>
            </section>
        @endif

        {{-- Products Section --}}
        @if(!empty($products) and $products->isNotEmpty())
            <section id="sectionProducts" class="container mt-48">
                <h3 class="font-24 font-weight-bold">{{ trans('update.store_products') }}</h3>

                <div class="row">
                    @include('design_1.web.products.components.cards.grids.index',['products' => $products, 'gridCardClassName' => "col-12 col-md-6 col-lg-4 mt-16"])
                </div>
            </section>
        @endif

        {{-- Upcoming Courses Section --}}
        @if(!empty($upcomingCourses) and $upcomingCourses->isNotEmpty())
            <section id="sectionUpcomingCourses" class="container mt-48">
                <h3 class="font-24 font-weight-bold">{{ trans('update.upcoming_courses') }}</h3>

                <div class="row">
                    @include('design_1.web.upcoming_courses.components.cards.grids.index',['upcomingCourses' => $upcomingCourses, 'gridCardClassName' => "col-12 col-md-6 col-lg-3 mt-16"])
                </div>
            </section>
        @endif

        {{-- Blog Posts Section --}}
        @if(!empty($posts) and $posts->isNotEmpty())
            <section id="sectionPosts" class="container mt-48">
                <h3 class="font-24 font-weight-bold">{{ trans('update.blog_posts') }}</h3>

                <div class="row">
                    @include('design_1.web.blog.components.cards.grids.index',['posts' => $posts, 'gridCardClassName' => "col-12 col-md-6 col-lg-3 mt-16"])
                </div>
            </section>
        @endif

        {{-- Jobs Section --}}
        @if(!empty($jobs) and $jobs->isNotEmpty())
            <section id="sectionJobs" class="container mt-48">
                <h3 class="font-24 font-weight-bold">{{ trans('update.jobs') }}</h3>

                <div class="row">
                    @include('design_1.web.jobs.components.cards.grids.index',['jobs' => $jobs, 'gridCardClassName' => "col-12 col-md-6 col-lg-3 mt-16"])
                </div>
            </section>
        @endif

        @if(!empty($publications) and $publications->isNotEmpty())
            <section id="sectionResearch" class="container mt-48">
                <div class="d-flex align-items-center justify-content-between"><h3 class="font-24 font-weight-bold">{{ trans('research.publications') }}</h3><a href="/research?search={{ urlencode(request('search')) }}" class="font-13 text-primary">{{ trans('public.view_all') }}</a></div>
                <div class="row">@include('design_1.web.research.cards', ['records' => $publications])</div>
            </section>
        @endif

        @if(!empty($socialPosts) and $socialPosts->isNotEmpty())
            <section id="sectionSocialPosts" class="container mt-48">
                <div class="d-flex align-items-center justify-content-between">
                    <h3 class="font-24 font-weight-bold">{{ trans('social.publications') }}</h3>
                    <a href="/?tab=latest" class="font-13 text-primary">{{ trans('public.view_all') }}</a>
                </div>
                <div class="mx-auto mt-16" style="max-width: 760px">
                    @foreach($socialPosts as $post)
                        @include('design_1.web.network.partials.post', ['post' => $post])
                    @endforeach
                </div>
            </section>
        @endif

        {{-- Users Section --}}
        @if((!empty($instructors) and count($instructors)) or (!empty($organizations) and count($organizations)))
            <section id="sectionUsers" class="container">

                @if(!empty($organizations) and count($organizations))
                    <div class="mt-48">
                        <h3 class="font-24 font-weight-bold">{{ trans('home.organizations') }}</h3>

                        <div class="row">
                            @foreach($organizations as $organ)
                                @include('design_1.web.search.includes.user_card',['userCard' => $organ])
                            @endforeach
                        </div>
                    </div>
                @endif

                @if(!empty($instructors) and count($instructors))
                    <div class="mt-48">
                        <h3 class="font-24 font-weight-bold">{{ trans('home.instructors') }}</h3>

                        <div class="row">
                            @foreach($instructors as $instructor)
                                @include('design_1.web.search.includes.user_card',['userCard' => $instructor])
                            @endforeach
                        </div>
                    </div>
                @endif

            </section>
        @endif
    </main>
@endsection

@push('scripts_bottom')

    <script src="{{ getDesign1ScriptPath("search") }}"></script>
@endpush
