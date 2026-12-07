<?php

namespace App\Console\Commands;

use App\Models\ResearchSavedSearch;
use App\Services\Research\Contracts\ResearchSearchEngine;
use App\Services\Research\ResearchNotificationService;
use Illuminate\Console\Command;
use Illuminate\Http\Request;

class ProcessResearchAlerts extends Command
{
    protected $signature = 'research:process-alerts {--limit=500}';
    protected $description = 'Notify users when new public records match their saved research searches';

    public function handle(ResearchSearchEngine $engine, ResearchNotificationService $notifications): int
    {
        if (empty(getFeaturesSettings('research_repository'))) return self::SUCCESS;
        $processed = 0;
        ResearchSavedSearch::query()->where('alerts_enabled', true)->with('user')->oldest('id')
            ->limit(max(1, min(5000, (int) $this->option('limit'))))->get()->each(function (ResearchSavedSearch $saved) use ($engine, $notifications, &$processed) {
                if (!$saved->user) return;
                $since = $saved->last_notified_at ?: $saved->created_at;
                $request = Request::create('/research', 'GET', array_filter((array) $saved->filters, fn ($value) => is_scalar($value)));
                $count = $engine->query($request, (int) $saved->user_id)->reorder()->where('published_at', '>', $since)->count();
                if ($count > 0) {
                    $filters = array_filter((array) $saved->filters, fn ($value) => is_scalar($value) && $value !== '');
                    $notifications->notify(
                        (int) $saved->user_id,
                        trans('research.notification_alert_title'),
                        trans('research.notification_alert_body', ['count' => $count, 'name' => $saved->name]),
                        ['action_url' => url('/research') . (!empty($filters) ? '?' . http_build_query($filters) : '')]
                    );
                }
                $saved->update(['last_notified_at' => now()]); $processed++;
            });
        $this->info(sprintf('Processed %d saved research alert(s).', $processed));
        return self::SUCCESS;
    }
}
