<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Requests\Social\StoreProfessionalCommentRequest;
use App\Http\Requests\Social\SocialAnalyticsRequest;
use App\Http\Requests\Social\StoreSocialPostRequest;
use App\Models\ProfessionalComment;
use App\Models\ProfessionalHashtag;
use App\Models\ProfessionalPollOption;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalPostMedia;
use App\Models\ProfessionalPostShare;
use App\Models\ProfessionalReaction;
use App\Models\ProfessionalReport;
use App\Models\ProfessionalSocialEvent;
use App\Models\ProfessionalSocialHealthDaily;
use App\Models\ProfessionalProject;
use App\Models\Startup;
use App\Models\Skill;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Professional\ProfessionalFeedService;
use App\Services\Professional\ProfessionalStoryService;
use App\Services\Professional\SocialDiscoveryService;
use App\Services\Professional\SocialEventService;
use App\Services\Professional\SocialIdempotencyService;
use App\Services\Professional\SocialGifService;
use App\Services\Professional\SocialMediaService;
use App\Services\Professional\SocialMetricsService;
use App\Services\Professional\SocialPostPresenter;
use App\Services\Professional\SocialAnalyticsService;
use App\Services\Professional\ReactSocialFeedService;
use App\Support\ReactModules;
use App\User;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;

class ProfessionalNetworkController extends Controller
{
    public function index(Request $request)
    {
        $this->enabled();
        $query = $request->only(['tab', 'tag', 'skill', 'search']);

        return redirect()->to('/' . ($query ? '?' . http_build_query($query) : ''));
    }

    public function videos()
    {
        $this->enabled();
        $this->videoEnabled();

        return redirect('/?tab=videos');
    }

    public function feed(Request $request, ProfessionalFeedService $feed, SocialDiscoveryService $discovery)
    {
        $this->enabled();
        $data = $request->validate(['tab' => 'nullable|in:for_you,following,latest,videos,drafts', 'cursor' => 'nullable|string|max:500', 'tag' => 'nullable|string|max:100', 'skill' => 'nullable|string|max:100', 'search' => 'nullable|string|max:200']);
        $tab = $data['tab'] ?? 'for_you'; $videos = $tab === 'videos';
        abort_if($tab === 'drafts' && !auth('web')->check(), 401);
        if ($videos) $this->videoEnabled();
        $viewer = auth('web')->user();
        $posts = $feed->query($viewer, $videos ? 'latest' : $tab, $videos, ['tag' => $data['tag'] ?? null, 'skill' => $data['skill'] ?? null, 'search' => $data['search'] ?? null])->cursorPaginate($videos ? 8 : 10);
        $feedSeed = $this->feedSeed($request, $tab);
        $discoveryBlocks = $discovery->modules($viewer, $feedSeed, 3);
        return response()->json($this->envelope([], ['posts' => (string) view('design_1.web.network.partials.posts', compact('posts', 'videos', 'discoveryBlocks', 'feedSeed'))], ['next_cursor' => $posts->nextCursor()?->encode(), 'has_more' => $posts->hasMorePages()]));
    }

    public function feedData(Request $request, ReactSocialFeedService $feed)
    {
        $this->enabled();
        return response()->json($this->envelope($feed->data($request)));
    }

    public function showData(string $publicId, ReactSocialFeedService $feed)
    {
        $this->enabled();
        return response()->json($this->envelope(['post' => $feed->post($publicId)]));
    }

    public function similarData(string $publicId, ReactSocialFeedService $feed)
    {
        $this->enabled();

        return response()->json($this->envelope(['posts' => $feed->similar($publicId)]));
    }

    public function show(string $publicId, ProfessionalFeedService $feed, ReactSocialFeedService $reactFeed)
    {
        $this->enabled();
        $reactPostEnabled = ReactModules::enabled('react_home_feed') && request()->query('react') !== '0';

        if ($reactPostEnabled) {
            $reactPostData = $reactFeed->detail($publicId);

            return view('design_1.web.network.show', [
                'pageTitle' => Str::limit(strip_tags($reactPostData['post']['body'] ?: trans('social.publication')), 80),
                'post' => null,
                'reactPostEnabled' => true,
                'reactPostData' => $reactPostData,
            ]);
        }

        $post = $feed->query(auth('web')->user(), 'latest')->where('professional_posts.public_id', $publicId)->firstOrFail();

        return view('design_1.web.network.show', [
            'pageTitle' => Str::limit(strip_tags($post->body ?: trans('social.publication')), 80),
            'post' => $post,
            'reactPostEnabled' => false,
            'reactPostData' => null,
        ]);
    }

    public function store(StoreSocialPostRequest $request, SocialMediaService $media, SocialEventService $events, SocialIdempotencyService $idempotency, ProfessionalAuditService $audit)
    {
        $this->enabled(); $user = auth('web')->user();
        $result = $idempotency->run($user, $request->header('Idempotency-Key'), 'post.create', function () use ($request, $media, $events, $audit, $user) {
            $data = $request->validated(); [$publisherType, $publisherId] = $this->publisher($data, $user);
            $draft = ($data['lifecycle_status'] ?? null) === 'draft';
            $scheduled = !$draft && !empty($data['scheduled_at']);
            $lifecycle = $draft ? 'draft' : ($scheduled ? 'scheduled' : 'published');
            $post = ProfessionalPost::query()->create([
                'author_id' => $user->id, 'publisher_type' => $publisherType, 'publisher_id' => $publisherId,
                'body' => $data['body'] ?? null, 'post_type' => !empty($data['poll_options']) ? 'poll' : (!empty($data['link_url']) ? 'link' : 'post'),
                'visibility' => $data['visibility'], 'language' => strtolower($data['language'] ?? app()->getLocale()),
                'comments_enabled' => $data['comments_enabled'] ?? true, 'status' => $draft ? 'hidden' : 'published',
                'lifecycle_status' => $lifecycle, 'scheduled_at' => $scheduled ? $data['scheduled_at'] : null,
                'published_at' => $lifecycle === 'published' ? now() : null, 'last_activity_at' => now(),
            ]);
            $this->syncTextMetadata($post, (string) ($data['body'] ?? ''));
            $post->skills()->sync(Skill::query()->whereIn('public_id', $data['skill_ids'] ?? [])->pluck('id'));
            foreach (array_values($data['poll_options'] ?? []) as $position => $label) ProfessionalPollOption::query()->create(['post_id' => $post->id, 'label' => $label, 'position' => $position]);
            $media->storeUploads($post, $request->file('media', []), $data['alt_text'] ?? []);
            $media->storeLink($post, $data['link_url'] ?? null);
            $post = $post->fresh(); $audit->record('professional.post.created', $post, [], [], $user->id);
            $event = $draft ? 'PostDrafted' : ($scheduled ? 'PostScheduled' : 'PostPublished');
            $events->record($event, $post, $user->id, $lifecycle === 'published' ? $post->visibility : 'private', ['post_public_id' => $post->public_id]);
            return ['public_id' => $post->public_id];
        });
        $post = ProfessionalPost::query()->where('public_id', $result['public_id'])->with([
            'author.professionalProfile', 'publisher', 'media', 'hashtags', 'skills.translations', 'pollOptions',
            'repostOf.author.professionalProfile', 'repostOf.media',
            'comments' => fn ($query) => $query->whereNull('parent_id')->where('status', 'published')->latest()->withCount('reactions')->with(['user.professionalProfile', 'replies.user.professionalProfile']),
        ])->firstOrFail();
        $isPublished = $post->lifecycle_status === 'published';
        if (!$request->expectsJson() && !$request->ajax()) return $isPublished ? redirect('/network/posts/'.$post->public_id) : redirect($post->lifecycle_status === 'draft' ? '/?tab=drafts' : '/');
        return response()->json($this->envelope(
            ['post' => $this->postPayload($post)],
            ['post' => $isPublished ? (string) view('design_1.web.network.partials.post', compact('post')) : ''],
            [],
            $isPublished ? trans('social.published') : trans($post->lifecycle_status === 'draft' ? 'social.draft_saved' : 'social.scheduled_saved')
        ), 201);
    }

    public function publish(Request $request, string $publicId, SocialEventService $events, SocialIdempotencyService $idempotency)
    {
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.publish:'.$publicId, function () use ($publicId, $events) {
            $post = ProfessionalPost::query()->where('public_id', $publicId)->lockForUpdate()->firstOrFail();
            $this->authorize('update', $post); abort_unless($post->lifecycle_status === 'draft', 422);
            $post->update(['status' => 'published', 'lifecycle_status' => 'published', 'published_at' => now(), 'scheduled_at' => null, 'last_activity_at' => now()]);
            $events->record('PostPublished', $post, auth()->id(), $post->visibility, ['post_public_id' => $post->public_id]);
            return $this->envelope(['published' => true, 'url' => url('/network/posts/'.$post->public_id)], [], [], trans('social.published'));
        });
        if (!$request->expectsJson() && !$request->ajax()) return redirect('/network/posts/'.$publicId);
        return response()->json($result);
    }

    public function update(StoreSocialPostRequest $request, string $publicId, SocialEventService $events, SocialIdempotencyService $idempotency)
    {
        $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.update:'.$publicId, function () use ($request, $publicId, $events) {
            $post = ProfessionalPost::query()->where('public_id', $publicId)->lockForUpdate()->firstOrFail(); $this->authorize('update', $post);
            $data = $request->safe()->only(['body','visibility','language','comments_enabled']);
            $post->update($data + ['edited_at' => now(), 'last_activity_at' => now()]); $this->syncTextMetadata($post, (string) ($data['body'] ?? $post->body));
            if ($request->has('skill_ids')) $post->skills()->sync(Skill::query()->whereIn('public_id', $request->validated('skill_ids', []))->pluck('id'));
            $events->record('PostUpdated', $post, auth()->id(), $post->visibility, ['post_public_id' => $post->public_id]);
            return ['public_id' => $post->public_id];
        });
        $post = ProfessionalPost::query()->where('public_id', $publicId)->firstOrFail();
        return $this->mutationResponse(request(), $post, trans('social.updated'));
    }

    public function destroy(Request $request, string $publicId, SocialEventService $events, SocialIdempotencyService $idempotency)
    {
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.destroy:'.$publicId, function () use ($publicId, $events) {
            $post = ProfessionalPost::query()->where('public_id', $publicId)->lockForUpdate()->firstOrFail(); $this->authorize('delete', $post); $post->delete();
            $events->record('PostRemoved', $post, auth()->id(), $post->visibility, ['post_public_id' => $post->public_id]);
            return $this->envelope(['removed' => true], [], [], trans('social.removed'));
        });
        return $request->expectsJson() || $request->ajax() ? response()->json($result) : redirect('/');
    }

    public function react(Request $request, string $publicId, SocialEventService $events, SocialIdempotencyService $idempotency)
    {
        $post = $this->interactivePost($publicId); $type = $request->validate(['type' => 'required|in:like,celebrate,support,insightful'])['type'];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.react:'.$post->public_id, function () use ($post, $type, $events) {
            $active = DB::transaction(function () use ($post, $type) {
                $identity = ['user_id' => auth()->id(), 'reactable_type' => $post->getMorphClass(), 'reactable_id' => $post->id];
                $existing = ProfessionalReaction::query()->where($identity)->lockForUpdate()->first();
                if ($existing?->type === $type) { $existing->delete(); $active = false; } else { ProfessionalReaction::query()->updateOrCreate($identity, ['type' => $type]); $active = true; }
                $post->update(['reactions_count' => $post->reactions()->count(), 'last_activity_at' => now()]);
                return $active;
            });
            $post->refresh(); $events->record('ReactionChanged', $post, auth()->id(), $post->visibility, ['post_public_id' => $post->public_id, 'count' => $post->reactions_count]);
            return $this->envelope(['active' => $active, 'type' => $type, 'post' => $this->postPayload($post)], [], ['counts' => ['reactions' => $post->reactions_count, 'comments' => $post->comments_count, 'views' => $post->views_count, 'shares' => $post->shares_count]]);
        });
        if (!$request->expectsJson() && !$request->ajax()) return back();
        return response()->json($result);
    }

    public function comment(StoreProfessionalCommentRequest $request, string $publicId, SocialEventService $events, SocialIdempotencyService $idempotency, SocialPostPresenter $presenter)
    {
        $post = $this->interactivePost($publicId); abort_unless($post->comments_enabled, 403);
        $data = $request->validated();
        $parent = null;
        $parentIdentifier = $data['parent_id'] ?? $data['parent_public_id'] ?? null;
        if ($parentIdentifier) {
            $parent = ProfessionalComment::query()
                ->where(fn ($query) => $query->where('public_id', $parentIdentifier)->when(is_numeric($parentIdentifier), fn ($numeric) => $numeric->orWhere('id', (int) $parentIdentifier)))
                ->where('commentable_type', $post->getMorphClass())->where('commentable_id', $post->id)->firstOrFail();
            abort_if($parent->parent_id, 422);
        }
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.comment:'.$post->public_id, function () use ($post, $data, $parent, $events, $presenter) {
            $comment = $post->comments()->create(['user_id' => auth()->id(), 'body' => $data['body'] ?? '', 'gif_url' => $data['gif_url'] ?? null, 'parent_id' => $parent?->id, 'status' => 'published']);
            $post->update(['comments_count' => $post->comments()->where('status', 'published')->count(), 'last_activity_at' => now()]); $comment->load('user.professionalProfile');
            $commentHtml = (string) view('design_1.web.network.partials.comment', compact('comment', 'post'));
            $events->record('CommentCreated', $post, auth()->id(), $post->visibility, ['post_public_id' => $post->public_id, 'comment_id' => $comment->id, 'count' => $post->comments_count, 'html' => $commentHtml]);
            $comment->loadCount('reactions')->load(['user.professionalProfile', 'reactions', 'replies']);
            return $this->envelope(['comment' => $presenter->presentComment($comment)], ['comment' => $commentHtml], ['counts' => ['comments' => $post->comments_count]], trans('social.comment_added'));
        });
        if (!$request->expectsJson() && !$request->ajax()) return back();
        return response()->json($result, 201);
    }

    public function gifs(Request $request, SocialGifService $gifs)
    {
        $data = $request->validate(['q' => ['nullable', 'string', 'max:80']]);

        try {
            $result = $gifs->search($data['q'] ?? null);
        } catch (\Throwable $exception) {
            report($exception);
            return response()->json($this->envelope(['items' => [], 'configured' => true], [], [], trans('social.gif_unavailable')), 503);
        }

        return response()->json($this->envelope($result, [], [], $result['configured'] ? null : trans('social.gif_not_configured')));
    }

    public function reactComment(Request $request, string $commentPublicId, SocialIdempotencyService $idempotency)
    {
        $comment = ProfessionalComment::query()->with('commentable')
            ->where(fn ($query) => $query->where('public_id', $commentPublicId)->when(is_numeric($commentPublicId), fn ($numeric) => $numeric->orWhere('id', (int) $commentPublicId)))
            ->firstOrFail(); abort_unless($comment->commentable instanceof ProfessionalPost, 404); $this->authorize('interact', $comment->commentable);
        $type = $request->validate(['type' => 'required|in:like,celebrate,support,insightful'])['type']; $identity = ['user_id' => auth()->id(), 'reactable_type' => $comment->getMorphClass(), 'reactable_id' => $comment->id];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'comment.react:'.$comment->id, function () use ($comment, $identity, $type) {
            $existing = ProfessionalReaction::query()->where($identity)->lockForUpdate()->first(); if ($existing?->type === $type) $existing->delete(); else ProfessionalReaction::query()->updateOrCreate($identity, ['type' => $type]);
            return $this->envelope(['count' => $comment->reactions()->count(), 'active' => !$existing || $existing->type !== $type, 'type' => $type]);
        });
        return response()->json($result);
    }

    public function preference(Request $request, string $publicId, SocialIdempotencyService $idempotency)
    {
        $post = $this->interactivePost($publicId);
        abort_if((int) $post->author_id === (int) auth()->id(), 422);
        $preference = $request->validate(['preference' => 'required|in:interested,not_interested,hidden,clear'])['preference'];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.preference:'.$post->public_id.':'.$preference, function () use ($post, $preference) {
            $identity = ['user_id' => auth()->id(), 'post_id' => $post->id];
            if ($preference === 'clear') DB::table('professional_feed_preferences')->where($identity)->delete();
            else DB::table('professional_feed_preferences')->updateOrInsert($identity, ['preference' => $preference, 'created_at' => now(), 'updated_at' => now()]);
            return $this->envelope(['preference' => $preference === 'clear' ? null : $preference, 'removed_from_feed' => in_array($preference, ['hidden', 'not_interested'], true)]);
        });
        return $request->expectsJson() || $request->ajax() ? response()->json($result) : back();
    }

    public function bookmark(Request $request, string $publicId, SocialIdempotencyService $idempotency)
    {
        $post = $this->interactivePost($publicId); $identity = ['user_id' => auth()->id(), 'bookmarkable_type' => $post->getMorphClass(), 'bookmarkable_id' => $post->id];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.bookmark:'.$post->public_id, function () use ($identity) {
            $active = !DB::table('professional_bookmarks')->where($identity)->exists(); if ($active) DB::table('professional_bookmarks')->insert($identity + ['created_at' => now(), 'updated_at' => now()]); else DB::table('professional_bookmarks')->where($identity)->delete();
            return $this->envelope(['active' => $active]);
        });
        return $request->expectsJson() || $request->ajax() ? response()->json($result) : back();
    }

    public function share(Request $request, string $publicId, SocialEventService $events, SocialIdempotencyService $idempotency)
    {
        $post = $this->interactivePost($publicId); $data = $request->validate(['type' => 'nullable|in:share,copy,repost', 'destination' => 'nullable|in:native,copy,whatsapp,facebook,linkedin,x,email,internal', 'body' => 'nullable|string|max:5000']); $type = $data['type'] ?? 'share';
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.share:'.$post->public_id.':'.$type, function () use ($post, $data, $type, $events) {
            ProfessionalPostShare::query()->updateOrCreate(['post_id' => $post->id, 'user_id' => auth()->id(), 'type' => $type], ['destination' => $data['destination'] ?? null]);
            $repost = null; if ($type === 'repost') $repost = ProfessionalPost::query()->firstOrCreate(['author_id' => auth()->id(), 'repost_of_id' => $post->id], ['body' => $data['body'] ?? null, 'post_type' => 'post', 'visibility' => 'public', 'status' => 'published', 'lifecycle_status' => 'published', 'published_at' => now(), 'last_activity_at' => now()]);
            $post->update(['shares_count' => $post->shares()->count(), 'last_activity_at' => now()]); $events->record('PostCountersUpdated', $post, auth()->id(), $post->visibility, ['post_public_id' => $post->public_id, 'shares' => $post->shares_count]);
            return $this->envelope(['count' => $post->shares_count, 'repost_public_id' => $repost?->public_id], [], [], trans('social.shared'));
        });
        return response()->json($result);
    }

    public function vote(Request $request, string $publicId, SocialIdempotencyService $idempotency)
    {
        $post = $this->interactivePost($publicId); abort_unless($post->post_type === 'poll', 422); $optionId = $request->validate(['option_public_id' => 'required|uuid'])['option_public_id']; $option = $post->pollOptions()->where('public_id', $optionId)->firstOrFail();
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.vote:'.$post->public_id, function () use ($post, $option) {
            DB::table('professional_poll_votes')->updateOrInsert(['post_id' => $post->id, 'user_id' => auth()->id()], ['option_id' => $option->id, 'updated_at' => now(), 'created_at' => now()]);
            foreach ($post->pollOptions as $item) $item->update(['votes_count' => DB::table('professional_poll_votes')->where('option_id', $item->id)->count()]);
            return $this->envelope(['options' => $post->pollOptions()->get()->map(fn ($item) => ['public_id' => $item->public_id, 'votes' => $item->votes_count])]);
        });
        return response()->json($result);
    }

    public function report(Request $request, string $publicId, ProfessionalAuditService $audit, SocialIdempotencyService $idempotency)
    {
        $post = $this->interactivePost($publicId); abort_if($post->author_id === auth()->id(), 422); $data = $request->validate(['reason' => 'required|in:spam,harassment,dangerous_link,fraud,illegal,other', 'details' => 'nullable|string|max:5000']);
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'post.report:'.$post->public_id, function () use ($post, $data, $audit) {
            $report = ProfessionalReport::query()->firstOrCreate(['reporter_id' => auth()->id(), 'reportable_type' => $post->getMorphClass(), 'reportable_id' => $post->id, 'status' => 'open'], $data + ['risk_score' => in_array($data['reason'], ['dangerous_link','fraud','illegal'], true) ? 80 : 40]);
            $audit->record('professional.content.reported', $report);
            return $this->envelope([], [], [], trans('social.reported'));
        });
        return response()->json($result);
    }

    public function impression(Request $request, string $publicId, SocialMetricsService $metrics)
    {
        $post = $this->visiblePost($publicId); $data = $request->validate(['visible_ms' => 'nullable|integer|min:0|max:3600000', 'source' => 'nullable|in:feed,profile,startup,project,share,search,video', 'visitor_id' => ['nullable', 'string', 'max:100', 'regex:/\A[A-Za-z0-9._:-]+\z/']]); $created = $metrics->impression($post, $request, $data['visible_ms'] ?? 1000, $data['source'] ?? 'feed');
        return response()->json($this->envelope(['counted' => $created, 'counts' => ['views' => $post->fresh()->views_count]]));
    }

    public function videoProgress(Request $request, string $publicId, string $mediaPublicId, SocialMetricsService $metrics)
    {
        $post = $this->visiblePost($publicId); $media = $post->media()->where('public_id', $mediaPublicId)->where('type', 'video')->firstOrFail(); $data = $request->validate(['session_id' => 'required|uuid', 'watched_seconds' => 'required|integer|min:0|max:86400', 'duration_seconds' => 'required|integer|min:0|max:86400', 'completion_percent' => 'required|integer|min:0|max:100', 'milestones' => 'nullable|array', 'source' => 'nullable|string|max:40', 'visitor_id' => ['nullable', 'string', 'max:100', 'regex:/\A[A-Za-z0-9._:-]+\z/']]);
        $view = $metrics->videoProgress($post, $media, $request, $data); return response()->json($this->envelope(['session_id' => $view->session_id]));
    }

    public function events(Request $request, ProfessionalFeedService $feed, ProfessionalStoryService $stories)
    {
        $this->enabled(); $after = (int) $request->validate(['after' => 'nullable|integer|min:0'])['after'] ?? 0; $viewer = auth('web')->user();
        $candidates = ProfessionalSocialEvent::query()->with('subject')->where('id', '>', $after)->oldest()->limit(500)->get();
        $cursor = (int) ($candidates->last()?->id ?: $after);
        $items = $candidates
            ->filter(function ($event) use ($viewer, $feed, $stories) {
                if ($event->visibility === 'public') return true;
                if (!$viewer) return false;
                if ((int) $event->actor_id === (int) $viewer->id) return true;
                if ($event->subject instanceof ProfessionalPost) return $feed->canView($viewer, $event->subject);
                if ($event->subject instanceof \App\Models\ProfessionalStory) return $stories->canView($viewer, $event->subject);
                return false;
            })->take(100)->values();
        return response()->json($this->envelope($items->map(fn ($event) => ['id' => $event->id, 'type' => $event->event_type, 'payload' => $event->payload, 'created_at' => $event->created_at?->toIso8601String()]), [], ['last_event_id' => $cursor]));
    }

    public function health(Request $request)
    {
        $this->enabled();
        $events = $request->validate(['events' => 'required|array|max:20', 'events.*' => 'required|in:ajax_error,websocket_connected,websocket_error,polling_fallback'])['events'];
        DB::transaction(function () use ($events) {
            $health = ProfessionalSocialHealthDaily::query()->where('date', now()->toDateString())->lockForUpdate()->first();
            if (!$health) $health = ProfessionalSocialHealthDaily::query()->create(['date' => now()->toDateString()]);
            $columns = ['ajax_error' => 'ajax_errors', 'websocket_connected' => 'websocket_connections', 'websocket_error' => 'websocket_errors', 'polling_fallback' => 'polling_fallbacks'];
            foreach (array_count_values($events) as $event => $count) $health->increment($columns[$event], min(20, $count));
        });
        return response()->json($this->envelope(['accepted' => count($events)]));
    }

    public function media(Request $request, ProfessionalFeedService $feed, string $publicId, ?string $asset = null)
    {
        $media = ProfessionalPostMedia::query()->with('post')->where('public_id', $publicId)->firstOrFail(); abort_unless($media->status === 'ready' && $feed->canView(auth('web')->user(), $media->post), 404); $asset ??= 'original';
        $path = match ($asset) { 'original' => $media->path, 'master.m3u8' => $media->hls_path, 'poster.jpg' => $media->poster_path, default => preg_match('/^[A-Za-z0-9_.-]+$/', $asset) && $media->hls_path ? dirname($media->hls_path).'/'.$asset : null };
        abort_unless($path && Storage::disk($media->disk)->exists($path), 404); $mime = match (pathinfo($path, PATHINFO_EXTENSION)) { 'm3u8' => 'application/vnd.apple.mpegurl', 'ts' => 'video/mp2t', 'jpg','jpeg' => 'image/jpeg', 'png' => 'image/png', 'webp' => 'image/webp', default => ($asset === 'original' ? $media->mime_type : 'application/octet-stream') };
        $headers = ['Content-Type' => $mime, 'Accept-Ranges' => 'bytes', 'Cache-Control' => $media->post->visibility === 'public' ? 'public, max-age=3600' : 'private, no-store'];
        if (config('filesystems.disks.'.$media->disk.'.driver') === 'local') return response()->file(Storage::disk($media->disk)->path($path), $headers);
        return redirect(Storage::disk($media->disk)->temporaryUrl($path, now()->addMinutes(10)));
    }

    public function analytics(SocialAnalyticsRequest $request, SocialAnalyticsService $analytics)
    {
        $this->enabled();
        $this->authorize('panel_professional_social_analytics');
        if (ReactModules::enabled('react_social_analytics') && $request->query('react') !== '0') {
            $query = $request->only(['from', 'to', 'page']);
            return redirect('/panel/professional/social-analytics-v2'.($query ? '?'.http_build_query($query) : ''));
        }
        $snapshot = $analytics->forUser(
            (int) $request->user()->id,
            $request->validated('from'),
            $request->validated('to'),
            (int) $request->validated('page', 1),
        );

        $snapshot['posts']->withQueryString();

        return view('design_1.panel.professional.social_analytics', $snapshot + [
            'pageTitle' => trans('social.analytics'),
        ]);
    }

    private function interactivePost(string $publicId): ProfessionalPost { $post = ProfessionalPost::query()->where('public_id', $publicId)->firstOrFail(); $this->authorize('interact', $post); return $post; }
    private function visiblePost(string $publicId): ProfessionalPost { $post = ProfessionalPost::query()->where('public_id', $publicId)->firstOrFail(); $this->authorize('view', $post); return $post; }
    private function enabled(): void { abort_if(empty(getFeaturesSettings('professional_network')) || empty(getFeaturesSettings('social_feed_v2')), 404); }
    private function videoEnabled(): void { abort_if(empty(getFeaturesSettings('social_video')), 404); }
    private function publisher(array $data, User $user): array
    {
        if (empty($data['publisher_type']) || empty($data['publisher_public_id'])) return [null, null];
        if ($data['publisher_type'] === 'startup') { $item = Startup::query()->where('public_id', $data['publisher_public_id'])->firstOrFail(); abort_unless($item->owner_id === $user->id || $item->members()->where('users.id', $user->id)->wherePivot('status','active')->exists(), 403); return [$item->getMorphClass(), $item->id]; }
        $item = ProfessionalProject::query()->where('public_id', $data['publisher_public_id'])->firstOrFail(); abort_unless($item->owner_id === $user->id || $item->members()->where('users.id', $user->id)->wherePivot('status','active')->exists(), 403); return [$item->getMorphClass(), $item->id];
    }
    private function publisherOptions(?User $user): array
    {
        if (!$user) return [];
        $startups = Startup::query()->where('owner_id', $user->id)->orWhereHas('members', fn ($q) => $q->where('users.id', $user->id)->where('startup_members.status', 'active'))->orderBy('name')->get()->map(fn ($item) => ['type' => 'startup', 'public_id' => $item->public_id, 'label' => $item->name]);
        $projects = ProfessionalProject::query()->where('owner_id', $user->id)->orWhereHas('members', fn ($q) => $q->where('users.id', $user->id)->where('project_members.status', 'active'))->orderBy('title')->get()->map(fn ($item) => ['type' => 'project', 'public_id' => $item->public_id, 'label' => $item->title]);
        return $startups->concat($projects)->values()->all();
    }
    private function skills() { return Skill::query()->where('active', true)->with('translations')->orderBy('slug')->limit(100)->get(); }
    private function feedSeed(Request $request, string $tab): string
    {
        return implode('|', [$tab, (string) $request->query('cursor', 'first'), (string) auth('web')->id(), app()->getLocale()]);
    }
    private function syncTextMetadata(ProfessionalPost $post, string $body): void
    {
        preg_match_all('/#([\pL\pN_]{2,100})/u', $body, $tags); $ids = [];
        foreach (array_unique($tags[1] ?? []) as $label) { $slug = Str::slug($label); if (!$slug) continue; $tag = ProfessionalHashtag::query()->firstOrCreate(['slug' => $slug], ['label' => $label]); $ids[] = $tag->id; }
        $post->hashtags()->sync($ids); foreach ($post->hashtags as $tag) $tag->update(['uses_count' => $tag->posts()->count()]);
        preg_match_all('/@([A-Za-z0-9_.-]{2,100})/', $body, $mentions); $post->mentions()->sync(User::query()->whereIn('username', array_unique($mentions[1] ?? []))->pluck('id'));
    }
    private function mutationResponse(Request $request, ProfessionalPost $post, ?string $message = null) { if (!$request->expectsJson() && !$request->ajax()) return back(); return response()->json($this->envelope(['post' => $this->postPayload($post)], [], ['counts' => ['reactions' => $post->reactions_count, 'comments' => $post->comments_count, 'views' => $post->views_count, 'shares' => $post->shares_count]], $message)); }
    private function postPayload(ProfessionalPost $post): array { return ['public_id' => $post->public_id, 'body' => $post->body, 'visibility' => $post->visibility, 'lifecycle_status' => $post->lifecycle_status, 'counts' => ['reactions' => $post->reactions_count, 'comments' => $post->comments_count, 'views' => $post->views_count, 'shares' => $post->shares_count], 'url' => url('/network/posts/'.$post->public_id)]; }
    private function envelope($data = [], array $html = [], array $meta = [], ?string $message = null): array { return ['success' => true, 'data' => $data, 'html' => (object) $html, 'meta' => (object) $meta, 'message' => $message]; }
}
