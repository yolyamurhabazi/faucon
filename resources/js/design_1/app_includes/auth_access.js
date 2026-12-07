(() => {
    'use strict';

    const root = document.querySelector('[data-auth-modal-root]');
    const supportedModes = ['login', 'register', 'verification', 'forgot', 'reset'];
    let lastTrigger = null;
    const resendTimers = new WeakMap();

    const getCsrfToken = () => document.querySelector('meta[name="csrf-token"]')?.content || '';

    const safeReturnUrl = (candidate) => {
        if (!candidate) return '/';

        try {
            const url = new URL(candidate, window.location.origin);
            if (url.origin !== window.location.origin || ['/login', '/register', '/verification', '/forget-password', '/reset-password'].includes(url.pathname)) {
                return '/';
            }
            return `${url.pathname}${url.search}${url.hash}` || '/';
        } catch (error) {
            return '/';
        }
    };

    const setReturnUrl = (candidate) => {
        if (!root) return;
        const destination = safeReturnUrl(candidate || root.dataset.returnUrl || '/');
        root.dataset.returnUrl = destination;
        root.querySelectorAll('[data-auth-return]').forEach((input) => {
            input.value = destination;
        });
    };

    const initializeSelects = (scope = document) => {
        if (!window.jQuery || !jQuery.fn.select2) {
            return;
        }

        jQuery(scope).find('.country-code-select2, select.select2').each(function () {
            const $select = jQuery(this);
            if ($select.hasClass('select2-hidden-accessible')) {
                return;
            }

            const $parent = $select.closest('[data-auth-modal-dialog], .auth-access-card__form, form');
            $select.select2({
                width: '100%',
                dropdownCssClass: $select.hasClass('country-code-select2') ? 'country-code-select2-dropdown' : '',
                dropdownParent: $parent.length ? $parent : jQuery(document.body),
                minimumResultsForSearch: $select.hasClass('country-code-select2') ? 0 : 8,
            });
        });
    };

    const setMode = (mode, focus = true) => {
        if (!root || !supportedModes.includes(mode)) {
            return;
        }

        root.dataset.mode = mode;
        root.querySelectorAll('[data-auth-panel]').forEach((panel) => {
            const active = panel.dataset.authPanel === mode;
            panel.toggleAttribute('inert', !active);
            panel.setAttribute('aria-hidden', active ? 'false' : 'true');
            if (active) {
                panel.scrollTop = 0;
            }
        });

        initializeSelects(root.querySelector(`[data-auth-panel="${mode}"]`));

        if (focus) {
            window.setTimeout(() => {
                const panel = root.querySelector(`[data-auth-panel="${mode}"]`);
                (panel?.querySelector('[data-auth-initial-focus]') || panel?.querySelector('[data-auth-panel-title]') || panel?.querySelector('input:not([type="hidden"])'))?.focus();
            }, window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 260);
        }
    };

    const openModal = (mode, trigger = null) => {
        if (!root) {
            return false;
        }

        lastTrigger = trigger || document.activeElement;
        let requestedReturn = root.dataset.returnUrl || '/';
        if (trigger?.href) {
            try {
                requestedReturn = new URL(trigger.href, window.location.href).searchParams.get('redirect') || requestedReturn;
            } catch (error) {
                requestedReturn = root.dataset.returnUrl || '/';
            }
        }
        setReturnUrl(requestedReturn);
        setMode(mode, false);
        root.classList.add('is-open');
        root.setAttribute('aria-hidden', 'false');
        document.body.classList.add('auth-access-modal-open');

        window.requestAnimationFrame(() => setMode(mode, true));
        return true;
    };

    const closeModal = () => {
        if (!root?.classList.contains('is-open')) {
            return;
        }

        root.classList.remove('is-open');
        root.setAttribute('aria-hidden', 'true');
        document.body.classList.remove('auth-access-modal-open');
        const url = new URL(window.location.href);
        if (url.searchParams.has('auth')) {
            url.searchParams.delete('auth');
            url.searchParams.delete('redirect');
            window.history.replaceState(window.history.state, '', `${url.pathname}${url.search}${url.hash}`);
        }
        window.setTimeout(() => lastTrigger?.focus?.(), 0);
    };

    const clearFormErrors = (form) => {
        form.querySelectorAll('.is-invalid').forEach((field) => field.classList.remove('is-invalid'));
        form.querySelectorAll('[data-auth-error]').forEach((error) => error.remove());
        const status = form.querySelector('[data-auth-form-status]');
        if (status) {
            status.textContent = '';
            status.classList.remove('is-success');
        }
    };

    const displayFormErrors = (form, errors = {}, message = '') => {
        let firstInvalid = null;

        Object.entries(errors).forEach(([name, messages]) => {
            const escapedName = window.CSS?.escape ? CSS.escape(name) : name.replace(/"/g, '\\"');
            const field = name === 'code'
                ? form.querySelector('[name^="code["]')
                : form.querySelector(`[name="${escapedName}"], [name="${escapedName}[]"]`);
            if (!field) {
                return;
            }

            if (name === 'code') {
                form.querySelectorAll('[name^="code["]').forEach((input) => input.classList.add('is-invalid'));
            } else {
                field.classList.add('is-invalid');
            }
            const error = document.createElement('div');
            error.className = 'invalid-feedback d-block';
            error.dataset.authError = 'true';
            error.textContent = Array.isArray(messages) ? messages[0] : String(messages);
            (field.closest('.auth-verification-fieldset') || field.closest('.form-group') || field.parentElement)?.appendChild(error);
            firstInvalid ||= field;
        });

        const status = form.querySelector('[data-auth-form-status]');
        if (status && message && !firstInvalid) {
            status.textContent = message;
        }

        firstInvalid?.focus();
    };

    const formatDuration = (seconds) => {
        const safe = Math.max(0, Number.parseInt(seconds || 0, 10));
        const minutes = Math.floor(safe / 60).toString().padStart(2, '0');
        const remainder = (safe % 60).toString().padStart(2, '0');
        return `${minutes}:${remainder}`;
    };

    const startResendTimer = (area, requestedSeconds = null) => {
        if (!area) return;

        const existing = resendTimers.get(area);
        if (existing) window.clearInterval(existing);

        let remaining = Math.max(0, Number.parseInt(requestedSeconds ?? area.dataset.resendAfter ?? 0, 10));
        let expires = Math.max(0, Number.parseInt(area.dataset.expiresAfter || 0, 10));
        const button = area.querySelector('[data-verification-resend]');
        const countdown = area.querySelector('[data-verification-countdown]');

        const render = () => {
            if (button) button.disabled = remaining > 0;
            if (countdown) {
                if (expires === 0 && Number.parseInt(area.dataset.expiresAfter || 0, 10) > 0) {
                    countdown.textContent = area.dataset.expiredLabel || '';
                } else if (remaining > 0) {
                    countdown.textContent = `${area.dataset.countdownLabel || ''} ${formatDuration(remaining)}`.trim();
                } else {
                    countdown.textContent = '';
                }
            }
        };

        render();
        if (remaining <= 0 && expires <= 0) return;

        const timer = window.setInterval(() => {
            remaining = Math.max(0, remaining - 1);
            expires = Math.max(0, expires - 1);
            render();
            if (remaining <= 0 && expires <= 0) {
                window.clearInterval(timer);
                resendTimers.delete(area);
            }
        }, 1000);
        resendTimers.set(area, timer);
    };

    const resetVerificationFields = (scope) => {
        const inputs = [...scope.querySelectorAll('.auth-verification-code-field')];
        inputs.forEach((input) => {
            input.value = '';
            input.classList.remove('is-filled', 'is-invalid');
        });
        scope.querySelectorAll('[data-auth-error]').forEach((error) => error.remove());
        inputs[0]?.focus();
    };

    const configureVerification = (data = {}) => {
        if (!root || data.auth_mode !== 'verification') return false;

        const panel = root.querySelector('[data-auth-panel="verification"]');
        const form = panel?.querySelector('[data-verification-form]');
        if (!panel || !form) return false;

        form.querySelector('[data-verification-username]').value = data.username || '';
        form.querySelector('[data-verification-value]').value = data.usernameValue || '';
        const destination = panel.querySelector('[data-verification-destination]');
        if (destination) destination.textContent = data.maskedDestination || '';

        const area = panel.querySelector('[data-verification-resend-area]');
        if (area) {
            area.dataset.resendAfter = String(data.resendAfter || 0);
            area.dataset.expiresAfter = String(data.expiresAfter || 0);
            startResendTimer(area);
        }

        root.querySelector('[data-auth-panel="register"] form')?.reset();
        root.dataset.pendingVerification = 'true';
        resetVerificationFields(panel);
        setMode('verification');
        return true;
    };

    const configureForgotRequest = (data = {}, message = '') => {
        if (!root || data.auth_mode !== 'forgot') return false;

        const panel = root.querySelector('[data-auth-panel="forgot"]');
        const form = panel?.querySelector('[data-password-forgot-form]');
        const status = form?.querySelector('[data-auth-form-status]');
        if (!panel || !form || !status) return false;

        status.textContent = message || root.dataset.resetSentLabel || '';
        status.classList.add('is-success');
        status.setAttribute('tabindex', '-1');
        status.focus();
        setMode('forgot', false);

        return true;
    };

    const submitAuthForm = async (form) => {
        const submit = form.querySelector('[type="submit"]');
        const originalLabel = submit?.querySelector('span')?.textContent || submit?.textContent || '';
        const processingLabel = root?.dataset.processingLabel || 'Please wait…';

        clearFormErrors(form);
        form.setAttribute('aria-busy', 'true');
        if (submit) {
            submit.disabled = true;
            submit.classList.add('loadingbar');
            const label = submit.querySelector('span');
            if (label) label.textContent = processingLabel;
        }

        try {
            const response = await fetch(form.action, {
                method: (form.method || 'POST').toUpperCase(),
                body: new FormData(form),
                credentials: 'same-origin',
                headers: {
                    'Accept': 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-Auth-Modal': form.dataset.authSurface === 'modal' ? '1' : '0',
                    'X-CSRF-TOKEN': getCsrfToken(),
                },
            });

            const contentType = response.headers.get('content-type') || '';
            const payload = contentType.includes('application/json') ? await response.json() : {};

            if (!response.ok) {
                displayFormErrors(form, payload.errors || {}, payload.message || root?.dataset.errorLabel || 'Request failed');
                return;
            }

            if (form.dataset.authSurface === 'modal' && configureVerification(payload?.data || {})) {
                return;
            }

            if (form.dataset.authSurface === 'modal' && configureForgotRequest(payload?.data || {}, payload?.message || '')) {
                return;
            }

            const redirectUrl = payload?.data?.redirect_url || payload?.redirect_url || (response.redirected ? response.url : null);
            if (redirectUrl) {
                window.location.assign(redirectUrl);
                return;
            }

            window.location.assign('/panel');
        } catch (error) {
            displayFormErrors(form, {}, error.message || root?.dataset.errorLabel || 'Request failed');
        } finally {
            form.removeAttribute('aria-busy');
            if (submit) {
                submit.disabled = false;
                submit.classList.remove('loadingbar');
                const label = submit.querySelector('span');
                if (label) label.textContent = originalLabel;
            }
        }
    };

    document.addEventListener('click', (event) => {
        const switcher = event.target.closest('[data-auth-switch]');
        if (switcher && root) {
            event.preventDefault();
            setMode(switcher.dataset.authSwitch);
            return;
        }

        if (event.target.closest('[data-auth-modal-close]')) {
            event.preventDefault();
            closeModal();
            return;
        }

        const link = event.target.closest('a[href]');
        if (!link || !root || link.hasAttribute('data-auth-external') || link.target === '_blank' || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
            return;
        }

        let url;
        try {
            url = new URL(link.href, window.location.href);
        } catch (error) {
            return;
        }

        const modeByPath = {
            '/login': 'login',
            '/register': 'register',
            '/forget-password': 'forgot',
        };

        if (url.origin !== window.location.origin || !modeByPath[url.pathname]) {
            return;
        }

        event.preventDefault();
        const requestedMode = modeByPath[url.pathname];
        openModal(root.dataset.pendingVerification === 'true' ? 'verification' : requestedMode, link);
    });

    document.addEventListener('submit', (event) => {
        const form = event.target.closest('form[data-auth-form]');
        if (!form) {
            return;
        }

        event.preventDefault();
        if (form.getAttribute('aria-busy') === 'true') {
            return;
        }
        submitAuthForm(form);
    });

    document.addEventListener('input', (event) => {
        const input = event.target.closest('.auth-verification-code-field');
        if (!input) return;

        const fields = [...input.closest('[data-verification-code]').querySelectorAll('.auth-verification-code-field')];
        const index = fields.indexOf(input);
        const digits = input.value.replace(/\D/g, '');
        input.value = digits.slice(-1);
        input.classList.toggle('is-filled', input.value !== '');
        input.classList.remove('is-invalid');

        if (input.value && fields[index + 1]) fields[index + 1].focus();
    });

    document.addEventListener('paste', (event) => {
        const input = event.target.closest('.auth-verification-code-field');
        if (!input) return;

        const digits = (event.clipboardData?.getData('text') || '').replace(/\D/g, '').slice(0, 5);
        if (!digits) return;

        event.preventDefault();
        const fields = [...input.closest('[data-verification-code]').querySelectorAll('.auth-verification-code-field')];
        digits.split('').forEach((digit, index) => {
            if (fields[index]) {
                fields[index].value = digit;
                fields[index].classList.add('is-filled');
                fields[index].classList.remove('is-invalid');
            }
        });
        fields[Math.min(digits.length, fields.length) - 1]?.focus();
    });

    document.addEventListener('keydown', (event) => {
        const input = event.target.closest('.auth-verification-code-field');
        if (!input) return;

        const fields = [...input.closest('[data-verification-code]').querySelectorAll('.auth-verification-code-field')];
        const index = fields.indexOf(input);
        if (event.key === 'Backspace' && !input.value && fields[index - 1]) {
            event.preventDefault();
            fields[index - 1].value = '';
            fields[index - 1].classList.remove('is-filled');
            fields[index - 1].focus();
        } else if (event.key === 'ArrowLeft' && fields[index - 1]) {
            event.preventDefault();
            fields[index - 1].focus();
        } else if (event.key === 'ArrowRight' && fields[index + 1]) {
            event.preventDefault();
            fields[index + 1].focus();
        }
    });

    document.addEventListener('click', async (event) => {
        const button = event.target.closest('[data-verification-resend]');
        if (!button) return;

        event.preventDefault();
        if (button.disabled) return;

        const area = button.closest('[data-verification-resend-area]');
        const panel = button.closest('[data-auth-panel], [data-auth-panel-content="verification"]');
        const form = panel?.querySelector('[data-verification-form]');
        const originalLabel = button.querySelector('span')?.textContent || '';
        button.disabled = true;
        button.classList.add('loadingbar');

        try {
            const response = await fetch('/verification/resend', {
                method: 'POST',
                credentials: 'same-origin',
                headers: {
                    'Accept': 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-CSRF-TOKEN': getCsrfToken(),
                },
            });
            const payload = await response.json();
            const retryAfter = payload?.meta?.retry_after || payload?.data?.resendAfter || 0;

            if (!response.ok) {
                if (retryAfter > 0) startResendTimer(area, retryAfter);
                throw new Error(payload.message || area?.dataset.resendError || 'Request failed');
            }

            if (area) {
                area.dataset.expiresAfter = String(payload?.data?.expiresAfter || area.dataset.expiresAfter || 0);
                startResendTimer(area, retryAfter);
            }
            if (form) {
                resetVerificationFields(panel);
                const status = form.querySelector('[data-auth-form-status]');
                if (status) {
                    status.textContent = payload.message || '';
                    status.classList.add('is-success');
                }
            }
        } catch (error) {
            if (form) displayFormErrors(form, {}, error.message || area?.dataset.resendError || 'Request failed');
        } finally {
            button.classList.remove('loadingbar');
            const label = button.querySelector('span');
            if (label) label.textContent = originalLabel;
            if (!resendTimers.has(area)) button.disabled = false;
        }
    });

    document.addEventListener('change', async (event) => {
        const typeInput = event.target.closest('[data-auth-panel-content="login"] input[name="type"], [data-auth-panel-content="forgot"] input[name="type"]');
        if (typeInput) {
            const form = typeInput.closest('form');
            form.querySelector('.js-email-fields')?.classList.toggle('d-none', typeInput.value !== 'email');
            form.querySelector('.js-mobile-fields')?.classList.toggle('d-none', typeInput.value !== 'mobile');
            initializeSelects(form);
            return;
        }

        const accountType = event.target.closest('[data-auth-panel-content="register"] input[name="account_type"]');
        if (!accountType) {
            return;
        }

        const form = accountType.closest('form');
        const target = form.querySelector('.js-form-fields-card');
        if (!target) {
            return;
        }

        try {
            const body = new URLSearchParams({type: accountType.value});
            const response = await fetch('/register/form-fields', {
                method: 'POST',
                body,
                credentials: 'same-origin',
                headers: {
                    'Accept': 'application/json',
                    'X-Requested-With': 'XMLHttpRequest',
                    'X-CSRF-TOKEN': getCsrfToken(),
                    'Content-Type': 'application/x-www-form-urlencoded;charset=UTF-8',
                },
            });
            const result = await response.json();
            if (response.ok) {
                target.innerHTML = result.html || '';
                window.formsDatetimepicker?.();
            }
        } catch (error) {
            // The base registration fields remain usable if optional fields fail to load.
        }
    });

    document.addEventListener('click', (event) => {
        const visibility = event.target.closest('.auth-access-password .password-input-visibility');
        if (!visibility) {
            return;
        }

        event.preventDefault();
        const input = visibility.closest('.auth-access-password')?.querySelector('input');
        if (!input) {
            return;
        }

        const reveal = input.type === 'password';
        input.type = reveal ? 'text' : 'password';
        visibility.querySelector('.icons-eye')?.classList.toggle('d-none', reveal);
        visibility.querySelector('.icons-eye-slash')?.classList.toggle('d-none', !reveal);
    });

    document.addEventListener('keydown', (event) => {
        if (!root?.classList.contains('is-open')) {
            return;
        }

        if (event.key === 'Escape') {
            event.preventDefault();
            closeModal();
            return;
        }

        if (event.key !== 'Tab') {
            return;
        }

        const focusable = [...root.querySelectorAll('a[href], button:not([disabled]), input:not([disabled]):not([type="hidden"]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])')]
            .filter((element) => !element.closest('[inert]') && element.offsetParent !== null);
        if (!focusable.length) {
            return;
        }

        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        if (event.shiftKey && document.activeElement === first) {
            event.preventDefault();
            last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
            event.preventDefault();
            first.focus();
        }
    });

    initializeSelects(document);
    document.querySelectorAll('[data-verification-resend-area]').forEach((area) => startResendTimer(area));
    if (root) {
        const initialMode = supportedModes.includes(root.dataset.mode) ? root.dataset.mode : 'login';
        setReturnUrl(root.dataset.returnUrl || '/');
        setMode(initialMode, false);
        if (root.dataset.autoOpen === 'true') {
            openModal(initialMode);
        }
    }
})();
