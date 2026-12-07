<?php

namespace App\Console\Commands;

use App\Models\ResearchFile;
use Illuminate\Console\Command;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use RuntimeException;

class MigrateResearchFilesToDisk extends Command
{
    protected $signature = 'modernization:migrate-research-files
        {--from=research_private : Current disk}
        {--to=research_s3 : Destination disk}
        {--limit=100 : Maximum files per batch}
        {--commit : Copy, verify, and update references; sources are never deleted}';
    protected $description = 'Copy research files to another disk and update only checksum-verified references';

    public function handle(): int
    {
        $from = (string) $this->option('from');
        $to = (string) $this->option('to');
        $limit = max(1, min(1000, (int) $this->option('limit')));
        $commit = (bool) $this->option('commit');

        if ($from === $to || !config("filesystems.disks.{$from}") || !config("filesystems.disks.{$to}")) {
            $this->components->error('Source and destination must be different configured disks.');
            return self::FAILURE;
        }

        $files = ResearchFile::query()->where('storage_disk', $from)->oldest('id')->limit($limit)->get();
        if (!$commit) {
            $this->components->info("Dry run: {$files->count()} file(s) would be copied from {$from} to {$to}. Re-run with --commit after validating credentials.");
            return self::SUCCESS;
        }

        $migrated = 0;
        foreach ($files as $file) {
            try {
                $source = Storage::disk($from);
                $destination = Storage::disk($to);
                if (!$source->exists($file->storage_path)) {
                    throw new RuntimeException('Source object is missing.');
                }

                $sourceChecksum = $this->checksum($from, $file->storage_path);
                if ($file->checksum_sha256 && !hash_equals($file->checksum_sha256, $sourceChecksum)) {
                    throw new RuntimeException('Source checksum differs from the immutable database checksum.');
                }

                if (!$destination->exists($file->storage_path)) {
                    $stream = $source->readStream($file->storage_path);
                    try {
                        $destination->writeStream($file->storage_path, $stream, ['visibility' => 'private']);
                    } finally {
                        if (is_resource($stream)) fclose($stream);
                    }
                }

                $destinationChecksum = $this->checksum($to, $file->storage_path);
                if (!hash_equals($sourceChecksum, $destinationChecksum)) {
                    throw new RuntimeException('Destination checksum verification failed.');
                }

                DB::transaction(fn () => ResearchFile::query()
                    ->whereKey($file->id)
                    ->where('storage_disk', $from)
                    ->update(['storage_disk' => $to]));
                $migrated++;
            } catch (\Throwable $exception) {
                $this->components->error("File {$file->public_id} was not switched: {$exception->getMessage()}");
            }
        }

        $this->components->info("Migrated {$migrated}/{$files->count()} verified file(s). Source objects were retained for rollback.");
        return $migrated === $files->count() ? self::SUCCESS : self::FAILURE;
    }

    private function checksum(string $disk, string $path): string
    {
        $stream = Storage::disk($disk)->readStream($path);
        if (!is_resource($stream)) {
            throw new RuntimeException('Unable to open object stream.');
        }
        try {
            $hash = hash_init('sha256');
            hash_update_stream($hash, $stream);
            return hash_final($hash);
        } finally {
            fclose($stream);
        }
    }
}
