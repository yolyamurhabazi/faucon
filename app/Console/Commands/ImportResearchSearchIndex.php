<?php

namespace App\Console\Commands;

use App\Models\ResearchRecord;
use App\Services\Research\ResearchSearchIndexService;
use Illuminate\Console\Command;

class ImportResearchSearchIndex extends Command
{
    protected $signature = 'modernization:search-import {--limit=1000 : Maximum public records to mirror}';
    protected $description = 'Mirror public research metadata into Meilisearch without changing MySQL';

    public function handle(ResearchSearchIndexService $index): int
    {
        if (!$index->available() || !$index->health()) {
            $this->components->error('Enable search_engine_v2, set SCOUT_DRIVER=meilisearch, and pass the health check first.');
            return self::FAILURE;
        }

        $limit = max(1, min(100000, (int) $this->option('limit')));
        $count = 0;
        ResearchRecord::query()
            ->publicCatalog()
            ->oldest('id')
            ->lazyById(100)
            ->take($limit)
            ->each(function (ResearchRecord $record) use ($index, &$count): void {
                $index->index($record);
                $count++;
            });

        $this->components->info("Mirrored {$count} public research record(s). MySQL remains unchanged.");
        return self::SUCCESS;
    }
}
