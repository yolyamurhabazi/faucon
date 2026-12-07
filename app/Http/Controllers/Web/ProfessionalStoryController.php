<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Requests\Social\StoreProfessionalStoryRequest;
use App\Models\ProfessionalStory;
use App\Services\Professional\ProfessionalStoryService;
use App\Services\Professional\SocialEventService;
use App\Services\Professional\SocialIdempotencyService;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Storage;

class ProfessionalStoryController extends Controller
{
    public function store(StoreProfessionalStoryRequest $request, ProfessionalStoryService $stories, SocialEventService $events, SocialIdempotencyService $idempotency)
    {
        $this->enabled();
        $result = $idempotency->run(auth('web')->user(), $request->header('Idempotency-Key'), 'story.create', function () use ($request, $stories, $events) {
            $story = $stories->store(auth('web')->user(), $request->file('media'), $request->validated());
            $events->record('StoryPublished', $story, auth('web')->id(), $story->visibility, ['story_public_id' => $story->public_id]);
            return ['public_id' => $story->public_id];
        });
        $story = ProfessionalStory::query()->with('author.professionalProfile')->where('public_id', $result['public_id'])->firstOrFail();
        if (!$request->expectsJson() && !$request->ajax()) return redirect('/');

        return response()->json($this->envelope(
            ['story' => $this->payload($story)],
            ['story' => (string) view('design_1.web.network.partials.story', compact('story'))],
            [],
            trans('social.story_published')
        ), 201);
    }

    public function show(string $publicId, ProfessionalStoryService $stories)
    {
        $this->enabled();
        $story = ProfessionalStory::query()->with('author.professionalProfile')->where('public_id', $publicId)->firstOrFail();
        abort_unless($stories->canView(auth('web')->user(), $story), 404);
        return response()->json($this->envelope(['story' => $this->payload($story)]));
    }

    public function view(Request $request, string $publicId, ProfessionalStoryService $stories)
    {
        $this->enabled();
        $data = $request->validate(['visitor_id' => ['nullable', 'string', 'max:100', 'regex:/\A[A-Za-z0-9._:-]+\z/']]);
        $story = ProfessionalStory::query()->where('public_id', $publicId)->firstOrFail();
        abort_unless($stories->canView(auth('web')->user(), $story), 404);
        $counted = $stories->recordView($story, $request->merge($data));
        return response()->json($this->envelope(['counted' => $counted, 'views_count' => $story->fresh()->views_count]));
    }

    public function media(string $publicId, ProfessionalStoryService $stories)
    {
        $this->enabled();
        $story = ProfessionalStory::query()->where('public_id', $publicId)->firstOrFail();
        abort_unless($stories->canView(auth('web')->user(), $story), 404);
        abort_unless(Storage::disk($story->disk)->exists($story->path), 404);
        $headers = [
            'Content-Type' => $story->mime_type,
            'Cache-Control' => $story->visibility === 'public' ? 'public, max-age=3600' : 'private, no-store',
            'Accept-Ranges' => 'bytes',
        ];
        if (config('filesystems.disks.'.$story->disk.'.driver') === 'local') return response()->file(Storage::disk($story->disk)->path($story->path), $headers);
        return redirect(Storage::disk($story->disk)->temporaryUrl($story->path, now()->addMinutes(10)));
    }

    public function destroy(Request $request, string $publicId, SocialEventService $events)
    {
        $this->enabled();
        $story = ProfessionalStory::query()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('delete', $story);
        $story->delete();
        $events->record('StoryRemoved', $story, auth('web')->id(), $story->visibility, ['story_public_id' => $story->public_id]);
        if (!$request->expectsJson() && !$request->ajax()) return redirect('/');
        return response()->json($this->envelope(['removed' => true], [], [], trans('social.story_removed')));
    }

    private function payload(ProfessionalStory $story): array
    {
        return [
            'public_id' => $story->public_id,
            'caption' => $story->caption,
            'media_type' => $story->media_type,
            'media_url' => url('/network/stories/'.$story->public_id.'/media'),
            'visibility' => $story->visibility,
            'views_count' => (int) $story->views_count,
            'expires_at' => $story->expires_at?->toIso8601String(),
            'author' => ['name' => $story->author->full_name, 'avatar' => url($story->author->getAvatar())],
            'owner' => auth('web')->check() && (int) auth('web')->id() === (int) $story->author_id,
        ];
    }

    private function enabled(): void
    {
        abort_if(empty(getFeaturesSettings('professional_network')) || empty(getFeaturesSettings('social_feed_v2')), 404);
    }

    private function envelope($data = [], array $html = [], array $meta = [], ?string $message = null): array
    {
        return ['success' => true, 'data' => $data, 'html' => (object) $html, 'meta' => (object) $meta, 'message' => $message];
    }
}
