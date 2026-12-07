@php
    $authSurface = $authSurface ?? 'page';
    $idPrefix = $idPrefix ?? $authSurface;
    $username = $username ?? '';
    $usernameValue = $usernameValue ?? '';
    $maskedDestination = $maskedDestination ?? '';
    $resendAfter = (int) ($resendAfter ?? 0);
    $expiresAfter = (int) ($expiresAfter ?? 0);
    $authRedirect = $authRedirect ?? ($authModalRedirect ?? '/');
@endphp

<div class="auth-access-form-shell auth-verification" data-auth-panel-content="verification">
    <nav class="auth-verification-steps" aria-label="{{ trans('auth_access.registration_progress') }}">
        <span class="is-complete"><i>1</i>{{ trans('auth_access.step_account') }}</span>
        <span class="is-complete"><i>2</i>{{ trans('auth_access.step_details') }}</span>
        <span class="is-current" aria-current="step"><i>3</i>{{ trans('auth_access.step_verification') }}</span>
    </nav>

    <div class="auth-verification-hero">
        <span class="auth-verification-hero__icon" aria-hidden="true">
            <x-iconsax-lin-shield-tick width="32px" height="32px"/>
        </span>
        <div class="auth-access-form-heading">
            <span class="auth-access-form-eyebrow">{{ trans('auth_access.secure_access') }}</span>
            <h1 tabindex="-1" data-auth-panel-title>{{ trans('auth_access.verification_title') }}</h1>
            <p data-verification-hint>{{ trans('auth_access.verification_subtitle') }}</p>
        </div>
    </div>

    <div class="auth-verification-destination" aria-live="polite">
        <x-iconsax-lin-direct-send width="21px" height="21px"/>
        <div>
            <small>{{ trans('auth_access.code_sent_to') }}</small>
            <strong data-verification-destination>{{ $maskedDestination }}</strong>
        </div>
    </div>

    <form method="post" action="/verification" class="auth-access-form auth-verification-form"
          data-auth-form data-verification-form data-auth-surface="{{ $authSurface }}">
        @csrf
        <input type="hidden" name="username" value="{{ $username }}" data-verification-username>
        <input type="hidden" name="usernameValue" value="{{ $usernameValue }}" data-verification-value>
        <input type="hidden" name="redirect" value="{{ $authRedirect }}" data-auth-return>

        <fieldset class="auth-verification-fieldset">
            <legend>{{ trans('update.verification_code') }}</legend>
            <p>{{ trans('auth_access.enter_five_digit_code') }}</p>
            <div class="auth-verification-code" data-verification-code role="group" aria-label="{{ trans('auth.email_verification_code_label') }}">
                @foreach(range(0, 4) as $index)
                    <input id="{{ $idPrefix }}-verification-code-{{ $index }}"
                           type="text"
                           name="code[{{ $index }}]"
                           class="auth-verification-code-field {{ isset($errors) && $errors->has('code') ? 'is-invalid' : '' }}"
                           inputmode="numeric"
                           pattern="[0-9]*"
                           maxlength="1"
                           autocomplete="{{ $index === 0 ? 'one-time-code' : 'off' }}"
                           @if($index === 0) data-auth-initial-focus @endif
                           aria-label="{{ trans('auth_access.code_digit', ['position' => $index + 1]) }}">
                @endforeach
            </div>
        </fieldset>

        <div class="auth-access-form-status" data-auth-form-status role="status" aria-live="polite">{{ isset($errors) && $errors->has('code') ? $errors->first('code') : '' }}</div>
        <button type="submit" class="btn btn-primary btn-lg btn-block auth-access-submit">
            <x-iconsax-lin-shield-tick width="20px" height="20px"/>
            <span>{{ trans('update.verify') }}</span>
        </button>
    </form>

    <form method="post" action="/verification/resend" class="auth-verification-resend" data-verification-resend-area
         data-resend-after="{{ $resendAfter }}"
         data-expires-after="{{ $expiresAfter }}"
         data-countdown-label="{{ trans('auth_access.resend_in') }}"
         data-expired-label="{{ trans('auth_access.code_expired') }}"
         data-resend-error="{{ trans('auth_access.resend_failed') }}">
        @csrf
        <span>{{ trans('update.haven’t_received_the_code') }}</span>
        <button type="submit" class="btn-transparent" data-verification-resend>
            <x-iconsax-lin-refresh-2 width="17px" height="17px"/>
            <span>{{ trans('auth.resend_code') }}</span>
        </button>
        <small data-verification-countdown aria-live="polite"></small>
    </form>

    <div class="auth-access-switch">
        <a href="/login" data-auth-switch="login">
            {{ trans('auth_access.back_to_login') }}
        </a>
    </div>
</div>
