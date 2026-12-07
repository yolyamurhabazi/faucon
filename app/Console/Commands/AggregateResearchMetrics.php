<?php

namespace App\Console\Commands;

use App\Models\ResearchMetricAggregate;
use App\Models\ResearchMetricEvent;
use Carbon\CarbonImmutable;
use Illuminate\Console\Command;
use Throwable;

class AggregateResearchMetrics extends Command
{
    protected $signature = 'research:aggregate-metrics {--date= : Date to aggregate (YYYY-MM-DD), defaults to yesterday}';
    protected $description = 'Aggregate transparent repository metrics into daily total and unique counts';

    public function handle(): int
    {
        if (empty(getFeaturesSettings('research_repository'))) return self::SUCCESS;
        try {
            $date = $this->option('date')
                ? CarbonImmutable::createFromFormat('!Y-m-d', (string) $this->option('date'))
                : CarbonImmutable::yesterday();
        } catch (Throwable) {
            $this->error('The --date option must use YYYY-MM-DD.');
            return self::INVALID;
        }

        $rows = ResearchMetricEvent::query()
            ->where('occurred_at', '>=', $date->startOfDay())
            ->where('occurred_at', '<', $date->addDay()->startOfDay())
            ->selectRaw('research_record_id, event_type, COUNT(*) as total_count, COUNT(DISTINCT visitor_hash) as unique_count')
            ->groupBy('research_record_id', 'event_type')->get();

        foreach ($rows as $row) {
            ResearchMetricAggregate::query()->updateOrCreate([
                'research_record_id' => $row->research_record_id,
                'metric_date' => $date->toDateString(),
                'metric_type' => $row->event_type,
            ], [
                'total_count' => (int) $row->total_count,
                'unique_count' => (int) $row->unique_count,
            ]);
        }

        $this->info(sprintf('Aggregated %d metric groups for %s.', $rows->count(), $date->toDateString()));
        return self::SUCCESS;
    }
}
