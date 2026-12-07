@php
    $errors = $errors ?? new \Illuminate\Support\ViewErrorBag();
    $authSurface = $authSurface ?? 'page';
    $idPrefix = $idPrefix ?? $authSurface;
    $registerMethod = getGeneralSettings('register_method') ?? 'mobile';
    $allowMobileRecovery = !empty(getFeaturesSettings('show_other_register_method')) || $registerMethod === 'mobile';
    $selectedRecoveryType = old('type', 'email');
@endphp

<div class="auth-access-form-shell" data-auth-panel-content="forgot">
    <div class="auth-verification-hero auth-recovery-hero">
        <span class="auth-verification-hero__icon" aria-hidden="true">
            <x-iconsax-lin-key width="30px" height="30px"/>
        </span>
        <div class="auth-access-form-heading">
            <span class="auth-access-form-eyebrow">{{ trans('auth_access.secure_access') }}</span>
            <h1 tabindex="-1" data-auth-panel-title>{{ trans('auth_access.forgot_title') }}</h1>
            <p>{{ trans('auth_access.forgot_subtitle') }}</p>
        </div>
    </div>

    <div class="auth-recovery-notice">
        <x-iconsax-lin-shield-tick width="20px" height="20px"/>
        <span>{{ trans('auth_access.forgot_security_notice') }}</span>
    </div>

    <form method="post" action="/forget-password" class="auth-access-form js-auth-page-form"
          data-auth-form data-password-forgot-form data-auth-surface="{{ $authSurface }}">
        @csrf

        @if($allowMobileRecovery)
            <div class="auth-access-methods" role="radiogroup" aria-label="{{ trans('auth_access.recovery_method') }}">
                <div class="auth-register-method-item">
                    <input type="radio" name="type" value="email" id="{{ $idPrefix }}-forgot-email-type" {{ $selectedRecoveryType !== 'mobile' ? 'checked' : '' }}>
                    <label for="{{ $idPrefix }}-forgot-email-type">{{ trans('auth_access.professional_email') }}</label>
                </div>
                <div class="auth-register-method-item">
                    <input type="radio" name="type" value="mobile" id="{{ $idPrefix }}-forgot-mobile-type" {{ $selectedRecoveryType === 'mobile' ? 'checked' : '' }}>
                    <label for="{{ $idPrefix }}-forgot-mobile-type">{{ trans('public.mobile') }}</label>
                </div>
            </div>
        @else
            <input type="hidden" name="type" value="email">
        @endif

        <div class="js-email-fields form-group {{ $selectedRecoveryType === 'mobile' ? 'd-none' : '' }}">
            <label class="form-group-label" for="{{ $idPrefix }}-forgot-email">{{ trans('auth_access.professional_email') }}</label>
            <input id="{{ $idPrefix }}-forgot-email" name="email" type="email" value="{{ old('email') }}"
                   class="form-control @error('email') is-invalid @enderror" autocomplete="email" inputmode="email"
                   @if($selectedRecoveryType !== 'mobile') data-auth-initial-focus @endif>
            @error('email')<div class="invalid-feedback">{{ $message }}</div>@enderror
        </div>

        @if($allowMobileRecovery)
            <div class="js-mobile-fields {{ $selectedRecoveryType === 'mobile' ? '' : 'd-none' }}">
                <div class="form-group">
                    <label class="form-group-label" for="{{ $idPrefix }}-forgot-mobile">{{ trans('public.phone') }}</label>
                    <div class="auth-access-phone">
                        <select name="country_code" class="form-control country-code-select2" data-dropdown-parent="[data-auth-modal-dialog]">
                            @foreach(getCountriesMobileCode() as $country => $code)
                                <option value="{{ $code }}" @selected($code == old('country_code'))>{{ $country }}</option>
                            @endforeach
                        </select>
                        <input id="{{ $idPrefix }}-forgot-mobile" type="tel" name="mobile" value="{{ old('mobile') }}"
                               class="form-control @error('mobile') is-invalid @enderror" autocomplete="tel">
                    </div>
                    @error('mobile')<div class="invalid-feedback d-block">{{ $message }}</div>@enderror
                </div>
            </div>
        @endif

        @if(!empty(getGeneralSecuritySettings('captcha_for_forgot_pass')))
            <div class="mt-20">@include('design_1.web.includes.captcha_input')</div>
        @endif

        <div class="auth-access-form-status" data-auth-form-status role="status" aria-live="polite"></div>
        <button type="submit" class="btn btn-primary btn-lg btn-block auth-access-submit">
            <x-iconsax-lin-sms width="20px" height="20px"/>
            <span>{{ trans('auth_access.send_reset_link') }}</span>
        </button>
    </form>

    <div class="auth-access-switch">
        <a href="/login" data-auth-switch="login">{{ trans('auth_access.back_to_login') }}</a>
        <span aria-hidden="true">·</span>
        <a href="/register" data-auth-switch="register">{{ trans('auth_access.switch_to_register') }}</a>
    </div>
</div>
