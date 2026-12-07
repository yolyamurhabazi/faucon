<?php

namespace App\Services\Professional;

use App\Models\ProfessionalStory;
use App\Models\ProfessionalStoryView;
use App\User;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;

class ProfessionalStoryService
{
    public function __construct(private ProfessionalAccessService $access) {}

    public function active(?User $viewer): Builder
    {
        $query = ProfessionalStory::query()->with('author.professionalProfile')
            ->where('status', 'published')->where('expires_at', '>', now());

        if (!$viewer) {
            return $query->where('visibility', 'public')->latest();
        }

        $blocked = $this->access->blockedUserIds($viewer->id);
        if ($blocked) $query->whereNotIn('author_id', $blocked);
        $connected = DB::table('professional_connections')->where('status', 'accepted')
            ->where(fn ($connection) => $connection->where('requester_id', $viewer->id)->orWhere('addressee_id', $viewer->id))
            ->get()->map(fn ($connection) => (int) ((int) $connection->requester_id === $viewer->id ? $connection->addressee_id : $connection->requester_id))
            ->all();

        return $query->where(fn ($visibility) => $visibility->where('visibility', 'public')
            ->orWhere('author_id', $viewer->id)
            ->orWhere(fn ($connections) => $connections->where('visibility', 'connections')->whereIn('author_id', $connected)))
            ->latest();
    }

    public function store(User $author, UploadedFile $file, array $data): ProfessionalStory
    {
        $mime = (string) ($file->getMimeType() ?: $file->getClientMimeType());
        $mediaType = str_starts_with($mime, 'image/') ? 'image' : (str_starts_with($mime, 'video/') ? 'video' : null);
        if (!$mediaType) throw ValidationException::withMessages(['media' => trans('social.invalid_story_media')]);

        $disk = config('filesystems.social_upload_disk', 'social');
        $extension = strtolower($file->guessExtension() ?: $file->getClientOriginalExtension() ?: 'bin');
        $path = 'stories/'.now()->format('Y/m').'/'.$author->id.'/'.Str::uuid().'.'.$extension;
        if (!Storage::disk($disk)->putFileAs(dirname($path), $file, basename($path))) {
            throw ValidationException::withMessages(['media' => trans('social.upload_failed')]);
        }

        try {
            return ProfessionalStory::query()->create([
                'author_id' => $author->id,
                'caption' => $data['caption'] ?? null,
                'media_type' => $mediaType,
                'disk' => $disk,
                'path' => $path,
                'mime_type' => $mime,
                'size_bytes' => $file->getSize(),
                'visibility' => $data['visibility'],
                'status' => 'published',
                'expires_at' => now()->addDay(),
            ])->load('author.professionalProfile');
        } catch (\Throwable $exception) {
            Storage::disk($disk)->delete($path);
            throw $exception;
        }
    }

    public function canView(?User $viewer, ProfessionalStory $story): bool
    {
        if ($story->status !== 'published' || !$story->expires_at || $story->expires_at->isPast()) return $viewer?->id === $story->author_id;
        if ($viewer && $this->access->usersAreBlocked($viewer->id, $story->author_id)) return false;
        if ($story->visibility === 'public' || $viewer?->id === $story->author_id) return true;
        if (!$viewer || $story->visibility !== 'connections') return false;

        return DB::table('professional_connections')->where('status', 'accepted')
            ->where(fn ($query) => $query
                ->where(fn ($pair) => $pair->where('requester_id', $viewer->id)->where('addressee_id', $story->author_id))
                ->orWhere(fn ($pair) => $pair->where('requester_id', $story->author_id)->where('addressee_id', $viewer->id)))
            ->exists();
    }

    public function recordView(ProfessionalStory $story, Request $request): bool
    {
        $identity = auth('web')->check()
            ? 'user:'.auth('web')->id()
            : 'visitor:'.($request->input('visitor_id') ?: $request->ip().'|'.substr((string) $request->userAgent(), 0, 200));
        $hash = hash_hmac('sha256', $identity, (string) config('app.key'));

        return DB::transaction(function () use ($story, $hash) {
            $view = ProfessionalStoryView::query()->firstOrCreate(
                ['story_id' => $story->id, 'visitor_hash' => $hash],
                ['user_id' => auth('web')->id(), 'viewed_at' => now()]
            );
            if ($view->wasRecentlyCreated) $story->update(['views_count' => $story->views()->count()]);
            return $view->wasRecentlyCreated;
        });
    }
}
