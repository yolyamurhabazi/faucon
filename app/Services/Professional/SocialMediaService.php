<?php

namespace App\Services\Professional;

use App\Jobs\ProcessProfessionalVideo;
use App\Jobs\ScanProfessionalMedia;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalPostMedia;
use App\Models\ProfessionalMediaUpload;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;

class SocialMediaService
{
    public function storeUploads(ProfessionalPost $post, array $files, array $altTexts = []): array
    {
        $created = [];
        foreach (array_values($files) as $index => $file) $created[] = $this->storeOne($post, $file, $index, $altTexts[$index] ?? null);
        if ($created) {
            $processing = collect($created)->contains(fn ($media) => in_array($media->status, ['scanning', 'processing'], true));
            $post->update(['media_status' => $processing ? 'processing' : 'ready']);
        }
        return $created;
    }

    public function attachCompletedUploads(ProfessionalPost $post, int $userId, array $publicIds, array $altTexts = []): array
    {
        if (!$publicIds) return [];
        $created = [];
        DB::transaction(function () use ($post, $userId, $publicIds, $altTexts, &$created) {
            $uploads = ProfessionalMediaUpload::query()->where('user_id', $userId)->whereIn('public_id', array_unique($publicIds))
                ->where('status', 'completed')->whereNull('post_id')->lockForUpdate()->get();
            if ($uploads->count() !== count(array_unique($publicIds))) {
                throw ValidationException::withMessages(['upload_ids' => trans('social.invalid_upload_session')]);
            }
            $baseOrder = $post->media()->count();
            foreach ($uploads as $index => $upload) {
                $extension = strtolower(pathinfo($upload->original_name, PATHINFO_EXTENSION) ?: 'bin');
                $target = now()->format('Y/m').'/'.$post->public_id.'/'.Str::uuid().'.'.$extension;
                if (!Storage::disk($upload->disk)->move($upload->path, $target)) {
                    throw ValidationException::withMessages(['upload_ids' => trans('social.upload_failed')]);
                }
                $type = str_starts_with($upload->mime_type, 'image/') ? 'image' : (str_starts_with($upload->mime_type, 'video/') ? 'video' : 'document');
                $item = ProfessionalPostMedia::query()->create([
                    'post_id' => $post->id, 'type' => $type, 'url' => '', 'disk' => $upload->disk, 'path' => $target,
                    'original_name' => $upload->original_name, 'mime_type' => $upload->mime_type, 'checksum' => $upload->checksum,
                    'size_bytes' => $upload->size_bytes, 'alt_text' => $altTexts[$index] ?? null, 'order' => $baseOrder + $index,
                    'status' => 'scanning',
                ]);
                $item->updateQuietly(['url' => url('/network/media/'.$item->public_id)]);
                $upload->update(['post_id' => $post->id, 'status' => 'attached']);
                ScanProfessionalMedia::dispatch($item->id)->onQueue('media-scan');
                $created[] = $item;
            }
        });
        if ($created) $post->update(['media_status' => 'processing']);
        return $created;
    }

    public function storeLink(ProfessionalPost $post, ?string $url): ?ProfessionalPostMedia
    {
        if (!$url) return null;
        $media = ProfessionalPostMedia::query()->create([
            'post_id' => $post->id, 'type' => 'link', 'url' => $url, 'disk' => 'social', 'path' => null,
            'original_name' => parse_url($url, PHP_URL_HOST), 'mime_type' => 'text/uri-list', 'size_bytes' => 0,
            'caption' => parse_url($url, PHP_URL_HOST), 'order' => $post->media()->count(), 'status' => 'ready',
        ]);
        $post->update(['media_status' => 'ready']);
        return $media;
    }

    private function storeOne(ProfessionalPost $post, UploadedFile $file, int $order, ?string $altText): ProfessionalPostMedia
    {
        $mime = (string) ($file->getMimeType() ?: $file->getClientMimeType());
        $type = str_starts_with($mime, 'image/') ? 'image' : (str_starts_with($mime, 'video/') ? 'video' : 'document');
        if (!in_array($type, ['image','video','document'], true)) throw ValidationException::withMessages(['media' => trans('social.invalid_media')]);
        $extension = strtolower($file->guessExtension() ?: $file->getClientOriginalExtension());
        $path = now()->format('Y/m') . '/' . $post->public_id . '/' . Str::uuid() . '.' . $extension;
        $disk = config('filesystems.social_upload_disk', 'social');
        $stored = Storage::disk($disk)->putFileAs(dirname($path), $file, basename($path));
        if (!$stored) throw ValidationException::withMessages(['media' => trans('social.upload_failed')]);

        try {
            $details = $this->details($file, $type);
            $media = ProfessionalPostMedia::query()->create([
                'post_id' => $post->id, 'type' => $type, 'url' => '', 'disk' => $disk, 'path' => $path,
                'original_name' => $file->getClientOriginalName(), 'mime_type' => $mime,
                'checksum' => hash_file('sha256', $file->getRealPath()), 'size_bytes' => $file->getSize(),
                'duration_seconds' => $details['duration'] ?? null, 'width' => $details['width'] ?? null, 'height' => $details['height'] ?? null,
                'orientation' => !empty($details['width']) && !empty($details['height']) ? ($details['height'] > $details['width'] ? 'portrait' : 'landscape') : null,
                'alt_text' => $altText, 'order' => $order,
                'status' => 'scanning',
            ]);
            $media->updateQuietly(['url' => url('/network/media/' . $media->public_id)]);
            ScanProfessionalMedia::dispatch($media->id)->onQueue('media-scan');
            return $media->fresh();
        } catch (\Throwable $exception) {
            Storage::disk($disk)->delete($path); throw $exception;
        }
    }

    private function details(UploadedFile $file, string $type): array
    {
        if ($type === 'image') {
            $size = @getimagesize($file->getRealPath());
            return ['width' => $size[0] ?? null, 'height' => $size[1] ?? null];
        }
        if ($type === 'video' && class_exists(\getID3::class)) {
            $info = (new \getID3())->analyze($file->getRealPath());
            $duration = (int) ceil((float) ($info['playtime_seconds'] ?? 0));
            $maximum = (int) app(ProfessionalSettingsService::class)->get('social.max_video_duration_minutes', 60) * 60;
            if ($duration > $maximum) throw ValidationException::withMessages(['media' => trans('social.video_too_long')]);
            return ['duration' => $duration, 'width' => data_get($info, 'video.resolution_x'), 'height' => data_get($info, 'video.resolution_y')];
        }
        return [];
    }
}
