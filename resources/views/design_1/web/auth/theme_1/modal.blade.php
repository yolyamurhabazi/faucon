@php
    $authModalInitialMode = in_array($authModalInitialMode ?? 'login', ['login', 'register', 'verification', 'forgot', 'reset'], true)
        ? ($authModalInitialMode ?? 'login')
        : 'login';
    $authModalAutoOpen = !empty($authModalAutoOpen);
    $authModalVerification = $authModalVerification ?? [];
    $authModalPasswordReset = $authModalPasswordReset ?? [];
    $authModalRedirect = $authModalRedirect ?? '/';
@endphp

<div class="auth-access-modal {{ $authModalAutoOpen ? 'is-open' : '' }}"
     data-auth-modal-root
     data-mode="{{ $authModalInitialMode }}"
     data-auto-open="{{ $authModalAutoOpen ? 'true' : 'false' }}"
     data-pending-verification="{{ !empty($authModalVerification) ? 'true' : 'false' }}"
     data-return-url="{{ $authModalRedirect }}"
     data-processing-label="{{ trans('auth_access.processing') }}"
     data-error-label="{{ trans('update.something_went_wrong') }}"
     aria-hidden="{{ $authModalAutoOpen ? 'false' : 'true' }}">
    <div class="auth-access-modal__backdrop" data-auth-modal-close aria-hidden="true"></div>

    <div class="auth-access-modal__dialog" data-auth-modal-dialog role="dialog" aria-modal="true" aria-label="{{ trans('auth_access.modal_label') }}">
        <button type="button" class="auth-access-modal__close" data-auth-modal-close aria-label="{{ trans('auth_access.close') }}">
            <x-iconsax-lin-close-circle width="24px" height="24px"/>
        </button>

        <div class="auth-access-card">
            @include('design_1.web.auth.theme_1.partials.brand_panel')

            <div class="auth-access-card__form auth-access-card__form--sliding">
                <div class="auth-access-forms-viewport">
                    <div class="auth-access-forms-track" data-auth-forms-track>
                        <section class="auth-access-form-panel" data-auth-panel="login" aria-hidden="{{ $authModalInitialMode === 'login' ? 'false' : 'true' }}" @if($authModalInitialMode !== 'login') inert @endif>
                            @include('design_1.web.auth.theme_1.partials.login_form', [
                                'authSurface' => 'modal',
                                'idPrefix' => 'modal',
                            ])
                        </section>

                        <section class="auth-access-form-panel" data-auth-panel="register" aria-hidden="{{ $authModalInitialMode === 'register' ? 'false' : 'true' }}" @if($authModalInitialMode !== 'register') inert @endif>
                            @include('design_1.web.auth.theme_1.partials.register_form', [
                                'authSurface' => 'modal',
                                'idPrefix' => 'modal',
                            ])
                        </section>

                        <section class="auth-access-form-panel" data-auth-panel="verification" aria-hidden="{{ $authModalInitialMode === 'verification' ? 'false' : 'true' }}" @if($authModalInitialMode !== 'verification') inert @endif>
                            @include('design_1.web.auth.theme_1.partials.verification_form', array_merge($authModalVerification, [
                                'authSurface' => 'modal',
                                'idPrefix' => 'modal',
                                'authRedirect' => $authModalRedirect,
                            ]))
                        </section>

                        <section class="auth-access-form-panel" data-auth-panel="forgot" aria-hidden="{{ $authModalInitialMode === 'forgot' ? 'false' : 'true' }}" @if($authModalInitialMode !== 'forgot') inert @endif>
                            @include('design_1.web.auth.theme_1.partials.forgot_password_form', [
                                'authSurface' => 'modal',
                                'idPrefix' => 'modal',
                            ])
                        </section>

                        <section class="auth-access-form-panel" data-auth-panel="reset" aria-hidden="{{ $authModalInitialMode === 'reset' ? 'false' : 'true' }}" @if($authModalInitialMode !== 'reset') inert @endif>
                            @include('design_1.web.auth.theme_1.partials.reset_password_form', [
                                'authSurface' => 'modal',
                                'idPrefix' => 'modal',
                                'passwordReset' => $authModalPasswordReset,
                            ])
                        </section>
                    </div>
                </div>
            </div>
        </div>
    </div>
</div>
