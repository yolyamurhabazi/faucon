<?php

namespace App\Services\Research;

use App\Models\ResearchRecord;
use Meilisearch\Client;

class ResearchSearchIndexService
{
    public function __construct(private Client $client)
    {
    }

    public function available(): bool
    {
        return !empty(getFeaturesSettings('search_engine_v2'))
            && config('scout.driver') === 'meilisearch';
    }

    public function health(): bool
    {
        return ($this->client->health()['status'] ?? null) === 'available';
    }

    public function index(ResearchRecord $record): void
    {
        if (!$this->isPublic($record)) {
            $this->delete($record->public_id);
            return;
        }

        $this->client->index($this->indexName())->addDocuments([$this->document($record)], 'public_id');
    }

    public function delete(string $publicId): void
    {
        $this->client->index($this->indexName())->deleteDocument($publicId);
    }

    public function searchIds(string $query, ?int $limit = null): array
    {
        $limit ??= (int) config('modernization.search.max_candidate_ids', 500);
        $result = $this->client->index($this->indexName())->search($query, [
            'limit' => max(1, min(1000, $limit)),
            'attributesToRetrieve' => ['public_id'],
        ]);

        return collect($result->getHits())->pluck('public_id')->filter()->values()->all();
    }

    public function document(ResearchRecord $record): array
    {
        $record->loadMissing(['translations', 'subjects.translations', 'keywords', 'contributors.affiliations', 'identifiers']);

        return [
            'public_id' => $record->public_id,
            'type' => $record->type,
            'language' => $record->language,
            'country' => $record->country,
            'publication_date' => optional($record->publication_date)->toDateString(),
            'titles' => $record->translations->pluck('title')->filter()->values()->all(),
            'abstracts' => $record->translations->pluck('abstract')->filter()->values()->all(),
            'descriptions' => $record->translations->flatMap(fn ($translation) => array_filter([
                $translation->description,
                $translation->methodology,
                $translation->results,
                $translation->limitations,
                $translation->context,
            ]))->values()->all(),
            'keywords' => $record->keywords->pluck('keyword')->filter()->values()->all(),
            'subjects' => $record->subjects->flatMap(fn ($subject) => $subject->translations->pluck('title')
                ->merge((array) $subject->synonyms))->filter()->values()->all(),
            'contributors' => $record->contributors->pluck('display_name')->filter()->values()->all(),
            'affiliations' => $record->contributors->flatMap(fn ($contributor) => $contributor->affiliations->pluck('name'))->filter()->values()->all(),
            'identifiers' => $record->identifiers->pluck('normalized_value')->filter()->values()->all(),
            'journal' => $record->journal_title,
            'publisher' => $record->publisher,
            'institution' => $record->institution,
        ];
    }

    private function isPublic(ResearchRecord $record): bool
    {
        return in_array($record->status, ResearchRecord::PUBLIC_STATUSES, true)
            && $record->published_at !== null;
    }

    private function indexName(): string
    {
        return config('scout.prefix').config('modernization.search.index', 'research_records');
    }
}
