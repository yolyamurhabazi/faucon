@php
    $errors = $errors ?? new \Illuminate\Support\ViewErrorBag();
    $authSurface = $authSurface ?? 'page';
    $idPrefix = $idPrefix ?? $authSurface;
    $passwordReset = $passwordReset ?? [];
    $resetEmail = $passwordReset['email'] ?? request()->get('email', '');
    $resetToken = $passwordReset['token'] ?? ($token ?? '');
@endphp

<div class="auth-access-form-shell" data-auth-panel-content="reset">
    <div class="auth-verification-hero auth-recovery-hero">
        <span class="auth-verification-hero__icon" aria-hidden="true">
            <x-iconsax-lin-lock width="30px" height="30px"/>
        </span>
        <div class="auth-access-form-heading">
            <span class="auth-access-form-eyebrow">{{ trans('auth_access.secure_access') }}</span>
            <h1 tabindex="-1" data-auth-panel-title>{{ trans('auth_access.reset_title') }}</h1>
            <p>{{ trans('auth_access.reset_subtitle') }}</p>
        </div>
    </div>

    <form method="post" action="/reset-password" class="auth-access-form js-auth-page-form"
          data-auth-form data-password-reset-form data-auth-surface="{{ $authSurface }}">
        @csrf
        <input type="hidden" name="rs_token" value="{{ $resetToken }}">

        <div class="form-group">
            <label class="form-group-label" for="{{ $idPrefix }}-reset-email">{{ trans('auth_access.professional_email') }}</label>
            <input id="{{ $idPrefix }}-reset-email" name="email" type="email" value="{{ old('email', $resetEmail) }}"
                   class="form-control @error('email') is-invalid @enderror" autocomplete="email" readonly>
            @error('email')<div class="invalid-feedback">{{ $message }}</div>@enderror
        </div>

        <div class="form-group auth-access-password">
            <label class="form-group-label" for="{{ $idPrefix }}-reset-password">{{ trans('auth.new_password') }}</label>
            <input id="{{ $idPrefix }}-reset-password" type="password" name="password"
                   class="form-control @error('password') is-invalid @enderror" autocomplete="new-password" data-auth-initial-focus>
            <button type="button" class="password-input-visibility" aria-label="{{ trans('auth_access.show_or_hide_password') }}">
                <x-iconsax-lin-eye-slash class="icons-eye-slash text-gray-400 d-none" width="22px" height="22px"/>
                <x-iconsax-lin-eye class="icons-eye text-gray-400" width="22px" height="22px"/>
            </button>
            @error('password')<div class="invalid-feedback">{{ $message }}</div>@enderror
        </div>

        <div class="form-group auth-access-password">
            <label class="form-group-label" for="{{ $idPrefix }}-reset-password-confirmation">{{ trans('auth.retype_new_password') }}</label>
            <input id="{{ $idPrefix }}-reset-password-confirmation" type="password" name="password_confirmation"
                   class="form-control @error('password_confirmation') is-invalid @enderror" autocomplete="new-password">
            <button type="button" class="password-input-visibility" aria-label="{{ trans('auth_access.show_or_hide_password') }}">
                <x-iconsax-lin-eye-slash class="icons-eye-slash text-gray-400 d-none" width="22px" height="22px"/>
                <x-iconsax-lin-eye class="icons-eye text-gray-400" width="22px" height="22px"/>
            </button>
            @error('password_confirmation')<div class="invalid-feedback">{{ $message }}</div>@enderror
        </div>

        @if(!empty(getGeneralSecuritySettings('captcha_for_forgot_pass')))
            <div class="mt-20">@include('design_1.web.includes.captcha_input')</div>
        @endif

        <div class="auth-access-form-status" data-auth-form-status role="status" aria-live="polite"></div>
        <button type="submit" class="btn btn-primary btn-lg btn-block auth-access-submit">
            <x-iconsax-lin-shield-tick width="20px" height="20px"/>
            <span>{{ trans('auth.reset_password') }}</span>
        </button>
    </form>

    <div class="auth-access-switch">
        <a href="/login" data-auth-switch="login">{{ trans('auth_access.back_to_login') }}</a>
    </div>
</div>
