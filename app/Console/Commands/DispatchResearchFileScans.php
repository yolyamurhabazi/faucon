<?php

namespace App\Console\Commands;

use App\Jobs\ScanResearchFile;
use App\Models\ResearchFile;
use Illuminate\Console\Command;

class DispatchResearchFileScans extends Command
{
    protected $signature = 'research:scan-pending {--limit=100}';
    protected $description = 'Dispatch quarantined research files to the configured antivirus queue';

    public function handle(): int
    {
        if (empty(getFeaturesSettings('research_repository'))) return self::SUCCESS;
        if (empty(config('services.research.antivirus_binary'))) {
            $this->warn('RESEARCH_ANTIVIRUS_BINARY is not configured; files remain quarantined.');
            return self::SUCCESS;
        }
        $ids = ResearchFile::query()->whereIn('virus_scan_status', ['pending', 'failed'])->oldest('id')->limit(max(1, min(1000, (int) $this->option('limit'))))->pluck('id');
        foreach ($ids as $id) ScanResearchFile::dispatch((int) $id);
        $this->info(sprintf('Dispatched %d research file scan(s).', $ids->count()));
        return self::SUCCESS;
    }
}
