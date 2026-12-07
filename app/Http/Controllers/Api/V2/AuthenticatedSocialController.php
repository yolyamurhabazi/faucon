<?php

namespace App\Http\Controllers\Api\V2;

use App\Http\Controllers\Controller;
use App\Http\Requests\Social\StoreSocialPostRequest;
use App\Models\ProfessionalComment;
use App\Models\ProfessionalHashtag;
use App\Models\ProfessionalMediaUpload;
use App\Models\ProfessionalPollOption;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalPostShare;
use App\Models\ProfessionalProject;
use App\Models\ProfessionalReaction;
use App\Models\ProfessionalReport;
use App\Models\Startup;
use App\Models\Skill;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Professional\ProfessionalFeedService;
use App\Services\Professional\SocialEventService;
use App\Services\Professional\SocialIdempotencyService;
use App\Services\Professional\SocialMediaService;
use App\Services\Professional\SocialMetricsService;
use App\Services\Professional\SocialMultipartUploadService;
use App\Services\Professional\SocialPostPresenter;
use App\User;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Str;

class AuthenticatedSocialController extends Controller
{
    public function store(StoreSocialPostRequest $request, SocialMediaService $media, SocialEventService $events, SocialIdempotencyService $idempotency, SocialPostPresenter $presenter, ProfessionalAuditService $audit)
    {
        $this->enabled();
        $user = $this->user();
        $result = $idempotency->run($user, $request->header('Idempotency-Key'), 'api.post.create', function () use ($request, $media, $events, $audit, $user) {
            $data = $request->validated();
            $draft = ($data['lifecycle_status'] ?? null) === 'draft';
            $scheduled = !$draft && !empty($data['scheduled_at']);
            $lifecycle = $draft ? 'draft' : ($scheduled ? 'scheduled' : 'published');
            [$publisherType, $publisherId] = $this->publisher($data, $user);
            $post = ProfessionalPost::query()->create([
                'author_id' => $user->id,
                'publisher_type' => $publisherType, 'publisher_id' => $publisherId,
                'body' => $data['body'] ?? null,
                'post_type' => !empty($data['poll_options']) ? 'poll' : (!empty($data['link_url']) ? 'link' : 'post'),
                'visibility' => $data['visibility'],
                'language' => strtolower($data['language'] ?? app()->getLocale()),
                'comments_enabled' => $data['comments_enabled'] ?? true,
                'status' => $draft ? 'hidden' : 'published',
                'lifecycle_status' => $lifecycle,
                'scheduled_at' => $scheduled ? $data['scheduled_at'] : null,
                'published_at' => $lifecycle === 'published' ? now() : null,
                'last_activity_at' => now(),
            ]);
            $this->syncTextMetadata($post, (string) ($data['body'] ?? ''));
            $post->skills()->sync(Skill::query()->whereIn('public_id', $data['skill_ids'] ?? [])->pluck('id'));
            foreach (array_values($data['poll_options'] ?? []) as $position => $label) {
                ProfessionalPollOption::query()->create(['post_id' => $post->id, 'label' => $label, 'position' => $position]);
            }
            $media->storeUploads($post, $request->file('media', []), $data['alt_text'] ?? []);
            $media->attachCompletedUploads($post, $user->id, $data['upload_ids'] ?? [], $data['alt_text'] ?? []);
            $media->storeLink($post, $data['link_url'] ?? null);
            $audit->record('professional.post.created', $post, [], [], $user->id);
            $event = $draft ? 'PostDrafted' : ($scheduled ? 'PostScheduled' : 'PostPublished');
            $events->record($event, $post, $user->id, $lifecycle === 'published' ? $post->visibility : 'private', ['post_public_id' => $post->public_id]);

            return ['public_id' => $post->public_id];
        });
        $post = ProfessionalPost::query()->where('public_id', $result['public_id'])->firstOrFail();

        return $this->success($presenter->present($post, true), 201);
    }

    public function update(Request $request, string $publicId, SocialEventService $events, SocialPostPresenter $presenter)
    {
        $this->enabled();
        $post = $this->ownedPost($publicId);
        $data = $request->validate([
            'body' => 'sometimes|nullable|string|max:10000',
            'visibility' => 'sometimes|in:public,connections,members,private',
            'language' => 'sometimes|string|max:12',
            'comments_enabled' => 'sometimes|boolean', 'skill_ids' => 'sometimes|array|max:10', 'skill_ids.*' => 'uuid|distinct|exists:skills,public_id',
        ]);
        $skillIds = $data['skill_ids'] ?? null; unset($data['skill_ids']);
        $post->update($data + ['edited_at' => now(), 'last_activity_at' => now()]);
        if (array_key_exists('body', $data)) $this->syncTextMetadata($post, (string) $data['body']);
        if ($skillIds !== null) $post->skills()->sync(Skill::query()->whereIn('public_id', $skillIds)->pluck('id'));
        $events->record('PostUpdated', $post, $this->user()->id, $post->visibility, ['post_public_id' => $post->public_id]);

        return $this->success($presenter->present($post->fresh(), true));
    }

    public function destroy(string $publicId, SocialEventService $events)
    {
        $this->enabled();
        $post = $this->ownedPost($publicId);
        $events->record('PostRemoved', $post, $this->user()->id, $post->visibility, ['post_public_id' => $post->public_id]);
        $post->delete();

        return $this->success(['removed' => true]);
    }

    public function publish(string $publicId, SocialEventService $events)
    {
        $this->enabled(); $post = $this->ownedPost($publicId);
        abort_unless($post->lifecycle_status === 'draft', 422);
        $post->update(['status' => 'published', 'lifecycle_status' => 'published', 'published_at' => now(), 'scheduled_at' => null, 'last_activity_at' => now()]);
        $events->record('PostPublished', $post, $this->user()->id, $post->visibility, ['post_public_id' => $post->public_id]);
        return $this->success(app(SocialPostPresenter::class)->present($post->fresh(), true));
    }

    public function react(Request $request, string $publicId, SocialEventService $events)
    {
        $post = $this->interactivePost($publicId);
        $type = $request->validate(['type' => 'required|in:like,celebrate,support,insightful'])['type'];
        $active = DB::transaction(function () use ($post, $type) {
            $identity = ['user_id' => $this->user()->id, 'reactable_type' => $post->getMorphClass(), 'reactable_id' => $post->id];
            $existing = ProfessionalReaction::query()->where($identity)->lockForUpdate()->first();
            if ($existing?->type === $type) {
                $existing->delete();
                $active = false;
            } else {
                ProfessionalReaction::query()->updateOrCreate($identity, ['type' => $type]);
                $active = true;
            }
            $post->update(['reactions_count' => $post->reactions()->count(), 'last_activity_at' => now()]);
            return $active;
        });
        $post->refresh();
        $events->record('ReactionChanged', $post, $this->user()->id, $post->visibility, ['post_public_id' => $post->public_id, 'count' => $post->reactions_count]);

        return $this->success(['active' => $active, 'type' => $type, 'counts' => $this->counts($post)]);
    }

    public function comment(Request $request, string $publicId, SocialEventService $events)
    {
        $post = $this->interactivePost($publicId);
        abort_unless($post->comments_enabled, 403);
        $data = $request->validate(['body' => 'required|string|max:5000', 'parent_id' => 'nullable|integer|exists:professional_comments,id']);
        $parent = null;
        if (!empty($data['parent_id'])) {
            $parent = ProfessionalComment::query()->where('id', $data['parent_id'])->where('commentable_type', $post->getMorphClass())->where('commentable_id', $post->id)->firstOrFail();
            abort_if($parent->parent_id, 422, 'Replies are limited to two levels.');
        }
        $comment = $post->comments()->create(['user_id' => $this->user()->id, 'body' => $data['body'], 'parent_id' => $parent?->id, 'status' => 'published']);
        $post->update(['comments_count' => $post->comments()->where('status', 'published')->count(), 'last_activity_at' => now()]);
        $events->record('CommentCreated', $post, $this->user()->id, $post->visibility, ['post_public_id' => $post->public_id, 'comment_id' => $comment->id, 'count' => $post->comments_count]);

        return $this->success(['comment' => ['id' => $comment->id, 'body' => $comment->body, 'parent_id' => $comment->parent_id, 'created_at' => $comment->created_at?->toIso8601String()], 'counts' => $this->counts($post)], 201);
    }

    public function reactComment(Request $request, int $commentId)
    {
        $comment = ProfessionalComment::query()->with('commentable')->findOrFail($commentId);
        abort_unless($comment->commentable instanceof ProfessionalPost, 404);
        $this->authorize('interact', $comment->commentable);
        $type = $request->validate(['type' => 'required|in:like,celebrate,support,insightful'])['type'];
        $identity = ['user_id' => $this->user()->id, 'reactable_type' => $comment->getMorphClass(), 'reactable_id' => $comment->id];
        $existing = ProfessionalReaction::query()->where($identity)->first();
        if ($existing?->type === $type) $existing->delete(); else ProfessionalReaction::query()->updateOrCreate($identity, ['type' => $type]);

        return $this->success(['count' => $comment->reactions()->count(), 'active' => !$existing || $existing->type !== $type]);
    }

    public function bookmark(string $publicId)
    {
        $post = $this->interactivePost($publicId);
        $identity = ['user_id' => $this->user()->id, 'bookmarkable_type' => $post->getMorphClass(), 'bookmarkable_id' => $post->id];
        $active = !DB::table('professional_bookmarks')->where($identity)->exists();
        if ($active) DB::table('professional_bookmarks')->insert($identity + ['created_at' => now(), 'updated_at' => now()]); else DB::table('professional_bookmarks')->where($identity)->delete();

        return $this->success(['active' => $active]);
    }

    public function share(Request $request, string $publicId, SocialEventService $events)
    {
        $post = $this->interactivePost($publicId);
        $data = $request->validate(['type' => 'nullable|in:share,copy,repost', 'destination' => 'nullable|in:native,copy,whatsapp,facebook,linkedin,x,email,internal', 'body' => 'nullable|string|max:5000']);
        $type = $data['type'] ?? 'share';
        ProfessionalPostShare::query()->updateOrCreate(['post_id' => $post->id, 'user_id' => $this->user()->id, 'type' => $type], ['destination' => $data['destination'] ?? null]);
        $repost = null;
        if ($type === 'repost') {
            $repost = ProfessionalPost::query()->firstOrCreate(['author_id' => $this->user()->id, 'repost_of_id' => $post->id], ['body' => $data['body'] ?? null, 'post_type' => 'post', 'visibility' => 'public', 'status' => 'published', 'lifecycle_status' => 'published', 'published_at' => now(), 'last_activity_at' => now()]);
        }
        $post->update(['shares_count' => $post->shares()->count(), 'last_activity_at' => now()]);
        $events->record('PostCountersUpdated', $post, $this->user()->id, $post->visibility, ['post_public_id' => $post->public_id, 'shares' => $post->shares_count]);

        return $this->success(['count' => $post->shares_count, 'repost_public_id' => $repost?->public_id]);
    }

    public function vote(Request $request, string $publicId)
    {
        $post = $this->interactivePost($publicId);
        abort_unless($post->post_type === 'poll', 422);
        $option = $post->pollOptions()->where('public_id', $request->validate(['option_public_id' => 'required|uuid'])['option_public_id'])->firstOrFail();
        DB::transaction(function () use ($post, $option) {
            DB::table('professional_poll_votes')->updateOrInsert(['post_id' => $post->id, 'user_id' => $this->user()->id], ['option_id' => $option->id, 'updated_at' => now(), 'created_at' => now()]);
            foreach ($post->pollOptions as $item) $item->update(['votes_count' => DB::table('professional_poll_votes')->where('option_id', $item->id)->count()]);
        });

        return $this->success(['options' => $post->pollOptions()->get()->map(fn ($item) => ['public_id' => $item->public_id, 'votes_count' => (int) $item->votes_count])]);
    }

    public function report(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $post = $this->interactivePost($publicId);
        abort_if($post->author_id === $this->user()->id, 422);
        $data = $request->validate(['reason' => 'required|in:spam,harassment,dangerous_link,fraud,illegal,other', 'details' => 'nullable|string|max:5000']);
        $report = ProfessionalReport::query()->firstOrCreate([
            'reporter_id' => $this->user()->id, 'reportable_type' => $post->getMorphClass(), 'reportable_id' => $post->id, 'status' => 'open',
        ], $data + ['risk_score' => in_array($data['reason'], ['dangerous_link', 'fraud', 'illegal'], true) ? 80 : 40]);
        $audit->record('professional.content.reported', $report, [], ['reason' => $data['reason']], $this->user()->id);

        return $this->success(['report_public_id' => $report->public_id], 201);
    }

    public function impressions(Request $request, SocialMetricsService $metrics, ProfessionalFeedService $feed)
    {
        $items = $request->validate(['items' => 'required|array|max:100', 'items.*.post_public_id' => 'required|uuid', 'items.*.visible_ms' => 'nullable|integer|min:0|max:3600000', 'items.*.source' => 'nullable|in:feed,profile,startup,project,share,search,video'])['items'];
        $counted = 0;
        foreach ($items as $item) {
            $post = ProfessionalPost::query()->where('public_id', $item['post_public_id'])->first();
            if ($post && $feed->canView($this->user(), $post)) $counted += (int) $metrics->impression($post, $request, $item['visible_ms'] ?? 1000, $item['source'] ?? 'feed');
        }

        return $this->success(['received' => count($items), 'counted' => $counted]);
    }

    public function videoProgress(Request $request, SocialMetricsService $metrics, ProfessionalFeedService $feed)
    {
        $items = $request->validate([
            'items' => 'required|array|max:100', 'items.*.post_public_id' => 'required|uuid', 'items.*.media_public_id' => 'required|uuid',
            'items.*.session_id' => 'required|uuid', 'items.*.watched_seconds' => 'required|integer|min:0|max:86400',
            'items.*.duration_seconds' => 'required|integer|min:0|max:86400', 'items.*.completion_percent' => 'required|integer|min:0|max:100',
            'items.*.milestones' => 'nullable|array', 'items.*.source' => 'nullable|string|max:40',
        ])['items'];
        $accepted = 0;
        foreach ($items as $item) {
            $post = ProfessionalPost::query()->where('public_id', $item['post_public_id'])->first();
            if (!$post || !$feed->canView($this->user(), $post)) continue;
            $media = $post->media()->where('public_id', $item['media_public_id'])->where('type', 'video')->first();
            if ($media) { $metrics->videoProgress($post, $media, $request, $item); $accepted++; }
        }

        return $this->success(['received' => count($items), 'accepted' => $accepted]);
    }

    public function analytics(Request $request)
    {
        $data = $request->validate(['days' => 'nullable|integer|min:1|max:365']);
        $from = now()->subDays((int) ($data['days'] ?? 30))->startOfDay();
        $query = ProfessionalPost::query()->where('author_id', $this->user()->id);
        $postIds = (clone $query)->pluck('id');
        $daily = DB::table('professional_social_daily_aggregates')->whereIn('post_id', $postIds)->where('date', '>=', $from->toDateString())->orderBy('date')->get();

        return $this->success([
            'period' => ['from' => $from->toDateString(), 'to' => now()->toDateString()],
            'totals' => [
                'posts' => $query->count(),
                'impressions' => DB::table('professional_post_impressions')->whereIn('post_id', $postIds)->where('created_at', '>=', $from)->count(),
                'unique_reach' => DB::table('professional_post_impressions')->whereIn('post_id', $postIds)->where('created_at', '>=', $from)->distinct('visitor_hash')->count('visitor_hash'),
                'watch_seconds' => DB::table('professional_video_views')->whereIn('post_id', $postIds)->where('created_at', '>=', $from)->sum('watched_seconds'),
                'reactions' => ProfessionalPost::query()->whereIn('id', $postIds)->sum('reactions_count'),
                'comments' => ProfessionalPost::query()->whereIn('id', $postIds)->sum('comments_count'),
                'shares' => ProfessionalPost::query()->whereIn('id', $postIds)->sum('shares_count'),
            ],
            'daily' => $daily,
        ]);
    }

    public function createUpload(Request $request, SocialMultipartUploadService $uploads)
    {
        $this->enabled();
        $data = $request->validate(['filename' => 'required|string|max:255', 'mime_type' => 'required|string|max:120', 'size_bytes' => 'required|integer|min:1']);
        return $this->success($uploads->create($this->user(), $data), 201);
    }

    public function uploadStatus(string $publicId, SocialMultipartUploadService $uploads)
    {
        $upload = ProfessionalMediaUpload::query()->where('public_id', $publicId)->where('user_id', $this->user()->id)->firstOrFail();
        return $this->success($uploads->payload($upload));
    }

    public function uploadPart(Request $request, string $publicId, SocialMultipartUploadService $uploads)
    {
        $upload = ProfessionalMediaUpload::query()->where('public_id', $publicId)->where('user_id', $this->user()->id)->firstOrFail();
        $data = $request->validate(['part_number' => 'required|integer|min:1', 'chunk' => 'nullable|file|max:10241']);
        return $this->success($uploads->part($this->user(), $upload, (int) $data['part_number'], $request->file('chunk')));
    }

    public function completeUpload(Request $request, string $publicId, SocialMultipartUploadService $uploads)
    {
        $upload = ProfessionalMediaUpload::query()->where('public_id', $publicId)->where('user_id', $this->user()->id)->firstOrFail();
        $data = $request->validate(['parts' => 'nullable|array', 'parts.*.part_number' => 'required|integer|min:1', 'parts.*.etag' => 'required|string|max:255', 'checksum' => 'nullable|string|size:64']);
        return $this->success($uploads->complete($this->user(), $upload, $data['parts'] ?? [], $data['checksum'] ?? null));
    }

    public function abortUpload(string $publicId, SocialMultipartUploadService $uploads)
    {
        $upload = ProfessionalMediaUpload::query()->where('public_id', $publicId)->where('user_id', $this->user()->id)->firstOrFail();
        $uploads->abort($this->user(), $upload);
        return $this->success(['aborted' => true]);
    }

    private function enabled(): void
    {
        abort_if(empty(getFeaturesSettings('professional_network')) || empty(getFeaturesSettings('social_feed_v2')), 404);
    }

    private function ownedPost(string $publicId): ProfessionalPost
    {
        $post = ProfessionalPost::query()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('update', $post);
        return $post;
    }

    private function interactivePost(string $publicId): ProfessionalPost
    {
        $post = ProfessionalPost::query()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('interact', $post);
        return $post;
    }

    private function syncTextMetadata(ProfessionalPost $post, string $body): void
    {
        preg_match_all('/#([\pL\pN_]{2,100})/u', $body, $tags);
        $ids = [];
        foreach (array_unique($tags[1] ?? []) as $label) {
            $slug = Str::slug($label);
            if (!$slug) continue;
            $ids[] = ProfessionalHashtag::query()->firstOrCreate(['slug' => $slug], ['label' => $label])->id;
        }
        $post->hashtags()->sync($ids);
        preg_match_all('/@([A-Za-z0-9_.-]{2,100})/', $body, $mentions);
        $post->mentions()->sync(User::query()->whereIn('username', array_unique($mentions[1] ?? []))->pluck('id'));
    }

    private function publisher(array $data, User $user): array
    {
        if (empty($data['publisher_type']) || empty($data['publisher_public_id'])) return [null, null];
        if ($data['publisher_type'] === 'startup') {
            $item = Startup::query()->where('public_id', $data['publisher_public_id'])->firstOrFail();
            abort_unless($item->owner_id === $user->id || $item->members()->where('users.id', $user->id)->wherePivot('status', 'active')->exists(), 403);
            return [$item->getMorphClass(), $item->id];
        }
        $item = ProfessionalProject::query()->where('public_id', $data['publisher_public_id'])->firstOrFail();
        abort_unless($item->owner_id === $user->id || $item->members()->where('users.id', $user->id)->wherePivot('status', 'active')->exists(), 403);
        return [$item->getMorphClass(), $item->id];
    }

    private function counts(ProfessionalPost $post): array
    {
        return ['reactions' => (int) $post->reactions_count, 'comments' => (int) $post->comments_count, 'views' => (int) $post->views_count, 'shares' => (int) $post->shares_count];
    }

    private function user(): User
    {
        return auth('api')->user();
    }

    private function success($data, int $status = 200)
    {
        return response()->json(['success' => true, 'data' => $data, 'meta' => ['api_version' => 'v2']], $status);
    }
}
