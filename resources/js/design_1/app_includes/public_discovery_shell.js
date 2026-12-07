(function () {
    'use strict';

    const root = document.querySelector('[data-public-discovery-shell]');
    if (!root || !window.fetch || !window.history) return;

    const center = root.querySelector('[data-public-shell-center]');
    const rightRail = root.querySelector('[data-public-shell-right]');
    const announcer = root.querySelector('[data-shell-announcer]');
    const shellLoader = root.querySelector('[data-shell-loader]');
    const drawer = root.querySelector('.public-discovery-drawer');
    const cache = new Map();
    const pendingRequests = new Map();
    const cacheLimit = 10;
    const rightRailPreferenceKey = 'lms.shell.rightRailCollapsed';
    let controller = null;
    let requestSequence = 0;
    let filterTimer = null;
    let contextualSearchTimer = null;
    let prefetchTimer = null;

    const eligible = [
        /^\/$/, /^\/search(?:\/|$)/, /^\/classes(?:\/|$)/, /^\/reward-courses(?:\/|$)/,
        /^\/course\/[^/]+\/?$/, /^\/(?:instructors|organizations)(?:\/|$)/, /^\/users\/[^/]+\/profile\/?$/,
        /^\/(?:blog|forums|jobs|research|ecosystem|startups|projects|freelancers|portfolios)(?:\/|$)/,
        /^\/network\/posts\/[^/]+\/?$/,
        /^\/portfolio\/[^/]+\/?$/, /^\/(?:products|reward-products|bundles|events|upcoming_courses|meeting-packages)(?:\/|$)/,
        /^\/(?:categories|tags)(?:\/|$)/
    ];
    const excluded = [
        /^\/(?:login|logout|register|verification|forget-password|reset-password)(?:\/|$)/,
        /^\/(?:panel|admin|cart|payments|subscribes|installments|gift|forms|contact)(?:\/|$)/,
        /^\/course\/[^/]+\/(?:learning|chat-room|file|lessons|free|installments|points|waitlists)(?:\/|$)/,
        /^\/research\/.+\/(?:cite\.|files\/)/, /^\/(?:oai|qr)(?:\/|$)/,
        /^\/portfolio\/[^/]+\/(?:print|pdf)\/?$/, /^\/jobs\/[^/]+\/apply(?:\/|$)/,
        /^\/products\/[^/]+\/(?:files|installments)(?:\/|$)/, /^\/events\/validation(?:\/|$)/,
        /^\/forums\/create-topic\/?$/
    ];

    function toUrl(value) {
        try { return new URL(value, window.location.href); } catch (error) { return null; }
    }

    function isEligible(url) {
        return !!url && url.origin === window.location.origin &&
            !excluded.some(pattern => pattern.test(url.pathname)) &&
            eligible.some(pattern => pattern.test(url.pathname));
    }

    function normalizeInternalTargets(scope) {
        (scope || document).querySelectorAll('a[target]:not([download]):not([data-allow-new-tab])').forEach(function (link) {
            const url = toUrl(link.href);
            if (url?.origin === window.location.origin) link.removeAttribute('target');
        });
    }

    function remember(url, payload) {
        if (cache.has(url)) cache.delete(url);
        cache.set(url, payload);
        while (cache.size > cacheLimit) cache.delete(cache.keys().next().value);
    }

    function fragmentBody(html, selector) {
        const template = document.createElement('template');
        template.innerHTML = String(html || '').trim();
        const wrapper = template.content.querySelector(selector);
        return wrapper ? wrapper.innerHTML : template.innerHTML;
    }

    function setLoading(loading) {
        center.setAttribute('aria-busy', loading ? 'true' : 'false');
        center.classList.toggle('is-loading', loading);
        if (shellLoader) shellLoader.hidden = !loading;
        const search = root.querySelector('[data-shell-search]');
        if (search) {
            search.classList.toggle('is-loading', loading);
            search.setAttribute('aria-busy', loading ? 'true' : 'false');
        }
    }

    function ensureAssets(assets) {
        const styles = Array.isArray(assets?.styles) ? assets.styles : [];
        const scripts = Array.isArray(assets?.scripts) ? assets.scripts : [];
        const allowedAsset = function (url, type) {
            if (!url || url.origin !== window.location.origin) return false;
            if (url.pathname.startsWith('/build/assets/')) return true;
            return type === 'style'
                ? url.pathname.startsWith('/assets/design_1/css/')
                : url.pathname.startsWith('/assets/design_1/js/');
        };
        const styleLoads = [];

        styles.forEach(function (href) {
            const resolved = toUrl(href);
            if (!allowedAsset(resolved, 'style')) return;
            const absolute = resolved.href;
            if (Array.from(document.querySelectorAll('link[rel="stylesheet"]')).some(link => link.href === absolute)) return;
            const link = document.createElement('link');
            link.rel = 'stylesheet';
            link.href = absolute;
            link.dataset.shellAsset = 'true';
            styleLoads.push(new Promise(function (resolve, reject) {
                link.onload = resolve;
                link.onerror = reject;
            }));
            document.head.appendChild(link);
        });

        const scriptLoads = scripts.map(function (src) {
            const resolved = toUrl(src);
            if (!allowedAsset(resolved, 'script')) return Promise.resolve();
            const absolute = resolved.href;
            const existing = Array.from(document.scripts).find(script => script.src === absolute);
            if (existing) return Promise.resolve();
            return new Promise(function (resolve, reject) {
                const script = document.createElement('script');
                if (resolved.pathname.startsWith('/build/assets/')) script.type = 'module';
                script.src = absolute;
                script.dataset.shellAsset = 'true';
                script.onload = resolve;
                script.onerror = reject;
                document.head.appendChild(script);
            });
        });

        return Promise.all(styleLoads.concat(scriptLoads));
    }

    function requestFragment(target, signal) {
        if (pendingRequests.has(target)) return pendingRequests.get(target);

        const request = fetch(target, {
            method: 'GET',
            credentials: 'same-origin',
            signal: signal,
            headers: { 'Accept': 'application/json', 'X-LMS-Shell': 'fragment' }
        }).then(async function (response) {
            const contentType = response.headers.get('content-type') || '';
            if (!response.ok || !contentType.includes('application/json')) throw new Error('Invalid shell response');
            const payload = await response.json();
            if (!payload.success || !payload.html?.center) throw new Error('Incomplete shell response');
            return payload;
        }).finally(function () {
            pendingRequests.delete(target);
        });

        pendingRequests.set(target, request);
        return request;
    }

    function usesIndependentCenterScroll() {
        return window.matchMedia('(min-width: 992px)').matches;
    }

    function currentScrollPosition() {
        return usesIndependentCenterScroll() ? center.scrollTop : window.scrollY;
    }

    function restoreScrollPosition(position) {
        const top = Number(position || 0);
        if (usesIndependentCenterScroll()) {
            center.scrollTop = top;
            return;
        }
        window.scrollTo({ top: top, behavior: 'auto' });
    }

    function updateMetadata(payload) {
        if (payload.data?.title) document.title = payload.data.title;

        let description = document.querySelector('meta[name="description"]');
        if (payload.meta?.description) {
            if (!description) {
                description = document.createElement('meta');
                description.name = 'description';
                document.head.appendChild(description);
            }
            description.content = payload.meta.description;
        }

        let canonical = document.querySelector('link[rel="canonical"]');
        if (!canonical) {
            canonical = document.createElement('link');
            canonical.rel = 'canonical';
            document.head.appendChild(canonical);
        }
        canonical.href = payload.data?.canonical || payload.data?.url || window.location.href;
    }

    function updateNavigation(payload) {
        const moduleName = payload.meta?.active_nav || payload.data?.module || '';
        root.dataset.shellModule = moduleName;
        root.querySelectorAll('.public-discovery-header__nav-item, .public-discovery-mobile-nav a, .public-discovery-header__actions [data-shell-nav]').forEach(link => {
            link.classList.toggle('is-active', link.dataset.shellModule === moduleName);
        });

        const pathname = toUrl(payload.data?.url || window.location.href)?.pathname || '/';
        root.querySelectorAll('.public-discovery-left .public-discovery-menu-item').forEach(link => {
            const linkPath = toUrl(link.href)?.pathname || '/';
            const active = linkPath === '/' ? pathname === '/' : (pathname === linkPath || pathname.startsWith(linkPath.replace(/\/$/, '') + '/'));
            link.classList.toggle('is-active', active);
        });
    }

    function updateContextSearch(payload) {
        const form = root.querySelector('[data-shell-search]');
        const input = form?.querySelector('[data-shell-search-input]');
        const context = payload.meta?.search;
        if (!form || !input || !context?.action) return;

        form.action = context.action;
        input.placeholder = context.placeholder || '';
        input.setAttribute('aria-label', context.label || context.placeholder || '');
        input.value = context.value || '';
    }

    function contextSearchUrl(form) {
        const url = toUrl(form.action || window.location.href);
        const current = toUrl(window.location.href);
        const input = form.querySelector('[data-shell-search-input]');
        if (!url || !input) return null;

        url.search = '';
        if (current && current.pathname === url.pathname) {
            current.searchParams.forEach(function (value, key) {
                if (!['search', 'q', 'page', 'cursor'].includes(key)) url.searchParams.append(key, value);
            });
        }

        const value = String(input.value || '').trim();
        if (value) url.searchParams.set('search', value);
        return url;
    }

    function closeDrawer() {
        if (!drawer) return;
        drawer.classList.remove('is-open');
        drawer.setAttribute('aria-hidden', 'true');
        document.body.classList.remove('discovery-drawer-open');
        root.querySelectorAll('[data-shell-drawer-open]').forEach(button => button.setAttribute('aria-expanded', 'false'));
    }

    function storedRightRailState() {
        try { return window.localStorage.getItem(rightRailPreferenceKey) === '1'; } catch (error) { return false; }
    }

    function setRightRailCollapsed(collapsed, persist) {
        root.classList.toggle('is-right-rail-collapsed', collapsed);
        if (rightRail) rightRail.setAttribute('aria-hidden', collapsed ? 'true' : 'false');

        root.querySelectorAll('[data-shell-right-toggle]').forEach(function (button) {
            const label = collapsed ? button.dataset.showLabel : button.dataset.hideLabel;
            button.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
            button.setAttribute('aria-label', label || '');
            button.setAttribute('title', label || '');
            button.classList.toggle('is-active', collapsed);
        });

        if (persist) {
            try { window.localStorage.setItem(rightRailPreferenceKey, collapsed ? '1' : '0'); } catch (error) { /* Storage is optional. */ }
        }
    }

    async function mount(payload, options) {
        const settings = Object.assign({ push: true, scrollY: 0, focus: true }, options || {});
        document.dispatchEvent(new CustomEvent('shell:before-mount', { detail: { root: center, payload: payload } }));
        center.innerHTML = fragmentBody(payload.html?.center, '[data-public-shell-center]');
        if (rightRail) rightRail.innerHTML = fragmentBody(payload.html?.right_rail, '[data-public-shell-right]');
        await ensureAssets(payload.meta?.assets);
        normalizeInternalTargets(center);
        if (rightRail) normalizeInternalTargets(rightRail);
        updateMetadata(payload);
        updateNavigation(payload);
        updateContextSearch(payload);
        setLoading(false);
        closeDrawer();
        setRightRailCollapsed(root.classList.contains('is-right-rail-collapsed'), false);

        const targetUrl = payload.data?.url || window.location.href;
        if (settings.push) history.pushState({ shell: true, url: targetUrl, scrollY: 0 }, '', targetUrl);
        remember(targetUrl, payload);
        restoreScrollPosition(settings.scrollY);
        const rightRailScroller = rightRail?.querySelector('.public-discovery-right__scroll');
        if (rightRailScroller) rightRailScroller.scrollTop = 0;

        const heading = center.querySelector('[data-shell-title], h1');
        if (heading && settings.focus) {
            if (!heading.hasAttribute('tabindex')) heading.setAttribute('tabindex', '-1');
            heading.focus({ preventScroll: true });
        }
        if (announcer) announcer.textContent = root.dataset.shellUpdatedLabel || '';
        document.dispatchEvent(new CustomEvent('shell:mounted', { detail: { root: center, payload: payload } }));
    }

    async function load(value, options) {
        const url = toUrl(value);
        if (!isEligible(url)) {
            window.location.assign(url ? url.href : value);
            return;
        }

        const target = url.href;
        const settings = Object.assign({ push: true, restoreScroll: 0, useCache: true, focus: true }, options || {});
        history.replaceState(Object.assign({}, history.state || {}, { shell: true, url: window.location.href, scrollY: currentScrollPosition() }), '', window.location.href);

        if (settings.useCache && cache.has(target)) {
            await mount(cache.get(target), { push: settings.push, scrollY: settings.restoreScroll, focus: settings.focus });
            return;
        }

        if (controller) controller.abort();
        controller = new AbortController();
        const sequence = ++requestSequence;
        setLoading(true);

        try {
            const payload = await requestFragment(target, controller.signal);
            if (sequence !== requestSequence) return;
            await mount(payload, { push: settings.push, scrollY: settings.restoreScroll, focus: settings.focus });
        } catch (error) {
            if (error.name === 'AbortError') return;
            setLoading(false);
            if (announcer) announcer.textContent = root.dataset.shellErrorLabel || '';
            window.location.assign(target);
        }
    }

    function formUrl(form) {
        const url = toUrl(form.action || window.location.href);
        if (!url) return null;
        const data = new FormData(form);
        url.search = '';
        data.forEach((value, key) => {
            if (typeof value === 'string' && value !== '') url.searchParams.append(key, value);
        });
        return url;
    }

    document.addEventListener('click', function (event) {
        const notificationsToggle = event.target.closest('[data-shell-notifications-toggle]');
        const notificationsPanel = root.querySelector('[data-shell-notifications-panel]');
        if (notificationsToggle && notificationsPanel) {
            event.preventDefault();
            const open = notificationsPanel.hidden;
            notificationsPanel.hidden = !open;
            notificationsToggle.setAttribute('aria-expanded', open ? 'true' : 'false');
            if (open) notificationsPanel.querySelector('a, button')?.focus({ preventScroll: true });
            return;
        }
        if (notificationsPanel && !notificationsPanel.hidden && !event.target.closest('[data-shell-notifications]')) {
            notificationsPanel.hidden = true;
            root.querySelector('[data-shell-notifications-toggle]')?.setAttribute('aria-expanded', 'false');
        }

        const rightRailToggle = event.target.closest('[data-shell-right-toggle]');
        if (rightRailToggle) {
            event.preventDefault();
            setRightRailCollapsed(!root.classList.contains('is-right-rail-collapsed'), true);
            return;
        }

        const open = event.target.closest('[data-shell-drawer-open]');
        if (open && drawer) {
            event.preventDefault();
            drawer.classList.add('is-open');
            drawer.setAttribute('aria-hidden', 'false');
            document.body.classList.add('discovery-drawer-open');
            open.setAttribute('aria-expanded', 'true');
            drawer.querySelector('[data-shell-drawer-close]')?.focus();
            return;
        }
        if (event.target.closest('[data-shell-drawer-close]')) { event.preventDefault(); closeDrawer(); return; }

        const applyFilter = event.target.closest('.js-get-view-data-by-form');
        if (applyFilter && center.contains(applyFilter)) {
            const form = applyFilter.closest('form');
            const filterUrl = form ? formUrl(form) : null;
            if (isEligible(filterUrl)) {
                event.preventDefault();
                event.stopImmediatePropagation();
                load(filterUrl.href, { useCache: false });
                return;
            }
        }

        const link = event.target.closest('a[href]');
        if (!link || event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey ||
            link.hasAttribute('download') || link.href.startsWith('javascript:')) return;

        const url = toUrl(link.href);
        const internalNewTab = url?.origin === window.location.origin && link.target && link.target !== '_self' && !link.hasAttribute('data-allow-new-tab');
        if (internalNewTab) {
            event.preventDefault();
            event.stopImmediatePropagation();
            if (isEligible(url) && !link.closest('[data-no-shell]') && !link.hasAttribute('data-no-shell')) {
                load(url.href);
            } else {
                window.location.assign(url.href);
            }
            return;
        }

        if (link.closest('[data-no-shell]') || link.hasAttribute('data-no-shell') || (link.target && link.target !== '_self')) return;
        if (!url || !isEligible(url) || (url.pathname === window.location.pathname && url.search === window.location.search && url.hash)) return;
        event.preventDefault();
        event.stopImmediatePropagation();
        load(url.href);
    }, true);

    document.addEventListener('submit', function (event) {
        const form = event.target;
        if (!(form instanceof HTMLFormElement) || form.closest('[data-no-shell]') || String(form.method || 'get').toLowerCase() !== 'get') return;
        const contextual = form.matches('[data-shell-search]');
        const url = contextual ? contextSearchUrl(form) : formUrl(form);
        if (!isEligible(url)) return;
        event.preventDefault();
        event.stopImmediatePropagation();
        load(url.href, { useCache: false, focus: !contextual });
    }, true);

    document.addEventListener('input', function (event) {
        const input = event.target.closest('[data-shell-search-input]');
        if (!input || !root.contains(input)) return;
        const form = input.closest('[data-shell-search]');
        if (!form) return;

        clearTimeout(contextualSearchTimer);
        contextualSearchTimer = setTimeout(function () {
            const url = contextSearchUrl(form);
            if (isEligible(url)) load(url.href, { useCache: false, focus: false });
        }, 300);
    }, true);

    document.addEventListener('mouseover', function (event) {
        const link = event.target.closest('a[href]');
        if (!link || link.contains(event.relatedTarget) || link.closest('[data-no-shell]') || link.hasAttribute('data-no-shell')) return;
        const connection = navigator.connection || navigator.mozConnection || navigator.webkitConnection;
        if (connection?.saveData || /(^|-)2g$/.test(connection?.effectiveType || '')) return;
        const url = toUrl(link.href);
        if (!isEligible(url) || cache.has(url.href) || pendingRequests.has(url.href)) return;

        clearTimeout(prefetchTimer);
        prefetchTimer = setTimeout(function () {
            requestFragment(url.href).then(function (payload) {
                remember(url.href, payload);
            }).catch(function () {
                // Prefetch is opportunistic; normal navigation keeps its full fallback.
            });
        }, 150);
    });

    document.addEventListener('mouseout', function (event) {
        const link = event.target.closest('a[href]');
        if (!link || link.contains(event.relatedTarget)) return;
        clearTimeout(prefetchTimer);
    });

    document.addEventListener('change', function (event) {
        const field = event.target.closest('.js-get-view-data-by-timeout-change, [data-shell-filter]');
        if (!field || !center.contains(field)) return;
        const form = field.closest('form');
        if (!form || String(form.method || 'get').toLowerCase() !== 'get') return;
        event.stopImmediatePropagation();
        clearTimeout(filterTimer);
        filterTimer = setTimeout(function () {
            const url = formUrl(form);
            if (isEligible(url)) load(url.href, { useCache: false });
        }, 450);
    }, true);

    window.addEventListener('popstate', function (event) {
        if (!event.state?.shell) return;
        load(window.location.href, { push: false, restoreScroll: Number(event.state.scrollY || 0), useCache: true });
    });
    window.addEventListener('beforeunload', function () {
        history.replaceState(Object.assign({}, history.state || {}, { shell: true, url: window.location.href, scrollY: currentScrollPosition() }), '', window.location.href);
    });
    document.addEventListener('keydown', function (event) {
        if (event.key !== 'Escape') return;
        closeDrawer();
        const panel = root.querySelector('[data-shell-notifications-panel]');
        if (panel && !panel.hidden) {
            panel.hidden = true;
            const toggle = root.querySelector('[data-shell-notifications-toggle]');
            toggle?.setAttribute('aria-expanded', 'false');
            toggle?.focus();
        }
    });

    setRightRailCollapsed(storedRightRailState(), false);
    normalizeInternalTargets(document);
    history.replaceState(Object.assign({}, history.state || {}, { shell: true, url: window.location.href, scrollY: currentScrollPosition() }), '', window.location.href);
}());
