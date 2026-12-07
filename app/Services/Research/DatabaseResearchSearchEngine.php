<?php

namespace App\Services\Research;

use App\Models\ResearchRecord;
use App\Models\ResearchSubject;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Research\Contracts\ResearchSearchEngine;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;

class DatabaseResearchSearchEngine implements ResearchSearchEngine
{
    public function __construct(private ProfessionalAccessService $access)
    {
    }

    public function query(Request $request, ?int $viewerId = null): Builder
    {
        $query = ResearchRecord::query()->publicCatalog()
            ->with([
                'translations', 'owner.professionalProfile',
                'subjects' => fn ($q) => $q->with('translations')->withCount(['records' => fn ($records) => $records->publicCatalog()]),
                'keywords',
                'contributors.affiliations', 'identifiers',
                'currentVersion.files' => fn ($q) => $q->whereNull('deleted_at'),
            ])
            ->withCount([
                'comments as comments_count' => fn ($q) => $q->where('status', 'published'),
                'bookmarks as bookmarks_count',
                'references as references_count',
                'metricEvents as views_count' => fn ($q) => $q->where('event_type', 'view'),
                'metricEvents as downloads_count' => fn ($q) => $q->where('event_type', 'download'),
            ]);

        if ($viewerId) {
            $query = $this->access->excludeBlockedAuthors($query, 'owner_id', $viewerId);
        }

        $search = trim((string) ($request->query('search') ?: $request->query('q')));
        if ($search !== '') {
            $query->where(function (Builder $recordQuery) use ($search) {
                $like = '%' . str_replace(['%', '_'], ['\\%', '\\_'], $search) . '%';
                $recordQuery->whereHas('translations', fn ($q) => $q->where('title', 'like', $like)
                    ->orWhere('abstract', 'like', $like)->orWhere('description', 'like', $like)
                    ->orWhere('methodology', 'like', $like)->orWhere('results', 'like', $like)
                    ->orWhere('limitations', 'like', $like)->orWhere('context', 'like', $like))
                    ->orWhereHas('keywords', fn ($q) => $q->where('keyword', 'like', $like))
                    ->orWhereHas('contributors', fn ($q) => $q->where('display_name', 'like', $like)->orWhere('orcid', $search))
                    ->orWhereHas('contributors.affiliations', fn ($q) => $q->where('name', 'like', $like)->orWhere('department', 'like', $like)->orWhere('ror_id', 'like', $like))
                    ->orWhereHas('subjects', fn ($q) => $q->where('synonyms', 'like', $like)
                        ->orWhereHas('translations', fn ($translations) => $translations->where('title', 'like', $like)->orWhere('description', 'like', $like)))
                    ->orWhereHas('identifiers', fn ($q) => $q->where('normalized_value', $this->normalizeIdentifier($search))->orWhere('value', 'like', $like))
                    ->orWhereHas('references', fn ($q) => $q->where('title', 'like', $like)->orWhere('raw_citation', 'like', $like)->orWhere('doi', 'like', $like))
                    ->orWhereHas('owner', fn ($q) => $q->where('full_name', 'like', $like)->orWhere('bio', 'like', $like)->orWhere('about', 'like', $like))
                    ->orWhere('journal_title', 'like', $like)
                    ->orWhere('publisher', 'like', $like)
                    ->orWhere('institution', 'like', $like);
            });
        }

        if ($request->attributes->get('catalog_force_newest')) {
            return $query->latest('published_at')->orderByDesc('research_records.id');
        }

        foreach (['type', 'language', 'country', 'license_code', 'publication_claim'] as $filter) {
            if ($request->filled($filter)) {
                $query->where($filter, $request->query($filter));
            }
        }
        if ($request->filled('subject')) {
            $subject = (string) $request->query('subject');
            $query->whereHas('subjects', fn ($q) => $q->where('slug', $subject)->orWhere('public_id', $subject));
        }
        if ($request->filled('author')) {
            $author = trim((string) $request->query('author'));
            $query->whereHas('contributors', fn ($q) => $q->where('display_name', 'like', "%{$author}%")->orWhere('orcid', $author));
        }
        if ($request->filled('institution')) {
            $institution = trim((string) $request->query('institution'));
            $query->where(fn ($q) => $q->where('institution', 'like', "%{$institution}%")
                ->orWhereHas('contributors.affiliations', fn ($affiliation) => $affiliation->where('name', 'like', "%{$institution}%")));
        }
        if ($request->filled('year_from')) {
            $query->whereYear('publication_date', '>=', (int) $request->query('year_from'));
        }
        if ($request->filled('year_to')) {
            $query->whereYear('publication_date', '<=', (int) $request->query('year_to'));
        }
        if ($request->query('availability') === 'full_text') {
            $query->whereHas('currentVersion.files', fn ($q) => $q->where('role', 'primary')->whereIn('access_level', ['inherit', 'public']));
        }

        return match ($request->query('sort')) {
            'relevance' => $search !== '' ? $this->orderByRelevance($query, $search) : $query->latest('published_at')->orderByDesc('research_records.id'),
            'title' => $query->orderByTranslation('title')->orderBy('research_records.id'),
            'popular' => $query->orderByDesc('views_count')->orderByDesc('published_at'),
            'downloads' => $query->orderByDesc('downloads_count')->orderByDesc('published_at'),
            'oldest' => $query->oldest('published_at')->orderBy('research_records.id'),
            default => $search !== '' ? $this->orderByRelevance($query, $search) : $query->latest('published_at')->orderByDesc('research_records.id'),
        };
    }

    public function facets(?int $viewerId = null): array
    {
        $base = ResearchRecord::query()->publicCatalog();
        $blocked = [];
        if ($viewerId) {
            $blocked = $this->access->blockedUserIds($viewerId);
            $base = $this->access->excludeBlockedAuthors($base, 'owner_id', $viewerId);
        }

        return [
            'subjects' => ResearchSubject::query()->where('active', true)->with('translations')
                ->whereHas('records', fn ($q) => $q->publicCatalog()->when($blocked, fn ($records) => $records->whereNotIn('owner_id', $blocked)))
                ->orderByTranslation('title')
                ->withCount(['records' => fn ($q) => $q->publicCatalog()->when($blocked, fn ($records) => $records->whereNotIn('owner_id', $blocked))])
                ->get(),
            'languages' => (clone $base)->select('language')->distinct()->orderBy('language')->pluck('language'),
            'countries' => (clone $base)->whereNotNull('country')->select('country')->distinct()->orderBy('country')->pluck('country'),
            'licenses' => (clone $base)->whereNotNull('license_code')->select('license_code')->distinct()->orderBy('license_code')->pluck('license_code'),
        ];
    }

    private function normalizeIdentifier(string $value): string
    {
        return strtolower(trim(preg_replace('#^https?://(dx\.)?doi\.org/#i', '', $value)));
    }

    private function orderByRelevance(Builder $query, string $search): Builder
    {
        $like = '%' . str_replace(['%', '_'], ['\\%', '\\_'], $search) . '%';
        return $query->orderByRaw(
            'CASE '
            . 'WHEN EXISTS (SELECT 1 FROM research_record_translations rrt WHERE rrt.research_record_id = research_records.id AND LOWER(rrt.title) = LOWER(?)) THEN 100 '
            . 'WHEN EXISTS (SELECT 1 FROM research_record_translations rrt WHERE rrt.research_record_id = research_records.id AND rrt.title LIKE ?) THEN 60 '
            . 'WHEN EXISTS (SELECT 1 FROM research_keywords rk WHERE rk.research_record_id = research_records.id AND rk.keyword LIKE ?) THEN 40 '
            . 'WHEN EXISTS (SELECT 1 FROM research_contributors rc WHERE rc.research_record_id = research_records.id AND rc.display_name LIKE ?) THEN 30 '
            . 'ELSE 10 END DESC',
            [$search, $like, $like, $like]
        )->latest('published_at')->orderByDesc('research_records.id');
    }
}
