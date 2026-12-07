<?php

namespace App\Services\Professional;

use Illuminate\Support\Facades\Http;

class SocialGifService
{
    public function search(?string $query, int $limit = 12): array
    {
        $key = (string) config('services.social.tenor_key');
        if ($key === '') {
            return ['items' => [], 'configured' => false];
        }

        $endpoint = filled($query) ? 'search' : 'featured';
        $params = [
            'key' => $key,
            'client_key' => 'lms_social_comments',
            'limit' => min(max($limit, 1), 20),
            'contentfilter' => 'high',
            'media_filter' => 'gif,tinygif',
            'locale' => app()->getLocale(),
        ];
        if (filled($query)) {
            $params['q'] = $query;
        }

        $response = Http::acceptJson()
            ->timeout(4)
            ->retry(2, 150)
            ->get("https://tenor.googleapis.com/v2/{$endpoint}", $params)
            ->throw();

        $items = collect($response->json('results', []))->map(function (array $item) {
            $formats = $item['media_formats'] ?? [];
            $preview = $formats['tinygif']['url'] ?? $formats['gif']['url'] ?? null;
            $url = $formats['gif']['url'] ?? $preview;

            if (!$url || !$preview) {
                return null;
            }

            return [
                'id' => (string) ($item['id'] ?? ''),
                'url' => $url,
                'preview_url' => $preview,
                'description' => trim((string) ($item['content_description'] ?? trans('social.gif'))),
            ];
        })->filter()->values()->all();

        return ['items' => $items, 'configured' => true];
    }
}
