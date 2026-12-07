<div class="auth-access-socials">
    <a href="/google" data-auth-external data-no-shell class="auth-access-provider">
        <img src="/assets/default/img/auth/google.svg" alt="" width="20" height="20">
        <span>{{ trans('auth_access.continue_with_google') }}</span>
    </a>

    <a href="/github" data-auth-external data-no-shell class="auth-access-provider">
        <img src="/assets/vendors/fontawesome/svgs/brands/github.svg" alt="" width="20" height="20">
        <span>{{ trans('auth_access.continue_with_github') }}</span>
    </a>

    @if(!empty(getFeaturesSettings('show_facebook_login_button')))
        <a href="/facebook/redirect" data-auth-external data-no-shell class="auth-access-provider">
            <img src="/assets/default/img/auth/facebook.svg" alt="" width="20" height="20">
            <span>{{ trans('auth_access.continue_with_facebook') }}</span>
        </a>
    @endif
</div>

<div class="auth-access-divider"><span>{{ trans('auth_access.or_use_account') }}</span></div>
