<?php

return [
    'redis' => [
        'runtime_enabled' => (bool) env('REDIS_RUNTIME', false),
        'sessions_enabled' => (bool) env('REDIS_SESSIONS', false),
        'required_in_production' => (bool) env('REDIS_REQUIRED', false),
    ],

    'queues' => [
        'emails' => env('QUEUE_EMAILS', 'emails'),
        'notifications' => env('QUEUE_NOTIFICATIONS', 'notifications'),
        'media' => env('QUEUE_MEDIA', 'media'),
        'search' => env('QUEUE_SEARCH', 'search'),
        'analytics' => env('QUEUE_ANALYTICS', 'analytics'),
    ],

    'frontend' => [
        'pilot_chunk_budget_kb_gzip' => (int) env('REACT_PILOT_BUDGET_KB_GZIP', 150),
    ],

    'storage' => [
        's3_new_uploads' => (bool) env('S3_NEW_UPLOADS', false),
        'research_disk' => env('S3_RESEARCH_DISK', 'research_s3'),
        'social_disk' => env('S3_SOCIAL_DISK', 'social_s3'),
    ],

    'search' => [
        'index' => env('MEILISEARCH_RESEARCH_INDEX', 'research_records'),
        'max_candidate_ids' => (int) env('MEILISEARCH_MAX_CANDIDATES', 500),
    ],
];
