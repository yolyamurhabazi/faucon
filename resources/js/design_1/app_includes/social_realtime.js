(function () {
    'use strict';

    try {
        window.Hls = require('hls.js').default;
    } catch (_) {
        window.Hls = null;
    }

    window.initializeSocialRealtime = function () {
        const config = window.socialRealtimeConfig;
        if (!config || !config.enabled || !config.key || window.Echo) return;
        try {
            window.Pusher = require('pusher-js');
            const Echo = require('laravel-echo').default;
            const options = {
            broadcaster: 'pusher',
            key: config.key,
            cluster: config.cluster || 'mt1',
            forceTLS: config.forceTLS !== false,
            encrypted: config.forceTLS !== false,
            enabledTransports: ['ws', 'wss'],
            authEndpoint: config.authEndpoint || '/broadcasting/auth',
            };
            if (config.wsHost) options.wsHost = config.wsHost;
            if (config.wsPort) options.wsPort = Number(config.wsPort);
            if (config.wssPort) options.wssPort = Number(config.wssPort);
            window.Echo = new Echo(options);
            window.socialRealtimeEnabled = true;
        } catch (_) {
            window.socialRealtimeEnabled = false;
        }
    };
    window.initializeSocialRealtime();
})();
