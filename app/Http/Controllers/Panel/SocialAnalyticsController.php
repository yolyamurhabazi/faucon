<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Http\Requests\Social\SocialAnalyticsRequest;
use App\Models\ProfessionalPost;
use App\Services\Professional\SocialAnalyticsService;
use Illuminate\Pagination\LengthAwarePaginator;
use Illuminate\Support\Str;
use Inertia\Inertia;
use Inertia\Response;

class SocialAnalyticsController extends Controller
{
    public function __invoke(SocialAnalyticsRequest $request, SocialAnalyticsService $analytics): Response
    {
        $this->authorize('panel_professional_social_analytics');

        $snapshot = $analytics->forUser(
            (int) $request->user()->id,
            $request->validated('from'),
            $request->validated('to'),
            (int) $request->validated('page', 1),
        );

        /** @var LengthAwarePaginator $posts */
        $posts = $snapshot['posts'];

        return Inertia::render('SocialAnalytics', [
            'permissions' => ['viewSocialAnalytics' => true],
            'filters' => $snapshot['filters'],
            'totals' => $snapshot['totals'],
            'retention' => $snapshot['retention']->all(),
            'sources' => $snapshot['sources']->map(fn (object $source) => [
                'source' => (string) $source->source,
                'total' => (int) $source->total,
            ])->values()->all(),
            'posts' => [
                'data' => $posts->getCollection()->map(fn (ProfessionalPost $post) => [
                    'publicId' => $post->public_id,
                    'excerpt' => Str::limit(strip_tags((string) $post->body), 90) ?: trans('social.publication'),
                    'url' => url('/network/posts/'.$post->public_id),
                    'impressions' => (int) $post->period_impressions_count,
                    'videoViews' => (int) $post->period_video_views_count,
                    'watchSeconds' => (int) ($post->period_watch_seconds ?: 0),
                    'reactions' => (int) $post->period_reactions_count,
                    'comments' => (int) $post->period_comments_count,
                    'shares' => (int) $post->period_shares_count,
                ])->values()->all(),
                'currentPage' => $posts->currentPage(),
                'lastPage' => $posts->lastPage(),
                'previousUrl' => $posts->previousPageUrl(),
                'nextUrl' => $posts->nextPageUrl(),
                'total' => $posts->total(),
            ],
            'labels' => $this->labels(),
        ]);
    }

    private function labels(): array
    {
        return [
            'title' => trans('social.analytics'),
            'period' => trans('social.last_30_days'),
            'from' => trans('public.from'),
            'to' => trans('public.to'),
            'apply' => trans('public.show_results'),
            'posts' => trans('social.total_posts'),
            'impressions' => trans('social.impressions'),
            'uniqueReach' => trans('social.unique_reach'),
            'videoViews' => trans('social.video_views'),
            'watchTime' => trans('social.watch_time'),
            'averageWatchTime' => trans('social.average_watch_time'),
            'completionRate' => trans('social.completion_rate'),
            'engagementRate' => trans('social.engagement_rate'),
            'retention' => trans('social.retention'),
            'sources' => trans('social.sources'),
            'noAnalytics' => trans('social.no_analytics'),
            'publication' => trans('social.publication'),
            'reactions' => trans('social.reactions'),
            'comments' => trans('social.comments'),
            'shares' => trans('social.share'),
        ];
    }
}
