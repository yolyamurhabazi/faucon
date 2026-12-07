<?php

namespace App\Services\Professional;

use App\Models\ProfessionalPost;
use Carbon\CarbonImmutable;
use Illuminate\Contracts\Pagination\LengthAwarePaginator;
use Illuminate\Support\Facades\DB;

class SocialAnalyticsService
{
    public function forUser(int $userId, ?string $from = null, ?string $to = null, int $page = 1): array
    {
        $periodFrom = $from
            ? CarbonImmutable::createFromFormat('Y-m-d', $from)->startOfDay()
            : CarbonImmutable::now()->subDays(29)->startOfDay();
        $periodTo = $to
            ? CarbonImmutable::createFromFormat('Y-m-d', $to)->endOfDay()
            : CarbonImmutable::now()->endOfDay();

        $postIds = ProfessionalPost::query()->where('author_id', $userId)->pluck('id');
        $period = fn ($query) => $query->whereBetween('created_at', [$periodFrom, $periodTo]);

        /** @var LengthAwarePaginator $posts */
        $posts = ProfessionalPost::query()
            ->where('author_id', $userId)
            ->withCount([
                'impressions as period_impressions_count' => $period,
                'shares as period_shares_count' => $period,
                'reactions as period_reactions_count' => $period,
                'comments as period_comments_count' => $period,
                'videoViews as period_video_views_count' => fn ($query) => $period($query)->where('watched_seconds', '>=', 2),
            ])
            ->withSum(['videoViews as period_watch_seconds' => $period], 'watched_seconds')
            ->latest('id')
            ->paginate(20, ['*'], 'page', $page);

        $impressions = DB::table('professional_post_impressions')
            ->whereIn('post_id', $postIds)
            ->whereBetween('created_at', [$periodFrom, $periodTo]);
        $videoViews = DB::table('professional_video_views')
            ->whereIn('post_id', $postIds)
            ->whereBetween('created_at', [$periodFrom, $periodTo]);

        $impressionCount = (clone $impressions)->count();
        $qualifiedViews = (clone $videoViews)->where('watched_seconds', '>=', 2)->count();
        $watchSeconds = (int) (clone $videoViews)->sum('watched_seconds');
        $morphType = (new ProfessionalPost())->getMorphClass();
        $interactions = DB::table('professional_reactions')
                ->where('reactable_type', $morphType)
                ->whereIn('reactable_id', $postIds)
                ->whereBetween('created_at', [$periodFrom, $periodTo])
                ->count()
            + DB::table('professional_comments')
                ->where('commentable_type', $morphType)
                ->whereIn('commentable_id', $postIds)
                ->whereNull('deleted_at')
                ->whereBetween('created_at', [$periodFrom, $periodTo])
                ->count()
            + DB::table('professional_post_shares')
                ->whereIn('post_id', $postIds)
                ->whereBetween('created_at', [$periodFrom, $periodTo])
                ->count();

        $totals = [
            'posts' => $postIds->count(),
            'impressions' => $impressionCount,
            'unique_reach' => (clone $impressions)->distinct('visitor_hash')->count('visitor_hash'),
            'video_views' => $qualifiedViews,
            'watch_seconds' => $watchSeconds,
            'average_watch_seconds' => $qualifiedViews ? round($watchSeconds / $qualifiedViews, 1) : 0,
            'completion_rate' => $qualifiedViews
                ? round((clone $videoViews)->where('completion_percent', '>=', 95)->count() / $qualifiedViews * 100, 1)
                : 0,
            'engagement_rate' => $impressionCount ? round($interactions / $impressionCount * 100, 2) : 0,
        ];

        $retention = collect([25, 50, 75, 100])->mapWithKeys(fn (int $threshold) => [
            $threshold => $qualifiedViews
                ? round((clone $videoViews)->where('completion_percent', '>=', $threshold)->count() / $qualifiedViews * 100, 1)
                : 0,
        ]);

        $sources = (clone $impressions)
            ->select('source', DB::raw('COUNT(*) as total'))
            ->groupBy('source')
            ->orderByDesc('total')
            ->get();

        return compact('posts', 'totals', 'retention', 'sources') + [
            'filters' => ['from' => $periodFrom->toDateString(), 'to' => $periodTo->toDateString()],
        ];
    }
}
