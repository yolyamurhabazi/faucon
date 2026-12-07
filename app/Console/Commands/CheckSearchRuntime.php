<?php

namespace App\Console\Commands;

use App\Services\Research\ResearchSearchIndexService;
use Illuminate\Console\Command;
use Throwable;

class CheckSearchRuntime extends Command
{
    protected $signature = 'modernization:search-check {--force : Probe Meilisearch even while the feature is disabled}';
    protected $description = 'Validate Meilisearch health before activating search_engine_v2';

    public function handle(ResearchSearchIndexService $index): int
    {
        if (!$index->available() && !$this->option('force')) {
            $this->components->info('Meilisearch is disabled; MySQL remains the search source of truth.');
            return self::SUCCESS;
        }

        try {
            if (!$index->health()) {
                throw new \RuntimeException('The health endpoint did not report available.');
            }
            $this->components->info('Meilisearch is healthy and ready for mirror indexing.');
            return self::SUCCESS;
        } catch (Throwable $exception) {
            $this->components->error('Meilisearch is not ready: '.$exception->getMessage());
            return self::FAILURE;
        }
    }
}
