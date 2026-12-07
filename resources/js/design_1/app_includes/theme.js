(function ($) {
    "use strict";

    const storageKey = 'lms.themeColorMode';
    const allowedModes = ['light', 'dark'];

    function storedMode() {
        try {
            const mode = window.localStorage.getItem(storageKey);
            return allowedModes.includes(mode) ? mode : null;
        } catch (error) {
            return null;
        }
    }

    function rememberMode(mode) {
        try { window.localStorage.setItem(storageKey, mode); } catch (error) { /* Storage is optional. */ }
    }

    function paletteColor(name) {
        const mode = $('body').hasClass('dark-mode') ? 'dark' : 'light';
        return window.themeColorsMode?.[mode]?.[name] || null;
    }

    function applyPalette(mode) {
        const palettes = window.themeColorsMode || {};
        const palette = palettes[mode] || {};

        Object.keys(palette).forEach(function (name) {
            document.documentElement.style.setProperty('--' + name.replace(/_/g, '-'), palette[name]);
        });

        if (palette.gray) document.documentElement.style.setProperty('--body-bg', palette.gray);
    }

    function applyMode(mode, persist) {
        const normalizedMode = allowedModes.includes(mode) ? mode : 'light';
        const isDark = normalizedMode === 'dark';
        const $body = $('body');

        $body.toggleClass('dark-mode', isDark).toggleClass('light-mode', !isDark);
        document.documentElement.style.colorScheme = normalizedMode;
        applyPalette(normalizedMode);

        $('.js-theme-color-toggle').each(function () {
            const $toggle = $(this);
            const label = isDark ? $toggle.data('light-label') : $toggle.data('dark-label');
            $toggle.toggleClass('dark-mode', isDark)
                .attr('aria-pressed', isDark ? 'true' : 'false')
                .attr('aria-label', label || '')
                .attr('title', label || '');
        });

        const themeMeta = document.querySelector('meta[name="theme-color"]');
        if (themeMeta) themeMeta.setAttribute('content', isDark ? '#000000' : (paletteColor('white') || '#FFFFFF'));

        if (persist) rememberMode(normalizedMode);
        document.dispatchEvent(new CustomEvent('theme:changed', { detail: { mode: normalizedMode } }));
    }

    function persistMode(mode) {
        const token = document.querySelector('meta[name="csrf-token"]')?.getAttribute('content') || '';
        if (!window.fetch) return;

        window.fetch('/set-theme-color-mode', {
            method: 'POST',
            credentials: 'same-origin',
            headers: {
                'Accept': 'application/json',
                'Content-Type': 'application/json',
                'X-CSRF-TOKEN': token,
            },
            body: JSON.stringify({ mode: mode }),
        }).catch(function () { /* The local preference keeps the interface usable offline. */ });
    }

    $(document).ready(function () {
        const bodyMode = $('body').hasClass('dark-mode') ? 'dark' : 'light';
        applyMode(storedMode() || bodyMode, false);

        $(document).on('click', '.js-theme-color-toggle', function (event) {
            event.preventDefault();
            const mode = $('body').hasClass('dark-mode') ? 'light' : 'dark';
            applyMode(mode, true);
            persistMode(mode);
        });

        const $themeHeader = $('#themeHeaderSticky');
        $(window).on('scroll', function () {
            const scrollTop = $(window).scrollTop();
            if (scrollTop > 400) {
                $themeHeader.addClass('sticky');
            } else if (scrollTop < 200) {
                $themeHeader.removeClass('sticky');
            }
        });
    });

})(jQuery);
