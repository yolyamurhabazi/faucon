<?php

namespace App\Services\Research;

use App\Jobs\ScanResearchFile;
use App\Models\ResearchFile;
use App\Models\ResearchRecord;
use App\Models\ResearchVersion;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use RuntimeException;

class ResearchFileService
{
    public function __construct(private ResearchSettingsService $settings)
    {
    }

    public function store(ResearchRecord $record, ResearchVersion $version, UploadedFile $upload, string $role, string $access = 'inherit', $embargoUntil = null): ResearchFile
    {
        $fileLimit = (int) $this->settings->get('max_files_per_version', 20);
        if ($fileLimit > 0 && $version->files()->count() >= $fileLimit) {
            throw ValidationException::withMessages(['file' => trans('research.file_quota_reached')]);
        }
        $extension = strtolower((string) $upload->getClientOriginalExtension());
        $mime = (string) $upload->getMimeType();
        $maxBytes = (int) $this->settings->get('max_file_size_mb', 100) * 1024 * 1024;
        if (!$upload->isValid() || $upload->getSize() > $maxBytes) {
            throw ValidationException::withMessages(['file' => trans('research.file_invalid_or_too_large')]);
        }
        if ($role === 'primary' && !in_array($mime, (array) $this->settings->get('primary_mimes', ['application/pdf']), true)) {
            throw ValidationException::withMessages(['file' => trans('research.primary_file_must_be_pdf')]);
        }
        if ($role !== 'primary' && !in_array($extension, (array) $this->settings->get('supplementary_extensions', []), true)) {
            throw ValidationException::withMessages(['file' => trans('research.supplementary_file_not_allowed')]);
        }

        $checksum = hash_file('sha256', $upload->getRealPath());
        $duplicate = ResearchFile::withTrashed()->where('checksum_sha256', $checksum)
            ->whereHas('version', fn ($query) => $query->where('research_record_id', '!=', $record->id))->exists();
        $disk = config('modernization.storage.s3_new_uploads')
            ? (string) config('modernization.storage.research_disk', 'research_s3')
            : (string) $this->settings->get('disk', 'research_private');
        $path = $record->public_id . '/' . $version->version_number . '/' . Str::uuid() . '.' . $extension;
        $stream = fopen($upload->getRealPath(), 'rb');
        $stored = Storage::disk($disk)->put($path, $stream, ['visibility' => 'private']);
        if (is_resource($stream)) {
            fclose($stream);
        }
        if (!$stored) {
            throw new RuntimeException(trans('research.file_storage_failed'));
        }

        try {
            $file = ResearchFile::query()->create([
                'research_version_id' => $version->id,
                'role' => $role,
                'storage_disk' => $disk,
                'storage_path' => $path,
                'original_name' => mb_substr($upload->getClientOriginalName(), 0, 255),
                'mime_type' => $mime,
                'extension' => $extension,
                'size_bytes' => $upload->getSize(),
                'checksum_sha256' => $checksum,
                'access_level' => $access,
                'embargo_until' => $embargoUntil,
                'virus_scan_status' => $this->settings->get('require_antivirus', false) ? 'pending' : 'not_configured',
                'scan_message' => collect([
                    $this->settings->get('require_antivirus', false) ? trans('research.scan_pending') : trans('research.scan_not_configured'),
                    $duplicate ? trans('research.duplicate_checksum_detected') : null,
                ])->filter()->implode(' '),
            ]);
            if ($file->virus_scan_status === 'pending' && config('services.research.antivirus_binary')) {
                ScanResearchFile::dispatch($file->id);
            }
            return $file;
        } catch (\Throwable $exception) {
            Storage::disk($disk)->delete($path);
            throw $exception;
        }
    }
}
