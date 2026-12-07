<?php

namespace App\Observers;

use App\Jobs\SyncResearchRecordToSearch;
use App\Models\ResearchRecord;

class ResearchSearchIndexObserver
{
    public function saved(ResearchRecord $record): void
    {
        if (!empty(getFeaturesSettings('search_engine_v2'))) {
            SyncResearchRecordToSearch::dispatch($record->id, $record->public_id);
        }
    }

    public function deleted(ResearchRecord $record): void
    {
        if (!empty(getFeaturesSettings('search_engine_v2'))) {
            SyncResearchRecordToSearch::dispatch($record->id, $record->public_id);
        }
    }
}
