@php
    $errors = $errors ?? new \Illuminate\Support\ViewErrorBag();
    $authSurface = $authSurface ?? 'page';
    $idPrefix = $idPrefix ?? $authSurface;
    $registerMethod = getGeneralSettings('register_method') ?? 'mobile';
    $showOtherRegisterMethod = getFeaturesSettings('show_other_register_method') ?? false;
    $showCertificateAdditionalInRegister = getFeaturesSettings('show_certificate_additional_in_register') ?? false;
    $selectRolesDuringRegistration = getFeaturesSettings('select_the_role_during_registration') ?? null;
    $modalRegistration = $authModalRegistration ?? [];
    $referralSettings = $referralSettings ?? ($modalRegistration['referralSettings'] ?? getReferralSettings());
    $referralCode = $referralCode ?? ($modalRegistration['referralCode'] ?? null);
    $formFields = $formFields ?? ($modalRegistration['formFields'] ?? '');
    $authRedirect = $authRedirect ?? ($authModalRedirect ?? '/');
@endphp

<div class="auth-access-form-shell" data-auth-panel-content="register">
    <div class="auth-access-form-heading">
        <span class="auth-access-form-eyebrow">{{ trans('auth_access.secure_access') }}</span>
        <h1 tabindex="-1" data-auth-panel-title>{{ trans('auth_access.register_title') }}</h1>
        <p>{{ trans('auth_access.register_subtitle') }}</p>
    </div>

    @include('design_1.web.auth.theme_1.partials.social_providers')

    <form method="post" action="/register" class="auth-access-form js-auth-page-form" data-auth-form data-auth-surface="{{ $authSurface }}">
        @csrf
        <input type="hidden" name="redirect" value="{{ $authRedirect }}" data-auth-return>

        @if(!empty($selectRolesDuringRegistration) && count($selectRolesDuringRegistration))
            <div class="form-group">
                <label class="form-group-label">{{ trans('update.select_a_role') }}</label>
                <div class="auth-access-methods auth-access-methods--roles">
                    <div class="auth-register-method-item">
                        <input type="radio" name="account_type" value="user" id="{{ $idPrefix }}-role-user" {{ empty(old('account_type')) || old('account_type') === 'user' ? 'checked' : '' }}>
                        <label for="{{ $idPrefix }}-role-user">{{ trans('update.role_user') }}</label>
                    </div>
                    @foreach($selectRolesDuringRegistration as $selectRole)
                        <div class="auth-register-method-item">
                            <input type="radio" name="account_type" value="{{ $selectRole }}" id="{{ $idPrefix }}-role-{{ $selectRole }}" {{ old('account_type') === $selectRole ? 'checked' : '' }}>
                            <label for="{{ $idPrefix }}-role-{{ $selectRole }}">{{ trans("update.role_{$selectRole}") }}</label>
                        </div>
                    @endforeach
                </div>
            </div>
        @else
            <input type="hidden" name="account_type" value="user">
        @endif

        <div class="auth-access-register-grid">
            @if($registerMethod === 'email' || $showOtherRegisterMethod)
                <div class="form-group">
                    <label class="form-group-label" for="{{ $idPrefix }}-register-email">
                        {{ trans('auth_access.professional_email') }}
                        @if($registerMethod !== 'email') <span>({{ trans('public.optional') }})</span> @endif
                    </label>
                    <input id="{{ $idPrefix }}-register-email" name="email" type="email" value="{{ old('email') }}" class="form-control @error('email') is-invalid @enderror" autocomplete="email">
                    @error('email')<div class="invalid-feedback">{{ $message }}</div>@enderror
                </div>
            @endif

            @if($registerMethod === 'mobile' || $showOtherRegisterMethod)
                <div class="form-group">
                    <label class="form-group-label" for="{{ $idPrefix }}-register-mobile">
                        {{ trans('public.phone') }}
                        @if($registerMethod !== 'mobile') <span>({{ trans('public.optional') }})</span> @endif
                    </label>
                    <div class="auth-access-phone">
                        <select name="country_code" class="form-control country-code-select2" data-dropdown-parent=".js-auth-page-form">
                            @foreach(getCountriesMobileCode() as $country => $code)
                                <option value="{{ $code }}" @selected($code == old('country_code'))>{{ $country }}</option>
                            @endforeach
                        </select>
                        <input id="{{ $idPrefix }}-register-mobile" type="tel" name="mobile" value="{{ old('mobile') }}" class="form-control @error('mobile') is-invalid @enderror" autocomplete="tel">
                    </div>
                    @error('mobile')<div class="invalid-feedback d-block">{{ $message }}</div>@enderror
                </div>
            @endif
        </div>

        <div class="form-group">
            <label class="form-group-label" for="{{ $idPrefix }}-register-name">{{ trans('auth.full_name') }}</label>
            <input id="{{ $idPrefix }}-register-name" name="full_name" type="text" value="{{ old('full_name') }}" class="form-control @error('full_name') is-invalid @enderror" autocomplete="name">
            @error('full_name')<div class="invalid-feedback">{{ $message }}</div>@enderror
        </div>

        <div class="auth-access-register-grid">
            <div class="form-group auth-access-password">
                <label class="form-group-label" for="{{ $idPrefix }}-register-password">{{ trans('auth.password') }}</label>
                <input id="{{ $idPrefix }}-register-password" name="password" type="password" class="form-control @error('password') is-invalid @enderror" autocomplete="new-password">
                <button type="button" class="password-input-visibility" aria-label="{{ trans('auth.password') }}">
                    <x-iconsax-lin-eye-slash class="icons-eye-slash text-gray-400 d-none" width="22px" height="22px"/>
                    <x-iconsax-lin-eye class="icons-eye text-gray-400" width="22px" height="22px"/>
                </button>
                @error('password')<div class="invalid-feedback">{{ $message }}</div>@enderror
            </div>

            <div class="form-group auth-access-password">
                <label class="form-group-label" for="{{ $idPrefix }}-register-password-confirmation">{{ trans('auth.retype_password') }}</label>
                <input id="{{ $idPrefix }}-register-password-confirmation" name="password_confirmation" type="password" class="form-control @error('password_confirmation') is-invalid @enderror" autocomplete="new-password">
                <button type="button" class="password-input-visibility" aria-label="{{ trans('auth.retype_password') }}">
                    <x-iconsax-lin-eye-slash class="icons-eye-slash text-gray-400 d-none" width="22px" height="22px"/>
                    <x-iconsax-lin-eye class="icons-eye text-gray-400" width="22px" height="22px"/>
                </button>
                @error('password_confirmation')<div class="invalid-feedback">{{ $message }}</div>@enderror
            </div>
        </div>

        @if($showCertificateAdditionalInRegister)
            <div class="form-group">
                <label class="form-group-label" for="{{ $idPrefix }}-certificate-additional">{{ trans('update.certificate_additional') }}</label>
                <input id="{{ $idPrefix }}-certificate-additional" type="text" name="certificate_additional" value="{{ old('certificate_additional') }}" class="form-control @error('certificate_additional') is-invalid @enderror">
                @error('certificate_additional')<div class="invalid-feedback">{{ $message }}</div>@enderror
            </div>
        @endif

        @if(getFeaturesSettings('timezone_in_register'))
            <div class="form-group">
                <label class="form-group-label" for="{{ $idPrefix }}-timezone">{{ trans('update.timezone') }}</label>
                <select id="{{ $idPrefix }}-timezone" name="timezone" class="form-control select2" data-allow-clear="false" data-dropdown-parent=".js-auth-page-form">
                    @foreach(getListOfTimezones() as $timezone)
                        <option value="{{ $timezone }}" @selected((getGeneralSettings('default_time_zone') ?? null) === $timezone)>{{ $timezone }}</option>
                    @endforeach
                </select>
                @error('timezone')<div class="invalid-feedback">{{ $message }}</div>@enderror
            </div>
        @endif

        @if(!empty($referralSettings) && !empty($referralSettings['status']))
            <div class="form-group">
                <label class="form-group-label" for="{{ $idPrefix }}-referral">{{ trans('financial.referral_code') }}</label>
                <input id="{{ $idPrefix }}-referral" name="referral_code" type="text" value="{{ $referralCode ?: old('referral_code') }}" class="form-control @error('referral_code') is-invalid @enderror" autocomplete="off">
                @error('referral_code')<div class="invalid-feedback">{{ $message }}</div>@enderror
            </div>
        @endif

        <div class="js-form-fields-card">
            @if(!empty($formFields)){!! $formFields !!}@endif
        </div>

        @if(!empty(getGeneralSecuritySettings('captcha_for_register')))
            <div class="mt-20">@include('design_1.web.includes.captcha_input')</div>
        @endif

        <div class="custom-control custom-checkbox auth-access-terms">
            <input type="checkbox" name="term" value="1" id="{{ $idPrefix }}-terms" class="custom-control-input" {{ old('term') == '1' ? 'checked' : '' }}>
            <label class="custom-control__label cursor-pointer" for="{{ $idPrefix }}-terms">
                {{ trans('auth.i_agree_with') }}
                <a href="/pages/terms" target="_blank" data-no-shell>{{ trans('auth.terms_and_rules') }}</a>
            </label>
            @error('term')<div class="invalid-feedback d-block">{{ $message }}</div>@enderror
        </div>

        <div class="auth-access-form-status" data-auth-form-status aria-live="polite"></div>
        <button type="submit" class="btn btn-primary btn-lg btn-block auth-access-submit">
            <x-iconsax-lin-user-add width="20px" height="20px"/>
            <span>{{ trans('auth.signup') }}</span>
        </button>
    </form>

    <div class="auth-access-switch">
        <span>{{ trans('auth.already_have_an_account') }}</span>
        <a href="/login" data-auth-switch="login">{{ trans('auth_access.switch_to_login') }}</a>
    </div>
</div>
