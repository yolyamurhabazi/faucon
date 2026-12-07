<?php

namespace App\Services\Professional;

use App\Models\ProfessionalPost;
use App\Models\ProfessionalPostImpression;
use App\Models\ProfessionalPostMedia;
use App\Models\ProfessionalVideoView;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

class SocialMetricsService
{
    public function visitorHash(Request $request): string
    {
        $anonymousId = $request->header('X-Social-Visitor') ?: $request->input('visitor_id');
        $identity = $request->user()?->id ? 'user:'.$request->user()->id : 'visitor:'.($anonymousId ?: ($request->hasSession() ? $request->session()->getId() : 'anonymous'));
        return hash_hmac('sha256', $identity.'|'.substr((string) $request->ip(), 0, 12).'|'.$request->userAgent(), config('app.key'));
    }

    public function impression(ProfessionalPost $post, Request $request, int $visibleMs = 1000, string $source = 'feed'): bool
    {
        $hash = $this->visitorHash($request); $bucket = now()->format('Y-m-d-H');
        $created = ProfessionalPostImpression::query()->firstOrCreate(['view_key' => hash('sha256', $post->id.'|'.$hash.'|'.$bucket)], [
            'post_id' => $post->id, 'user_id' => $request->user()?->id, 'visitor_hash' => $hash,
            'source' => $source, 'visible_ms' => max(0, min($visibleMs, 3600000)), 'created_at' => now(),
        ])->wasRecentlyCreated;
        if ($created) $post->increment('views_count');
        return $created;
    }

    public function videoProgress(ProfessionalPost $post, ProfessionalPostMedia $media, Request $request, array $data): ProfessionalVideoView
    {
        $view = ProfessionalVideoView::query()->updateOrCreate(['session_id' => $data['session_id']], [
            'post_id' => $post->id, 'media_id' => $media->id, 'user_id' => $request->user()?->id,
            'visitor_hash' => $this->visitorHash($request), 'source' => $data['source'] ?? 'feed',
            'watched_seconds' => max(0, (int) $data['watched_seconds']), 'duration_seconds' => max(0, (int) $data['duration_seconds']),
            'completion_percent' => max(0, min(100, (int) $data['completion_percent'])), 'milestones' => $data['milestones'] ?? [],
        ]);
        if ($view->wasRecentlyCreated && $view->watched_seconds >= 2) $this->impression($post, $request, $view->watched_seconds * 1000, $data['source'] ?? 'feed');
        return $view;
    }
}
