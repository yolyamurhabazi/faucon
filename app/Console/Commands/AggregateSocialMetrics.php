<?php

namespace App\Console\Commands;

use App\Models\ProfessionalPost;
use Illuminate\Console\Command;
use Illuminate\Support\Carbon;
use Illuminate\Support\Facades\DB;

class AggregateSocialMetrics extends Command
{
    protected $signature = 'social:aggregate-metrics {--date=}';
    protected $description = 'Build privacy-preserving daily social analytics aggregates';

    public function handle(): int
    {
        $date = $this->option('date') ? Carbon::parse($this->option('date'))->startOfDay() : now()->subDay()->startOfDay();
        $end = $date->copy()->endOfDay();
        $postIds = collect()
            ->merge(DB::table('professional_post_impressions')->whereBetween('created_at', [$date, $end])->pluck('post_id'))
            ->merge(DB::table('professional_video_views')->whereBetween('created_at', [$date, $end])->pluck('post_id'))
            ->merge(DB::table('professional_reactions')->where('reactable_type', (new ProfessionalPost())->getMorphClass())->whereBetween('created_at', [$date, $end])->pluck('reactable_id'))
            ->merge(DB::table('professional_comments')->where('commentable_type', (new ProfessionalPost())->getMorphClass())->whereBetween('created_at', [$date, $end])->pluck('commentable_id'))
            ->merge(DB::table('professional_post_shares')->whereBetween('created_at', [$date, $end])->pluck('post_id'))
            ->unique()->values();

        $processed = 0;
        ProfessionalPost::withTrashed()->whereIn('id', $postIds)->get()->each(function (ProfessionalPost $post) use ($date, $end, &$processed) {
            $impressions = DB::table('professional_post_impressions')->where('post_id', $post->id)->whereBetween('created_at', [$date, $end]);
            $videos = DB::table('professional_video_views')->where('post_id', $post->id)->whereBetween('created_at', [$date, $end]);
            $videoCount = (clone $videos)->where('watched_seconds', '>=', 2)->count();
            $retention = [];
            foreach ([25, 50, 75, 100] as $threshold) {
                $retention[(string) $threshold] = $videoCount ? round((clone $videos)->where('completion_percent', '>=', $threshold)->count() / $videoCount * 100, 2) : 0;
            }
            DB::table('professional_social_daily_aggregates')->updateOrInsert(
                ['date' => $date->toDateString(), 'post_id' => $post->id],
                [
                    'author_id' => $post->author_id,
                    'impressions' => (clone $impressions)->count(),
                    'unique_reach' => (clone $impressions)->distinct('visitor_hash')->count('visitor_hash'),
                    'video_views' => $videoCount,
                    'watch_seconds' => (clone $videos)->sum('watched_seconds'),
                    'reactions' => DB::table('professional_reactions')->where('reactable_type', $post->getMorphClass())->where('reactable_id', $post->id)->whereBetween('created_at', [$date, $end])->count(),
                    'comments' => DB::table('professional_comments')->where('commentable_type', $post->getMorphClass())->where('commentable_id', $post->id)->whereBetween('created_at', [$date, $end])->count(),
                    'shares' => DB::table('professional_post_shares')->where('post_id', $post->id)->whereBetween('created_at', [$date, $end])->count(),
                    'retention' => json_encode($retention),
                    'created_at' => now(), 'updated_at' => now(),
                ]
            );
            $processed++;
        });

        $this->info("Aggregated {$processed} post(s) for {$date->toDateString()}.");
        return self::SUCCESS;
    }
}
