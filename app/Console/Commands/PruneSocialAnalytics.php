<?php

namespace App\Console\Commands;

use App\Models\ProfessionalMediaUpload;
use App\Services\Professional\ProfessionalSettingsService;
use App\Services\Professional\SocialMultipartUploadService;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\DB;

class PruneSocialAnalytics extends Command
{
    protected $signature = 'social:prune-analytics';
    protected $description = 'Apply configured retention periods to raw social analytics and technical events';

    public function handle(ProfessionalSettingsService $settings, SocialMultipartUploadService $uploads): int
    {
        $rawDays = max(1, (int) $settings->get('social.raw_event_retention_days', 90));
        $aggregateMonths = max(1, (int) $settings->get('social.aggregate_retention_months', 24));
        $deleted = [
            'impressions' => DB::table('professional_post_impressions')->where('created_at', '<', now()->subDays($rawDays))->delete(),
            'video_views' => DB::table('professional_video_views')->where('created_at', '<', now()->subDays($rawDays))->delete(),
            'aggregates' => DB::table('professional_social_daily_aggregates')->where('date', '<', now()->subMonths($aggregateMonths)->toDateString())->delete(),
            'events' => DB::table('professional_social_events')->where('created_at', '<', now()->subDays(7))->delete(),
            'idempotency_keys' => DB::table('professional_idempotency_keys')->where('created_at', '<', now()->subDays(2))->delete(),
        ];
        $expired = 0;
        ProfessionalMediaUpload::query()->with('user')->whereIn('status', ['created', 'uploading', 'completed'])->where('expires_at', '<', now())->get()->each(function ($upload) use ($uploads, &$expired) {
            if (!$upload->user) return;
            try { $uploads->abort($upload->user, $upload); $expired++; } catch (\Throwable $exception) { report($exception); }
        });
        $deleted['expired_uploads'] = $expired;
        $this->info('Pruned: '.collect($deleted)->map(fn ($count, $name) => "{$name}={$count}")->implode(', '));
        return self::SUCCESS;
    }
}
