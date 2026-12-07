<?php

namespace App\Jobs;

use App\Models\ProfessionalPostMedia;
use App\Services\Professional\ProfessionalSettingsService;
use App\Services\Professional\SocialEventService;
use Illuminate\Bus\Queueable;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Bus\Dispatchable;
use Illuminate\Queue\InteractsWithQueue;
use Illuminate\Queue\SerializesModels;
use Illuminate\Support\Facades\Storage;
use Symfony\Component\Process\Process;

class ScanProfessionalMedia implements ShouldQueue
{
    use Dispatchable, InteractsWithQueue, Queueable, SerializesModels;

    public int $tries = 3;
    public int $timeout = 900;

    public function __construct(public int $mediaId) {}

    public function handle(SocialEventService $events, ProfessionalSettingsService $settings): void
    {
        $media = ProfessionalPostMedia::query()->with('post')->find($this->mediaId);
        if (!$media || $media->status !== 'scanning') return;
        $temporary = null;
        try {
            $path = $this->localPath($media, $temporary);
            $actualMime = (new \finfo(FILEINFO_MIME_TYPE))->file($path) ?: $media->mime_type;
            $this->assertMime($media->type, $actualMime);
            $clam = config('services.social.clamdscan_binary');
            if ($clam && is_file($clam)) {
                $scan = new Process([$clam, '--no-summary', $path]);
                $scan->setTimeout(600)->run();
                if (!$scan->isSuccessful()) throw new \RuntimeException('Antivirus scan rejected the media.');
            } elseif (config('services.social.require_antivirus')) {
                throw new \RuntimeException('Antivirus scanner is required but not configured.');
            }
            $updates = ['mime_type' => $actualMime, 'checksum' => hash_file('sha256', $path), 'processing_error' => null];
            if ($media->type === 'image') {
                $size = @getimagesize($path);
                $updates += ['width' => $size[0] ?? null, 'height' => $size[1] ?? null, 'orientation' => !empty($size[0]) && $size[1] > $size[0] ? 'portrait' : 'landscape'];
            }
            if ($media->type === 'video' && class_exists(\getID3::class)) {
                $info = (new \getID3())->analyze($path);
                $duration = (int) ceil((float) ($info['playtime_seconds'] ?? 0));
                $maximum = (int) $settings->get('social.max_video_duration_minutes', 60) * 60;
                if ($duration > $maximum) throw new \RuntimeException('Video exceeds the configured duration.');
                $updates += ['duration_seconds' => $duration, 'width' => data_get($info, 'video.resolution_x'), 'height' => data_get($info, 'video.resolution_y')];
            }
            if ($media->type === 'video' && config('services.social.ffmpeg_binary')) {
                $media->update($updates + ['status' => 'processing']);
                ProcessProfessionalVideo::dispatch($media->id)->onQueue('media-transcode');
            } else {
                $media->update($updates + ['status' => 'ready']);
                if (!$media->post->media()->whereIn('status', ['scanning', 'processing'])->exists()) $media->post->update(['media_status' => 'ready']);
                $events->record('MediaProcessingUpdated', $media->post, $media->post->author_id, $media->post->visibility, ['post_public_id' => $media->post->public_id, 'media_public_id' => $media->public_id, 'status' => 'ready']);
            }
        } finally {
            if ($temporary && is_file($temporary)) @unlink($temporary);
        }
    }

    public function failed(\Throwable $exception): void
    {
        $media = ProfessionalPostMedia::query()->with('post')->find($this->mediaId);
        $media?->update(['status' => 'failed', 'processing_error' => mb_substr($exception->getMessage(), 0, 2000)]);
        $media?->post?->update(['media_status' => 'failed']);
    }

    private function localPath(ProfessionalPostMedia $media, ?string &$temporary): string
    {
        if (config('filesystems.disks.'.$media->disk.'.driver') === 'local') return Storage::disk($media->disk)->path($media->path);
        $temporary = tempnam(sys_get_temp_dir(), 'social-scan-');
        $input = Storage::disk($media->disk)->readStream($media->path);
        $output = fopen($temporary, 'wb');
        stream_copy_to_stream($input, $output);
        fclose($input); fclose($output);
        return $temporary;
    }

    private function assertMime(string $type, string $mime): void
    {
        $valid = match ($type) {
            'image' => str_starts_with($mime, 'image/') && in_array($mime, ['image/jpeg','image/png','image/webp','image/gif'], true),
            'video' => str_starts_with($mime, 'video/') && in_array($mime, ['video/mp4','video/quicktime','video/webm','video/x-matroska'], true),
            'document' => in_array($mime, ['application/pdf','application/msword','application/vnd.openxmlformats-officedocument.wordprocessingml.document','application/vnd.ms-powerpoint','application/vnd.openxmlformats-officedocument.presentationml.presentation','application/zip'], true),
            default => false,
        };
        if (!$valid) throw new \RuntimeException('The detected MIME type is not allowed.');
    }
}
