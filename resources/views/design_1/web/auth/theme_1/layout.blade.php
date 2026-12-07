@php
    $appHeader = true;
    $appFooter = true;
    $dontShowCookieSecurity = true;
@endphp
@extends('design_1.web.layouts.app')

@section('content')
    <main class="auth-access-page">
        <div class="auth-access-card auth-access-card--page">
            @include('design_1.web.auth.theme_1.partials.brand_panel')

            <section class="auth-access-card__form" aria-label="{{ $pageTitle ?? trans('auth_access.modal_label') }}">
                @yield('page_content')
            </section>
        </div>

        <small class="auth-access-page__copyright">
            © {{ date('Y') }} {{ $generalSettings['site_name'] ?? 'LMS' }} · {{ trans('auth_access.all_rights_reserved') }}
        </small>
    </main>
@endsection
