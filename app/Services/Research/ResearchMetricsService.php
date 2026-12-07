<?php

namespace App\Services\Research;

use App\Models\ResearchFile;
use App\Models\ResearchMetricEvent;
use App\Models\ResearchRecord;
use Illuminate\Http\Request;

class ResearchMetricsService
{
    public function record(ResearchRecord $record, string $type, Request $request, ?ResearchFile $file = null): bool
    {
        if (!in_array($type, ['view', 'abstract_view', 'download', 'file_view', 'contact'], true)) {
            return false;
        }
        $source = ($request->ip() ?: 'unknown') . '|' . substr((string) $request->userAgent(), 0, 250);
        $visitorHash = hash_hmac('sha256', $source, (string) config('app.key'));
        $deduplicationStart = in_array($type, ['download', 'file_view'], true) ? now()->startOfDay() : now()->subMinutes(30);
        $exists = ResearchMetricEvent::query()->where('research_record_id', $record->id)
            ->where('event_type', $type)->where('visitor_hash', $visitorHash)
            ->when($file, fn ($q) => $q->where('research_file_id', $file->id))
            ->where('occurred_at', '>=', $deduplicationStart)->exists();
        if ($exists) {
            return false;
        }
        ResearchMetricEvent::query()->create([
            'research_record_id' => $record->id,
            'research_file_id' => $file?->id,
            'user_id' => auth()->id(),
            'event_type' => $type,
            'visitor_hash' => $visitorHash,
            'session_hash' => $request->hasSession() ? hash_hmac('sha256', $request->session()->getId(), (string) config('app.key')) : null,
            'metadata' => ['referrer_host' => parse_url((string) $request->headers->get('referer'), PHP_URL_HOST)],
            'occurred_at' => now(),
        ]);
        return true;
    }
}
