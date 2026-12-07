@php
    $errors = $errors ?? new \Illuminate\Support\ViewErrorBag();
    $authSurface = $authSurface ?? 'page';
    $idPrefix = $idPrefix ?? $authSurface;
    $registerMethod = getGeneralSettings('register_method') ?? 'mobile';
    $allowMobileLogin = !empty(getFeaturesSettings('show_other_register_method')) || $registerMethod === 'mobile';
    $selectedLoginType = old('type', 'email');
    $authRedirect = $authRedirect ?? ($authModalRedirect ?? '/');
@endphp

<div class="auth-access-form-shell" data-auth-panel-content="login">
    <div class="auth-access-form-heading">
        <span class="auth-access-form-eyebrow">{{ trans('auth_access.secure_access') }}</span>
        <h1 tabindex="-1" data-auth-panel-title>{{ trans('auth_access.login_title') }}</h1>
        <p>{{ trans('auth_access.login_subtitle') }}</p>
    </div>

    @include('design_1.web.auth.theme_1.partials.social_providers')

    <form method="post" action="/login" class="auth-access-form js-auth-page-form" data-auth-form data-auth-surface="{{ $authSurface }}">
        @csrf
        <input type="hidden" name="redirect" value="{{ $authRedirect }}" data-auth-return>

        @if($allowMobileLogin)
            <div class="auth-access-methods" role="radiogroup" aria-label="{{ trans('auth_access.or_use_account') }}">
                <div class="auth-register-method-item">
                    <input type="radio" name="type" value="email" id="{{ $idPrefix }}-login-email-type" {{ $selectedLoginType !== 'mobile' ? 'checked' : '' }}>
                    <label for="{{ $idPrefix }}-login-email-type">{{ trans('auth_access.professional_email') }}</label>
                </div>
                <div class="auth-register-method-item">
                    <input type="radio" name="type" value="mobile" id="{{ $idPrefix }}-login-mobile-type" {{ $selectedLoginType === 'mobile' ? 'checked' : '' }}>
                    <label for="{{ $idPrefix }}-login-mobile-type">{{ trans('public.mobile') }}</label>
                </div>
            </div>
        @else
            <input type="hidden" name="type" value="email">
        @endif

        <div class="js-email-fields form-group {{ $selectedLoginType === 'mobile' ? 'd-none' : '' }}">
            <label class="form-group-label" for="{{ $idPrefix }}-login-email">{{ trans('auth_access.professional_email') }}</label>
            <input id="{{ $idPrefix }}-login-email" name="email" type="email" value="{{ old('email') }}" class="form-control @error('email') is-invalid @enderror" autocomplete="email" inputmode="email">
            @error('email')<div class="invalid-feedback">{{ $message }}</div>@enderror
        </div>

        @if($allowMobileLogin)
            <div class="js-mobile-fields {{ $selectedLoginType === 'mobile' ? '' : 'd-none' }}">
                <div class="form-group">
                    <label class="form-group-label" for="{{ $idPrefix }}-login-mobile">{{ trans('public.phone') }}</label>
                    <div class="auth-access-phone">
                        <select name="country_code" class="form-control country-code-select2" data-dropdown-parent="[data-auth-modal-dialog]">
                            @foreach(getCountriesMobileCode() as $country => $code)
                                <option value="{{ $code }}" @selected($code == old('country_code'))>{{ $country }}</option>
                            @endforeach
                        </select>
                        <input id="{{ $idPrefix }}-login-mobile" type="tel" name="mobile" value="{{ old('mobile') }}" class="form-control @error('mobile') is-invalid @enderror" autocomplete="tel">
                    </div>
                    @error('mobile')<div class="invalid-feedback d-block">{{ $message }}</div>@enderror
                </div>
            </div>
        @endif

        <div class="form-group auth-access-password">
            <label class="form-group-label" for="{{ $idPrefix }}-login-password">{{ trans('auth.password') }}</label>
            <input id="{{ $idPrefix }}-login-password" type="password" name="password" class="form-control @error('password') is-invalid @enderror" autocomplete="current-password">
            <button type="button" class="password-input-visibility" aria-label="{{ trans('auth.password') }}">
                <x-iconsax-lin-eye-slash class="icons-eye-slash text-gray-400 d-none" width="22px" height="22px"/>
                <x-iconsax-lin-eye class="icons-eye text-gray-400" width="22px" height="22px"/>
            </button>
            @error('password')<div class="invalid-feedback">{{ $message }}</div>@enderror
        </div>

        @if(!empty(getGeneralSecuritySettings('captcha_for_login')))
            <div class="mt-20">@include('design_1.web.includes.captcha_input')</div>
        @endif

        <div class="auth-access-form-meta">
            <a href="/forget-password" data-no-shell data-auth-switch="forgot">{{ trans('auth.forget_your_password') }}</a>
        </div>

        <div class="auth-access-form-status" data-auth-form-status aria-live="polite"></div>
        <button type="submit" class="btn btn-primary btn-lg btn-block auth-access-submit">
            <x-iconsax-lin-login-1 width="20px" height="20px"/>
            <span>{{ trans('auth.login') }}</span>
        </button>
    </form>

    <div class="auth-access-switch">
        <span>{{ trans('auth.dont_have_account') }}</span>
        <a href="/register" data-auth-switch="register">{{ trans('auth_access.switch_to_register') }}</a>
    </div>
</div>
