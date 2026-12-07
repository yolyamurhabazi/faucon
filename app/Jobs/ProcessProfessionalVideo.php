<?php

namespace App\Jobs;

use App\Models\ProfessionalPostMedia;
use App\Services\Professional\SocialEventService;
use Illuminate\Bus\Queueable;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Bus\Dispatchable;
use Illuminate\Queue\InteractsWithQueue;
use Illuminate\Queue\SerializesModels;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Symfony\Component\Process\Process;

class ProcessProfessionalVideo implements ShouldQueue
{
    use Dispatchable, InteractsWithQueue, Queueable, SerializesModels;
    public int $tries = 3; public int $timeout = 3600;
    public function __construct(public int $mediaId) {}

    public function handle(SocialEventService $events): void
    {
        $media = ProfessionalPostMedia::query()->with('post')->find($this->mediaId);
        if (!$media || $media->type !== 'video') return;
        $ffmpeg = config('services.social.ffmpeg_binary');
        if (!$ffmpeg || !is_file($ffmpeg)) { $media->update(['status' => 'ready', 'processing_error' => trans('social.ffmpeg_missing')]); $media->post?->update(['media_status' => 'ready']); return; }
        $driver = config('filesystems.disks.'.$media->disk.'.driver');
        $temporaryRoot = null;
        try {
            if ($driver === 'local') {
                $input = Storage::disk($media->disk)->path($media->path);
                $outputRoot = Storage::disk($media->disk)->path(dirname($media->path).'/'.$media->public_id);
            } else {
                $temporaryRoot = rtrim(sys_get_temp_dir(), DIRECTORY_SEPARATOR).DIRECTORY_SEPARATOR.'social-hls-'.Str::uuid();
                if (!mkdir($temporaryRoot, 0700, true) && !is_dir($temporaryRoot)) throw new \RuntimeException('Unable to create transcoding workspace.');
                $input = $temporaryRoot.DIRECTORY_SEPARATOR.'source';
                $source = Storage::disk($media->disk)->readStream($media->path); $target = fopen($input, 'wb');
                stream_copy_to_stream($source, $target); fclose($source); fclose($target);
                $outputRoot = $temporaryRoot.DIRECTORY_SEPARATOR.'hls';
            }
            if (!is_dir($outputRoot) && !mkdir($outputRoot, 0700, true) && !is_dir($outputRoot)) throw new \RuntimeException('Unable to create HLS output directory.');
            $remoteBase = dirname($media->path).'/'.$media->public_id;
            $variants = []; $sourceHeight = (int) ($media->height ?: 1080); $sourceWidth = (int) ($media->width ?: 1920);
            foreach ([360 => 800, 720 => 2800, 1080 => 5000] as $height => $bitrate) {
                if ($height > $sourceHeight) continue;
                $playlistName = $height.'p.m3u8'; $playlistLocal = $outputRoot.DIRECTORY_SEPARATOR.$playlistName; $segmentPattern = $outputRoot.DIRECTORY_SEPARATOR.$height.'p_%04d.ts';
                $process = new Process([$ffmpeg, '-y', '-i', $input, '-vf', 'scale=-2:'.$height, '-c:v', 'libx264', '-preset', 'veryfast', '-b:v', $bitrate.'k', '-c:a', 'aac', '-b:a', '128k', '-hls_time', '6', '-hls_playlist_type', 'vod', '-hls_segment_filename', $segmentPattern, $playlistLocal]);
                $process->setTimeout(3300)->run(); if (!$process->isSuccessful()) throw new \RuntimeException($process->getErrorOutput());
                $width = max(2, (int) (round(($height * $sourceWidth / max(1, $sourceHeight)) / 2) * 2));
                $variants[] = ['height' => $height, 'width' => $width, 'bandwidth' => $bitrate * 1000, 'path' => $remoteBase.'/'.$playlistName];
            }
            if (!$variants) throw new \RuntimeException('No compatible HLS rendition.');
            $master = "#EXTM3U\n"; foreach ($variants as $variant) $master .= '#EXT-X-STREAM-INF:BANDWIDTH='.$variant['bandwidth'].',RESOLUTION='.$variant['width'].'x'.$variant['height']."\n".basename($variant['path'])."\n";
            file_put_contents($outputRoot.DIRECTORY_SEPARATOR.'master.m3u8', $master);
            $posterLocal = $outputRoot.DIRECTORY_SEPARATOR.'poster.jpg';
            $poster = new Process([$ffmpeg, '-y', '-ss', '1', '-i', $input, '-frames:v', '1', '-q:v', '3', $posterLocal]); $poster->setTimeout(120)->run();
            if ($driver !== 'local') {
                foreach (glob($outputRoot.DIRECTORY_SEPARATOR.'*') ?: [] as $asset) {
                    $stream = fopen($asset, 'rb'); Storage::disk($media->disk)->put($remoteBase.'/'.basename($asset), $stream); fclose($stream);
                }
            }
            $masterPath = $remoteBase.'/master.m3u8'; $posterPath = Storage::disk($media->disk)->exists($remoteBase.'/poster.jpg') ? $remoteBase.'/poster.jpg' : null;
            $media->update(['status' => 'ready', 'hls_path' => $masterPath, 'poster_path' => $posterPath, 'variants' => $variants, 'processing_error' => null]);
            if (!$media->post->media()->whereIn('status', ['scanning', 'processing'])->exists()) $media->post->update(['media_status' => 'ready']);
            $events->record('MediaProcessingUpdated', $media->post, $media->post->author_id, $media->post->visibility, ['post_public_id' => $media->post->public_id, 'media_public_id' => $media->public_id, 'status' => 'ready']);
        } finally {
            if ($temporaryRoot && is_dir($temporaryRoot)) $this->removeDirectory($temporaryRoot);
        }
    }

    public function failed(\Throwable $exception): void
    {
        $media = ProfessionalPostMedia::query()->with('post')->find($this->mediaId);
        $media?->update(['status' => 'failed', 'processing_error' => mb_substr($exception->getMessage(), 0, 2000)]);
        $media?->post?->update(['media_status' => 'failed']);
    }

    private function removeDirectory(string $directory): void
    {
        $items = scandir($directory) ?: [];
        foreach ($items as $item) {
            if ($item === '.' || $item === '..') continue;
            $path = $directory.DIRECTORY_SEPARATOR.$item;
            is_dir($path) ? $this->removeDirectory($path) : @unlink($path);
        }
        @rmdir($directory);
    }
}
