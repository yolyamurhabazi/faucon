@if(!empty($themeHeaderData['contents']))
    <div class="d-none d-lg-block">
        <div id="themeHeaderVacuum"></div>
        <div class="theme-header-2">
            {{-- Top Nav --}}
            @if(!empty($themeHeaderData['contents']['top_navbar']))
                @include('design_1.web.theme.headers.header_2.top_nav', ['themeHeaderTopNavData' => $themeHeaderData['contents']['top_navbar']])
            @endif

            {{-- Main --}}
            @include('design_1.web.theme.headers.header_2.main')
        </div>
    </div>
    <div class="d-lg-none">
        @include('design_1.web.theme.headers.mobile.index', ['responsiveHeaderFallback' => true])
    </div>
@endif
