<?php

namespace App\Jobs;

use App\Models\ResearchFile;
use App\Services\Professional\ProfessionalAuditService;
use Illuminate\Bus\Queueable;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Contracts\Queue\ShouldBeUnique;
use Illuminate\Foundation\Bus\Dispatchable;
use Illuminate\Queue\InteractsWithQueue;
use Illuminate\Queue\SerializesModels;
use Illuminate\Support\Facades\Storage;
use Symfony\Component\Process\Process;
use Throwable;

class ScanResearchFile implements ShouldQueue, ShouldBeUnique
{
    use Dispatchable, InteractsWithQueue, Queueable, SerializesModels;

    public int $tries = 3;
    public int $timeout = 180;
    public int $uniqueFor = 600;

    public function __construct(public int $researchFileId)
    {
        $this->onQueue('research');
    }

    public function uniqueId(): string
    {
        return (string) $this->researchFileId;
    }

    public function handle(ProfessionalAuditService $audit): void
    {
        $file = ResearchFile::query()->find($this->researchFileId);
        if (!$file || $file->virus_scan_status === 'clean' || $file->virus_scan_status === 'infected') {
            return;
        }
        $binary = (string) config('services.research.antivirus_binary');
        if ($binary === '') {
            $file->update(['virus_scan_status' => 'pending', 'scan_message' => trans('research.scan_binary_missing')]);
            return;
        }

        try {
            $path = Storage::disk($file->storage_disk)->path($file->storage_path);
            $process = new Process([$binary, '--no-summary', $path]);
            $process->setTimeout(120); $process->run();
            $status = match ($process->getExitCode()) { 0 => 'clean', 1 => 'infected', default => 'failed' };
            $message = trim($process->getErrorOutput() ?: $process->getOutput());
            $file->update(['virus_scan_status' => $status, 'scan_message' => mb_substr($message ?: trans('research.scan_'.$status), 0, 2000)]);
            $audit->record('research.file.scanned', $file, ['virus_scan_status' => 'pending'], ['virus_scan_status' => $status]);
        } catch (Throwable $exception) {
            $file->update(['virus_scan_status' => 'failed', 'scan_message' => mb_substr($exception->getMessage(), 0, 2000)]);
            throw $exception;
        }
    }
}
