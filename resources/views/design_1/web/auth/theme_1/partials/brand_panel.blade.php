<aside class="auth-access-card__brand">
    <a href="/" class="auth-access-brand-logo" aria-label="{{ $generalSettings['site_name'] ?? 'LMS' }}">
        @if(!empty($generalSettings['logo']))
            <img src="{{ $generalSettings['logo'] }}" alt="{{ $generalSettings['site_name'] ?? 'LMS' }}">
        @else
            <strong>{{ $generalSettings['site_name'] ?? 'LMS' }}</strong>
        @endif
    </a>

    <div class="auth-access-brand-copy">
        <span><x-iconsax-lin-shield-tick width="18px" height="18px" /> {{ trans('auth_access.secure_access') }}</span>
        <h2>{{ trans('auth_access.welcome_title') }}</h2>
        <p>{{ trans('auth_access.welcome_text') }}</p>
    </div>

    <small>© {{ date('Y') }} {{ $generalSettings['site_name'] ?? 'LMS' }}</small>
</aside>
