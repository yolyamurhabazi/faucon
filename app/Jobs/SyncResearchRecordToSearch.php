<?php

namespace App\Jobs;

use App\Models\ResearchRecord;
use App\Services\Research\ResearchSearchIndexService;
use Illuminate\Bus\Queueable;
use Illuminate\Contracts\Queue\ShouldQueue;
use Illuminate\Foundation\Bus\Dispatchable;
use Illuminate\Queue\InteractsWithQueue;
use Illuminate\Queue\Middleware\WithoutOverlapping;
use Illuminate\Queue\SerializesModels;

class SyncResearchRecordToSearch implements ShouldQueue
{
    use Dispatchable, InteractsWithQueue, Queueable, SerializesModels;

    public int $tries = 3;
    public array $backoff = [30, 120, 600];
    public bool $afterCommit = true;

    public function __construct(public int $recordId, public string $publicId)
    {
        $this->onQueue(config('modernization.queues.search', 'search'));
    }

    public function handle(ResearchSearchIndexService $index): void
    {
        if (!$index->available()) {
            return;
        }

        $record = ResearchRecord::withTrashed()->find($this->recordId);
        if (!$record || $record->trashed()) {
            $index->delete($this->publicId);
            return;
        }

        $index->index($record);
    }

    public function middleware(): array
    {
        return [(new WithoutOverlapping('research-search:'.$this->recordId))->expireAfter(900)];
    }
}
