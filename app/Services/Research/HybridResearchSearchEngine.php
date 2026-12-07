<?php

namespace App\Services\Research;

use App\Services\Research\Contracts\ResearchSearchEngine;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Log;
use Throwable;

class HybridResearchSearchEngine implements ResearchSearchEngine
{
    public function __construct(
        private DatabaseResearchSearchEngine $database,
        private ResearchSearchIndexService $index,
    ) {
    }

    public function query(Request $request, ?int $viewerId = null): Builder
    {
        $term = trim((string) ($request->query('search') ?: $request->query('q')));
        if ($term === '' || !$this->index->available()) {
            return $this->database->query($request, $viewerId);
        }

        try {
            $ids = $this->index->searchIds($term);
            $parameters = $request->query();
            unset($parameters['search'], $parameters['q']);
            $filteredRequest = Request::create($request->path(), 'GET', $parameters);
            $filteredRequest->attributes->add($request->attributes->all());
            $filteredRequest->attributes->remove('catalog_force_newest');
            $query = $this->database->query($filteredRequest, $viewerId);

            if (!$ids) {
                return $query->whereRaw('1 = 0');
            }

            $order = collect($ids)->values()->map(fn ($id, $position) => 'WHEN ? THEN '.(int) $position)->implode(' ');

            return $query->whereIn('research_records.public_id', $ids)
                ->reorder()
                ->orderByRaw('CASE research_records.public_id '.$order.' ELSE '.count($ids).' END', $ids);
        } catch (Throwable $exception) {
            Log::warning('Meilisearch unavailable; research search fell back to MySQL.', [
                'exception' => $exception::class,
            ]);

            return $this->database->query($request, $viewerId);
        }
    }

    public function facets(?int $viewerId = null): array
    {
        return $this->database->facets($viewerId);
    }
}
