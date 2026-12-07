<?php

namespace App\Services\Professional;

use App\Models\ProfessionalMediaUpload;
use App\User;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;

class SocialMultipartUploadService
{
    private const PART_SIZE = 10485760;

    public function create(User $user, array $data): array
    {
        $this->validateDeclaredFile($data['mime_type'], (int) $data['size_bytes']);
        $disk = config('filesystems.social_upload_disk', 'social');
        $driver = config("filesystems.disks.{$disk}.driver");
        abort_unless(in_array($driver, ['local', 's3'], true), 503, 'Unsupported social upload disk.');
        $publicId = (string) Str::uuid();
        $extension = strtolower(pathinfo($data['filename'], PATHINFO_EXTENSION) ?: $this->extensionFor($data['mime_type']));
        $path = 'multipart/'.$publicId.'/original.'.$extension;
        $uploadId = null;
        if ($driver === 's3') {
            $adapter = Storage::disk($disk);
            $result = $adapter->getClient()->createMultipartUpload([
                'Bucket' => config("filesystems.disks.{$disk}.bucket"),
                'Key' => $path,
                'ContentType' => $data['mime_type'],
            ]);
            $uploadId = (string) $result['UploadId'];
        }
        $upload = ProfessionalMediaUpload::query()->create([
            'public_id' => $publicId, 'user_id' => $user->id, 'disk' => $disk, 'path' => $path, 'upload_id' => $uploadId,
            'original_name' => basename($data['filename']), 'mime_type' => $data['mime_type'], 'size_bytes' => (int) $data['size_bytes'],
            'part_size' => self::PART_SIZE, 'total_parts' => (int) ceil((int) $data['size_bytes'] / self::PART_SIZE),
            'parts' => [], 'status' => 'created', 'expires_at' => now()->addDay(),
        ]);

        return $this->payload($upload);
    }

    public function part(User $user, ProfessionalMediaUpload $upload, int $number, ?UploadedFile $chunk = null): array
    {
        $this->assertOwner($user, $upload);
        abort_if($upload->expires_at->isPast() || !in_array($upload->status, ['created', 'uploading'], true), 410);
        abort_unless($number >= 1 && $number <= $upload->total_parts, 422);
        $driver = config("filesystems.disks.{$upload->disk}.driver");
        if ($driver === 's3') {
            $client = Storage::disk($upload->disk)->getClient();
            $command = $client->getCommand('UploadPart', [
                'Bucket' => config("filesystems.disks.{$upload->disk}.bucket"), 'Key' => $upload->path,
                'UploadId' => $upload->upload_id, 'PartNumber' => $number,
            ]);
            $request = $client->createPresignedRequest($command, '+30 minutes');
            $upload->update(['status' => 'uploading']);
            return ['mode' => 'direct_s3', 'part_number' => $number, 'method' => 'PUT', 'url' => (string) $request->getUri(), 'headers' => ['Content-Type' => $upload->mime_type]];
        }
        if (!$chunk || !$chunk->isValid()) throw ValidationException::withMessages(['chunk' => trans('social.invalid_upload_chunk')]);
        if ($chunk->getSize() > $upload->part_size + 1024) throw ValidationException::withMessages(['chunk' => trans('social.invalid_upload_chunk')]);
        $partPath = 'multipart/'.$upload->public_id.'/parts/'.$number.'.part';
        Storage::disk($upload->disk)->putFileAs(dirname($partPath), $chunk, basename($partPath));
        $parts = collect($upload->parts ?: [])->reject(fn ($part) => (int) $part['part_number'] === $number)->push([
            'part_number' => $number, 'size' => $chunk->getSize(), 'etag' => hash_file('sha256', $chunk->getRealPath()),
        ])->sortBy('part_number')->values()->all();
        $upload->update(['status' => 'uploading', 'parts' => $parts]);

        return ['mode' => 'local_chunk', 'part_number' => $number, 'received' => true, 'uploaded_parts' => count($parts)];
    }

    public function complete(User $user, ProfessionalMediaUpload $upload, array $parts = [], ?string $checksum = null): array
    {
        $this->assertOwner($user, $upload);
        abort_if($upload->expires_at->isPast() || !in_array($upload->status, ['created', 'uploading'], true), 410);
        $driver = config("filesystems.disks.{$upload->disk}.driver");
        if ($driver === 's3') {
            $normalized = collect($parts)->map(fn ($part) => ['ETag' => $part['etag'], 'PartNumber' => (int) $part['part_number']])->sortBy('PartNumber')->values()->all();
            abort_unless(count($normalized) === $upload->total_parts, 422, trans('social.missing_upload_parts'));
            Storage::disk($upload->disk)->getClient()->completeMultipartUpload([
                'Bucket' => config("filesystems.disks.{$upload->disk}.bucket"), 'Key' => $upload->path,
                'UploadId' => $upload->upload_id, 'MultipartUpload' => ['Parts' => $normalized],
            ]);
        } else {
            $storedParts = collect($upload->parts ?: [])->keyBy(fn ($part) => (int) $part['part_number']);
            abort_unless($storedParts->count() === $upload->total_parts, 422, trans('social.missing_upload_parts'));
            Storage::disk($upload->disk)->makeDirectory(dirname($upload->path));
            $destination = fopen(Storage::disk($upload->disk)->path($upload->path), 'wb');
            if (!$destination) throw ValidationException::withMessages(['upload' => trans('social.upload_failed')]);
            try {
                for ($number = 1; $number <= $upload->total_parts; $number++) {
                    $sourcePath = Storage::disk($upload->disk)->path('multipart/'.$upload->public_id.'/parts/'.$number.'.part');
                    abort_unless(is_file($sourcePath), 422, trans('social.missing_upload_parts'));
                    $source = fopen($sourcePath, 'rb');
                    stream_copy_to_stream($source, $destination);
                    fclose($source);
                }
            } finally {
                fclose($destination);
            }
            Storage::disk($upload->disk)->deleteDirectory('multipart/'.$upload->public_id.'/parts');
            abort_unless((int) Storage::disk($upload->disk)->size($upload->path) === (int) $upload->size_bytes, 422, trans('social.invalid_upload_size'));
            $checksum = hash_file('sha256', Storage::disk($upload->disk)->path($upload->path));
        }
        $upload->update(['status' => 'completed', 'parts' => $parts ?: $upload->parts, 'checksum' => $checksum, 'expires_at' => now()->addDay()]);

        return $this->payload($upload->fresh());
    }

    public function abort(User $user, ProfessionalMediaUpload $upload): void
    {
        $this->assertOwner($user, $upload);
        if (config("filesystems.disks.{$upload->disk}.driver") === 's3' && $upload->upload_id) {
            Storage::disk($upload->disk)->getClient()->abortMultipartUpload([
                'Bucket' => config("filesystems.disks.{$upload->disk}.bucket"), 'Key' => $upload->path, 'UploadId' => $upload->upload_id,
            ]);
        } else {
            Storage::disk($upload->disk)->deleteDirectory('multipart/'.$upload->public_id);
        }
        $upload->update(['status' => 'aborted']);
    }

    public function payload(ProfessionalMediaUpload $upload): array
    {
        return [
            'public_id' => $upload->public_id, 'mode' => config("filesystems.disks.{$upload->disk}.driver") === 's3' ? 'direct_s3' : 'local_chunk',
            'status' => $upload->status, 'filename' => $upload->original_name, 'mime_type' => $upload->mime_type,
            'size_bytes' => (int) $upload->size_bytes, 'part_size' => (int) $upload->part_size, 'total_parts' => (int) $upload->total_parts,
            'uploaded_parts' => collect($upload->parts ?: [])->pluck('part_number')->map(fn ($number) => (int) $number)->values(),
            'expires_at' => $upload->expires_at?->toIso8601String(),
        ];
    }

    private function assertOwner(User $user, ProfessionalMediaUpload $upload): void
    {
        abort_unless($upload->user_id === $user->id, 404);
    }

    private function validateDeclaredFile(string $mime, int $bytes): void
    {
        $allowed = ['image/jpeg','image/png','image/webp','image/gif','video/mp4','video/quicktime','video/webm','application/pdf','application/msword','application/vnd.openxmlformats-officedocument.wordprocessingml.document','application/vnd.ms-powerpoint','application/vnd.openxmlformats-officedocument.presentationml.presentation'];
        if (!in_array(strtolower($mime), $allowed, true)) throw ValidationException::withMessages(['mime_type' => trans('social.invalid_media')]);
        $settings = app(ProfessionalSettingsService::class);
        $maximumMb = str_starts_with($mime, 'video/') ? (int) $settings->get('social.max_video_size_mb', 2048) : (str_starts_with($mime, 'image/') ? (int) $settings->get('social.max_image_size_mb', 10) : 100);
        if ($bytes < 1 || $bytes > $maximumMb * 1048576) throw ValidationException::withMessages(['size_bytes' => trans('social.invalid_upload_size')]);
    }

    private function extensionFor(string $mime): string
    {
        return ['image/jpeg' => 'jpg', 'image/png' => 'png', 'image/webp' => 'webp', 'image/gif' => 'gif', 'video/mp4' => 'mp4', 'video/quicktime' => 'mov', 'video/webm' => 'webm', 'application/pdf' => 'pdf'][$mime] ?? 'bin';
    }
}
