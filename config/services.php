<?php

return [
    'social' => [
        'ffmpeg_binary' => env('SOCIAL_FFMPEG_BINARY'),
        'ffprobe_binary' => env('SOCIAL_FFPROBE_BINARY'),
        'clamdscan_binary' => env('SOCIAL_CLAMDSCAN_BINARY'),
        'require_antivirus' => env('SOCIAL_REQUIRE_ANTIVIRUS', env('APP_ENV') === 'production'),
        'cdn_url' => env('SOCIAL_CDN_URL'),
        'tenor_key' => env('SOCIAL_TENOR_API_KEY'),
        'gif_allowed_hosts' => ['media.tenor.com'],
    ],

    'research' => [
        'antivirus_binary' => env('RESEARCH_ANTIVIRUS_BINARY'),
    ],

    /*
    |--------------------------------------------------------------------------
    | Third Party Services
    |--------------------------------------------------------------------------
    |
    | This file is for storing the credentials for third party services such
    | as Mailgun, Postmark, AWS and more. This file provides the de facto
    | location for this type of information, allowing packages to have
    | a conventional file to locate the various service credentials.
    |
    */

    'mailgun' => [
        'domain' => env('MAILGUN_DOMAIN'),
        'secret' => env('MAILGUN_SECRET'),
        'endpoint' => env('MAILGUN_ENDPOINT', 'api.mailgun.net'),
        'scheme' => 'https',
    ],

    'postmark' => [
        'token' => env('POSTMARK_TOKEN'),
    ],

    'ses' => [
        'key' => env('AWS_ACCESS_KEY_ID'),
        'secret' => env('AWS_SECRET_ACCESS_KEY'),
        'region' => env('AWS_DEFAULT_REGION', 'us-east-1'),
    ],

    'google' => [
        'client_id' => env('GOOGLE_CLIENT_ID'),
        'client_secret' => env('GOOGLE_CLIENT_SECRET'),
        'redirect' => env('GOOGLE_REDIRECT'),
    ],
    'github' => [
        'client_id' => env('GITHUB_CLIENT_ID'),
        'client_secret' => env('GITHUB_CLIENT_SECRET'),
        'redirect' => env('GITHUB_REDIRECT'),
    ],
    'facebook' => [
        'client_id' => env('FACEBOOK_APP_ID'),
        'client_secret' => env('FACEBOOK_APP_SECRET'),
        'redirect' => env('FACEBOOK_REDIRECT'),
    ],

    'paytm-wallet' => [
        'env' => env('PAYTM_ENVIRONMENT'), // values : (local | production)
        'merchant_id' => env('PAYTM_MERCHANT_ID'),
        'merchant_key' => env('PAYTM_MERCHANT_KEY'),
        'merchant_website' => env('PAYTM_MERCHANT_WEBSITE'),
        'channel' => env('PAYTM_CHANNEL'),
        'industry_type' => env('PAYTM_INDUSTRY_TYPE'),
    ],

    // SMS Channel
    "msg91" => [
        'key' => '', // set from Channel
        'otp_message' => "your verification code: ##OTP##",
        'otp_length' => 5,
    ],
];
