(function () {
    'use strict';

    const token = document.querySelector('meta[name="csrf-token"]')?.content || '';
    const pendingForms = new WeakSet();
    const pendingReads = new Map();
    const expandableSelector = '[data-expandable-text]';
    let resizeTimer = null;

    const translations = () => Object.assign({
        confirm: window.deleteAlertConfirm || 'Confirm',
        cancel: window.deleteAlertCancel || 'Cancel',
        confirmationTitle: window.deleteAlertTitle || 'Are you sure?',
        failed: window.requestFailedLang || window.somethingWentWrongLang || 'Request failed',
        forbidden: window.forbiddenRequestToastMsgLang || 'This action is not allowed.',
        tooMany: 'Too many attempts. Please try again later.',
        copied: 'Link copied.',
        copyFailed: 'The link could not be copied.',
    }, window.uiActionTranslations || {});

    const toast = (type, message) => {
        if (message && window.showToast) window.showToast(type, '', message);
    };

    const copyText = async value => {
        if (navigator.clipboard?.writeText) return navigator.clipboard.writeText(value);
        const input = document.createElement('textarea');
        input.value = value;
        input.setAttribute('readonly', '');
        Object.assign(input.style, {position: 'fixed', opacity: '0', pointerEvents: 'none'});
        document.body.appendChild(input);
        input.select();
        const copied = document.execCommand('copy');
        input.remove();
        if (!copied) throw new Error(translations().copyFailed);
    };

    window.ajaxRequest = async function (url, options = {}) {
        const requestKey = options.requestKey;
        let requestController = null;
        const fetchOptions = Object.assign({}, options);
        delete fetchOptions.requestKey;

        if (requestKey) {
            pendingReads.get(requestKey)?.abort();
            requestController = new AbortController();
            pendingReads.set(requestKey, requestController);
            fetchOptions.signal = requestController.signal;
        }

        const headers = Object.assign({
            'Accept': 'application/json',
            'X-Requested-With': 'XMLHttpRequest',
            'X-CSRF-TOKEN': token,
        }, fetchOptions.headers || {});

        try {
            const response = await fetch(url, Object.assign({credentials: 'same-origin', headers}, fetchOptions));
            const payload = await response.json().catch(() => ({}));
            if (!response.ok) {
                const messages = translations();
                const fallback = response.status === 403 ? messages.forbidden : (response.status === 429 ? messages.tooMany : messages.failed);
                const error = new Error(payload.message || fallback);
                error.status = response.status;
                error.payload = payload;
                throw error;
            }
            return payload;
        } finally {
            if (requestKey && pendingReads.get(requestKey) === requestController) pendingReads.delete(requestKey);
        }
    };

    window.ajaxConfirmAction = async function (element) {
        const message = element?.dataset.ajaxConfirm || element?.dataset.confirmMessage;
        if (!message) return true;
        const labels = translations();
        if (window.Swal) {
            const result = await window.Swal.fire({
                title: element.dataset.confirmTitle || labels.confirmationTitle,
                text: message,
                icon: element.dataset.confirmIcon || 'warning',
                showCancelButton: true,
                confirmButtonText: element.dataset.confirmButton || labels.confirm,
                cancelButtonText: element.dataset.cancelButton || labels.cancel,
                reverseButtons: true,
            });
            return result.isConfirmed;
        }
        return window.confirm(message);
    };

    const responseFragment = result => result?.html?.fragment ?? (typeof result?.html === 'string' ? result.html : '');
    const selectorTarget = (form, attribute) => {
        const selector = form.dataset[attribute];
        return selector ? document.querySelector(selector) : null;
    };

    const updateActiveState = (element, active, activeClass = 'active') => {
        if (!element) return;
        element.classList.toggle(activeClass, active);
        element.classList.toggle('is-active', active);
        element.setAttribute('aria-pressed', active ? 'true' : 'false');
    };

    const applyResponse = (form, result) => {
        const fragment = responseFragment(result);
        const appendTarget = selectorTarget(form, 'ajaxAppend');
        const prependTarget = selectorTarget(form, 'ajaxPrepend');
        const replaceTarget = selectorTarget(form, 'ajaxReplace');

        if (fragment && appendTarget) appendTarget.insertAdjacentHTML('beforeend', fragment);
        if (fragment && prependTarget) prependTarget.insertAdjacentHTML('afterbegin', fragment);
        if (fragment && replaceTarget) replaceTarget.innerHTML = fragment;

        const changedTarget = appendTarget || prependTarget || replaceTarget;
        if (fragment && changedTarget) window.initializeActionUi?.(changedTarget);

        const emptySelector = form.dataset.ajaxEmptyTarget;
        if (fragment && emptySelector) document.querySelector(emptySelector)?.remove();

        const countSelector = form.dataset.ajaxCount;
        if (countSelector) {
            const key = form.dataset.ajaxCountKey || 'count';
            const value = result?.data?.[key] ?? result?.meta?.counts?.[key];
            if (value !== undefined) document.querySelectorAll(countSelector).forEach(element => { element.textContent = value; });
        }

        const toggleSelector = form.dataset.ajaxToggleTarget;
        if (toggleSelector && result?.data?.active !== undefined) {
            const activeClass = form.dataset.ajaxToggleClass || 'active';
            document.querySelectorAll(toggleSelector).forEach(element => updateActiveState(element, Boolean(result.data.active), activeClass));
        }

        if (form.hasAttribute('data-ajax-reset')) form.reset();
        if (form.hasAttribute('data-ajax-remove')) form.remove();
        if (form.hasAttribute('data-ajax-close')) form.closest('details')?.removeAttribute('open');

        const scrollTarget = selectorTarget(form, 'ajaxScrollTarget');
        if (scrollTarget) scrollTarget.scrollTop = scrollTarget.scrollHeight;

        if (form.hasAttribute('data-ajax-redirect') && result?.data?.redirect_url) location.href = result.data.redirect_url;
    };

    const clearValidation = form => {
        form.querySelectorAll('.is-invalid').forEach(element => element.classList.remove('is-invalid'));
        form.querySelectorAll('.invalid-feedback[data-ajax-feedback]').forEach(element => element.remove());
    };

    const showValidation = (form, error) => {
        Object.entries(error.payload?.errors || {}).forEach(([name, messages]) => {
            const input = form.querySelector(`[name="${CSS.escape(name)}"], [name="${CSS.escape(name)}[]"]`);
            if (!input) return;
            input.classList.add('is-invalid');
            let feedback = input.closest('.form-group')?.querySelector('.invalid-feedback');
            if (!feedback) {
                feedback = document.createElement('div');
                feedback.className = 'invalid-feedback d-block';
                feedback.dataset.ajaxFeedback = 'true';
                input.insertAdjacentElement('afterend', feedback);
            }
            feedback.textContent = messages[0];
        });
    };

    document.addEventListener('submit', async event => {
        const form = event.target.closest('form[data-ajax]:not([data-social-ajax])');
        if (!form) return;
        event.preventDefault();
        if (pendingForms.has(form) || !(await window.ajaxConfirmAction(form))) return;

        pendingForms.add(form);
        const button = form.querySelector('[type="submit"]');
        const toggleSelector = form.dataset.ajaxToggleTarget;
        const optimisticTargets = toggleSelector ? [...document.querySelectorAll(toggleSelector)] : [];
        const optimisticSnapshot = optimisticTargets.map(element => ({element, className: element.className, pressed: element.getAttribute('aria-pressed')}));
        if (form.hasAttribute('data-ajax-optimistic')) optimisticTargets.forEach(element => updateActiveState(element, !element.classList.contains('is-active'), form.dataset.ajaxToggleClass || 'active'));

        button?.classList.add('loadingbar');
        form.setAttribute('aria-busy', 'true');
        if (button) button.disabled = true;
        clearValidation(form);

        try {
            const method = (form.querySelector('[name="_method"]')?.value || form.method || 'POST').toUpperCase();
            let url = form.action;
            let body;
            if (method === 'GET') {
                const search = new URLSearchParams(new FormData(form));
                url += `${url.includes('?') ? '&' : '?'}${search.toString()}`;
            } else {
                body = new FormData(form);
            }
            const result = await window.ajaxRequest(url, {
                method: method === 'GET' ? 'GET' : 'POST',
                body,
                requestKey: method === 'GET' ? (form.dataset.ajaxRequestKey || `form:${form.action}`) : undefined,
                headers: {'Idempotency-Key': window.crypto?.randomUUID?.() || `${Date.now()}-${Math.random()}`},
            });
            applyResponse(form, result);
            form.dispatchEvent(new CustomEvent('ajax:success', {bubbles: true, detail: result}));
            if (result.message) toast('success', result.message);
        } catch (error) {
            if (error.name === 'AbortError') return;
            if (error.status === 401) {
                location.href = `/login?redirect=${encodeURIComponent(location.pathname + location.search)}`;
                return;
            }
            optimisticSnapshot.forEach(({element, className, pressed}) => {
                element.className = className;
                if (pressed === null) element.removeAttribute('aria-pressed'); else element.setAttribute('aria-pressed', pressed);
            });
            showValidation(form, error);
            form.dispatchEvent(new CustomEvent('ajax:error', {bubbles: true, detail: error}));
            toast('error', error.message);
        } finally {
            pendingForms.delete(form);
            button?.classList.remove('loadingbar');
            form.removeAttribute('aria-busy');
            if (button) button.disabled = false;
        }
    });

    const measureExpandable = wrapper => {
        if (!wrapper?.isConnected || wrapper.classList.contains('is-static')) return;
        const content = wrapper.querySelector('.ui-expandable-text__content');
        const button = wrapper.querySelector('.js-expandable-text-toggle');
        if (!content || !button) return;

        wrapper.classList.remove('is-collapsible');
        const style = getComputedStyle(content);
        const lineHeight = parseFloat(style.lineHeight) || parseFloat(style.fontSize) * 1.5;
        const lines = parseInt(getComputedStyle(wrapper).getPropertyValue('--ui-expandable-lines'), 10) || 5;
        const overflows = content.scrollHeight > (lineHeight * lines) + 2;
        wrapper.classList.toggle('is-collapsible', overflows);
        button.classList.toggle('d-none', !overflows);
        if (!overflows) {
            wrapper.classList.remove('is-expanded');
            button.setAttribute('aria-expanded', 'false');
            button.textContent = button.dataset.moreLabel;
        }
    };

    window.initializeActionUi = function (scope = document) {
        const wrappers = [];
        if (scope.matches?.(expandableSelector)) wrappers.push(scope);
        scope.querySelectorAll?.(expandableSelector).forEach(wrapper => wrappers.push(wrapper));
        wrappers.forEach(measureExpandable);
    };

    document.addEventListener('click', event => {
        const shareButton = event.target.closest('[data-native-share]');
        if (shareButton) {
            event.preventDefault();
            if (shareButton.disabled || shareButton.getAttribute('aria-busy') === 'true') return;
            const url = shareButton.dataset.url || location.href;
            const title = shareButton.dataset.title || document.title;
            shareButton.setAttribute('aria-busy', 'true');
            shareButton.disabled = true;
            (async () => {
                if (navigator.share) await navigator.share({title, url});
                else {
                    await copyText(url);
                    toast('success', translations().copied);
                }
                if (shareButton.dataset.shareCountUrl) {
                    await window.ajaxRequest(shareButton.dataset.shareCountUrl, {
                        method: 'POST',
                        headers: {'Idempotency-Key': window.crypto?.randomUUID?.() || `${Date.now()}-${Math.random()}`},
                    });
                }
            })().catch(error => {
                if (error.name !== 'AbortError') toast('error', error.message || translations().copyFailed);
            }).finally(() => {
                shareButton.removeAttribute('aria-busy');
                shareButton.disabled = false;
            });
            return;
        }
        const button = event.target.closest('.js-expandable-text-toggle');
        if (!button) return;
        const wrapper = button.closest(expandableSelector);
        const expanded = !wrapper.classList.contains('is-expanded');
        wrapper.classList.toggle('is-expanded', expanded);
        button.setAttribute('aria-expanded', expanded ? 'true' : 'false');
        button.textContent = expanded ? button.dataset.lessLabel : button.dataset.moreLabel;
    });

    window.addEventListener('resize', () => {
        clearTimeout(resizeTimer);
        resizeTimer = setTimeout(() => window.initializeActionUi(document), 120);
    });

    if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', () => window.initializeActionUi(document));
    else window.initializeActionUi(document);
})();
