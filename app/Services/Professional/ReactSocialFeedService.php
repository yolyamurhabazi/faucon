<?php

namespace App\Services\Professional;

use App\Models\ProfessionalProject;
use App\Models\ProfessionalSocialEvent;
use App\Models\ProfessionalStory;
use App\Models\Skill;
use App\Models\Startup;
use App\User;
use Illuminate\Http\Request;

class ReactSocialFeedService
{
    public function __construct(
        private ProfessionalFeedService $feed,
        private ProfessionalStoryService $stories,
        private SocialPostPresenter $posts,
        private SocialDiscoveryService $discovery,
    ) {}

    public function data(Request $request): array
    {
        // Capture the event cursor before querying the feed. Events created
        // afterwards are then picked up by incremental polling, while old
        // events are never replayed on the first client poll.
        $lastEventId = (int) ProfessionalSocialEvent::query()->max('id');
        $filters = validator($request->query(), [
            'tab' => 'nullable|in:for_you,following,latest,videos,drafts',
            'tag' => 'nullable|string|max:100',
            'skill' => 'nullable|string|max:100',
            'search' => 'nullable|string|max:200',
            'cursor' => 'nullable|string|max:500',
        ])->validate();
        $tab = $filters['tab'] ?? 'for_you';
        $viewer = auth('web')->user();
        $videos = $tab === 'videos';
        $continuation = !empty($filters['cursor']);
        abort_if($tab === 'drafts' && !$viewer, 401);
        abort_if($videos && empty(getFeaturesSettings('social_video')), 404);

        $paginator = $this->feed->query($viewer, $videos ? 'latest' : $tab, $videos, $filters)
            ->cursorPaginate($videos ? 8 : 10)
            ->withQueryString();

        $seed = implode('|', [$tab, (string) $request->query('cursor', 'first'), (string) $viewer?->id, app()->getLocale()]);

        return [
            'tab' => $tab,
            'lastEventId' => $lastEventId,
            'posts' => $paginator->getCollection()->map(fn ($post) => $this->posts->present($post, true))->values()->all(),
            'nextCursor' => $paginator->nextCursor()?->encode(),
            'hasMore' => $paginator->hasMorePages(),
            'discovery' => $continuation ? [] : $this->discovery->modules($viewer, $seed, 3)->values()->all(),
            'stories' => $continuation ? [] : $this->stories->active($viewer)->with('author.professionalProfile')->limit(24)->get()
                ->map(fn (ProfessionalStory $story) => $this->story($story, $viewer))->values()->all(),
            'publisherOptions' => $continuation ? [] : $this->publisherOptions($viewer),
            'skills' => $continuation ? [] : Skill::query()->where('active', true)->with('translations')->orderBy('slug')->limit(100)->get()
                ->map(fn (Skill $skill) => ['publicId' => $skill->public_id, 'title' => $skill->title])->values()->all(),
            'viewer' => $viewer ? ['name' => $viewer->full_name, 'avatar' => $viewer->getAvatar(44)] : null,
            'labels' => $this->labels(),
            'endpoints' => [
                'feed' => url('/network/feed/data'),
                'events' => url('/network/events'),
                'createPost' => url('/network/posts'),
                'login' => url('/login?redirect=%2F'),
            ],
        ];
    }

    public function post(string $publicId): array
    {
        $post = $this->feed->query(auth('web')->user(), 'latest')->where('professional_posts.public_id', $publicId)->firstOrFail();
        return $this->posts->present($post, true);
    }

    public function detail(string $publicId): array
    {
        $viewer = auth('web')->user();

        return [
            'post' => $this->post($publicId),
            'viewer' => $viewer ? ['name' => $viewer->full_name, 'avatar' => $viewer->getAvatar(44)] : null,
            'labels' => $this->labels(),
            'loginUrl' => url('/login?redirect='.urlencode('/network/posts/'.$publicId)),
        ];
    }

    public function similar(string $publicId, int $limit = 6): array
    {
        $viewer = auth('web')->user();
        $source = $this->feed->query($viewer, 'latest')
            ->where('professional_posts.public_id', $publicId)
            ->firstOrFail();
        $source->loadMissing(['skills:id', 'hashtags:id']);
        $skillIds = $source->skills->pluck('id');
        $hashtagIds = $source->hashtags->pluck('id');

        $query = $this->feed->query($viewer, 'latest')
            ->where('professional_posts.id', '!=', $source->id)
            ->where(function ($similar) use ($source, $skillIds, $hashtagIds) {
                $similar->where('professional_posts.author_id', $source->author_id);
                if ($skillIds->isNotEmpty()) {
                    $similar->orWhereHas('skills', fn ($skills) => $skills->whereIn('skills.id', $skillIds));
                }
                if ($hashtagIds->isNotEmpty()) {
                    $similar->orWhereHas('hashtags', fn ($hashtags) => $hashtags->whereIn('professional_hashtags.id', $hashtagIds));
                }
            });

        $posts = $query->limit(max(1, min($limit, 12)))->get();
        if ($posts->isEmpty()) {
            $posts = $this->feed->query($viewer, 'latest')
                ->where('professional_posts.id', '!=', $source->id)
                ->limit(max(1, min($limit, 12)))
                ->get();
        }

        return $posts->map(fn ($post) => $this->posts->present($post))->values()->all();
    }

    private function publisherOptions(?User $user): array
    {
        if (!$user) return [];
        $startups = Startup::query()->where(fn ($query) => $query->where('owner_id', $user->id)
            ->orWhereHas('members', fn ($members) => $members->where('users.id', $user->id)->where('startup_members.status', 'active')))
            ->orderBy('name')->get()->map(fn ($item) => ['type' => 'startup', 'publicId' => $item->public_id, 'label' => $item->name]);
        $projects = ProfessionalProject::query()->where(fn ($query) => $query->where('owner_id', $user->id)
            ->orWhereHas('members', fn ($members) => $members->where('users.id', $user->id)->where('project_members.status', 'active')))
            ->orderBy('title')->get()->map(fn ($item) => ['type' => 'project', 'publicId' => $item->public_id, 'label' => $item->title]);
        return $startups->concat($projects)->values()->all();
    }

    private function story(ProfessionalStory $story, ?User $viewer): array
    {
        return [
            'publicId' => $story->public_id, 'caption' => $story->caption, 'mediaType' => $story->media_type,
            'mediaUrl' => url('/network/stories/'.$story->public_id.'/media'), 'views' => (int) $story->views_count,
            'expiresAt' => $story->expires_at?->toIso8601String(),
            'author' => ['name' => $story->author->full_name, 'avatar' => url($story->author->getAvatar())],
            'owner' => $viewer && (int) $viewer->id === (int) $story->author_id,
        ];
    }

    private function labels(): array
    {
        return [
            'forYou' => trans('social.for_you'), 'following' => trans('social.following'), 'latest' => trans('social.latest'),
            'videos' => trans('social.videos'), 'drafts' => trans('social.drafts'), 'publish' => trans('social.publish'),
            'shareSomething' => trans('social.share_something'), 'media' => trans('social.media'), 'poll' => trans('social.poll'),
            'link' => trans('social.link'), 'public' => trans('social.public'), 'connections' => trans('social.connections'),
            'private' => trans('social.private'), 'like' => trans('social.like'), 'comment' => trans('social.comment'),
            'share' => trans('social.share'), 'save' => trans('social.save'), 'saved' => trans('social.saved'),
            'loadMore' => trans('social.load_more'), 'noPosts' => trans('social.no_posts'), 'writeComment' => trans('social.write_comment'),
            'send' => trans('public.send'), 'report' => trans('social.report'), 'delete' => trans('public.delete'),
            'processing' => trans('social.processing_media'), 'failed' => trans('social.media_failed'),
            'edit' => trans('social.edit'), 'actions' => trans('react.actions'), 'close' => trans('react.close'),
            'error' => trans('react.error'), 'login' => trans('react.login'), 'viewAll' => trans('react.view_all'),
            'signInToPublish' => trans('social.sign_in_to_publish'), 'publication' => trans('social.publication'),
            'confirmDelete' => trans('react.confirm_delete_publication'), 'confirmReport' => trans('react.confirm_report_publication'),
            'editPublication' => trans('react.edit_publication'), 'selectedFiles' => trans('react.selected_files'),
            'reply' => trans('social.reply'), 'reactions' => trans('social.reactions'),
            'celebrate' => trans('social.celebrate'), 'support' => trans('social.support'), 'insightful' => trans('social.insightful'),
            'follow' => trans('social.follow'), 'followingAction' => trans('social.following_action'),
            'hidePost' => trans('social.hide_post'), 'blockUser' => trans('social.block_user'),
            'copyLink' => trans('social.copy_link'), 'copied' => trans('social.copied'), 'repost' => trans('social.repost'),
            'shareExternal' => trans('social.share_external'), 'moreLikeThis' => trans('social.show_more_like_this'),
            'lessLikeThis' => trans('social.show_less_like_this'), 'reportReason' => trans('social.report_reason'),
            'originalPublication' => trans('social.original_publication'), 'cancel' => trans('public.cancel'),
            'confirmBlock' => trans('ui.block_confirm'),
            'sharePublication' => trans('social.share_publication'), 'shareWith' => trans('social.share_with'),
            'nativeShare' => trans('social.native_share'), 'shareWhatsApp' => trans('social.share_whatsapp'),
            'shareFacebook' => trans('social.share_facebook'), 'shareLinkedIn' => trans('social.share_linkedin'),
            'shareX' => trans('social.share_x'), 'shareEmail' => trans('social.share_email'),
            'linkCopied' => trans('social.link_copied'), 'copyFailed' => trans('social.copy_failed'),
            'shareFailed' => trans('social.share_failed'), 'shared' => trans('social.shared'),
            'viewSimilarPosts' => trans('social.view_similar_posts'), 'similarPosts' => trans('social.similar_posts'),
            'similarPostsHint' => trans('social.similar_posts_hint'), 'noSimilarPosts' => trans('social.no_similar_posts'),
            'openPublication' => trans('social.open_publication'), 'loading' => trans('social.loading'),
            'reportSpam' => trans('social.report_spam'), 'reportHarassment' => trans('social.report_harassment'),
            'reportDangerousLink' => trans('social.report_dangerous_link'), 'reportFraud' => trans('social.report_fraud'),
            'reportIllegal' => trans('social.report_illegal'), 'reportOther' => trans('social.report_other'),
            'reportDetails' => trans('social.report_details'),
        ];
    }
}
