<?php

namespace App\Http\Controllers\Api\V2;

use App\Http\Controllers\Controller;
use App\Models\ResearchContributor;
use App\Models\ResearchRecord;
use App\Models\ResearchSubject;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Research\Contracts\ResearchSearchEngine;
use App\Services\Research\ResearchCitationService;
use App\Services\Research\ResearchFileAccessService;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;

class ResearchController extends Controller
{
    public function index(Request $request, ResearchSearchEngine $search)
    {
        $this->feature();
        $items = $search->query($request, $this->viewerId())->paginate(min(100, max(1, (int) $request->query('per_page', 20))));
        $items->setCollection($items->getCollection()->map(fn (ResearchRecord $record) => $this->payload($record)));
        return $this->success($items);
    }

    public function show(string $publicId)
    {
        $this->feature();
        $record = $this->visibleRecordQuery($publicId)->with(['translations', 'owner.professionalProfile', 'subjects.translations', 'keywords', 'contributors.affiliations', 'identifiers', 'versions.files', 'references',
            'relations.relatedRecord' => fn ($q) => $q->publicCatalog()->with('translations'),
            'incomingRelations.record' => fn ($q) => $q->publicCatalog()->with('translations'), 'skills.translations',
            'courses' => fn ($q) => $q->where('status', 'active')->with('translations'),
            'projects' => fn ($q) => $q->where('status', 'published')->where('visibility', 'public'),
            'startups' => fn ($q) => $q->where('status', 'published'),
        ])->withCount(['comments', 'bookmarks', 'references'])->firstOrFail();
        return $this->success($this->payload($record, true));
    }

    public function subjects()
    {
        $this->feature();
        $blocked = $this->viewerId() ? app(ProfessionalAccessService::class)->blockedUserIds($this->viewerId()) : [];
        return $this->success(ResearchSubject::query()->where('active', true)->with('translations')
            ->withCount(['records' => fn ($q) => $q->publicCatalog()->when($blocked, fn ($records) => $records->whereNotIn('owner_id', $blocked))])
            ->orderByTranslation('title')->get()->map(fn ($item) => ['public_id' => $item->public_id, 'slug' => $item->slug, 'title' => $item->title, 'description' => $item->description, 'records_count' => $item->records_count]));
    }

    public function author(string $publicId)
    {
        $this->feature();
        $author = ResearchContributor::query()->where('public_id', $publicId)->with('affiliations')->firstOrFail();
        return $this->success(['public_id' => $author->public_id, 'display_name' => $author->display_name, 'orcid' => $author->orcid, 'orcid_verified' => $author->orcid_verified, 'affiliations' => $author->affiliations->map(fn ($item) => ['name' => $item->name, 'department' => $item->department, 'country' => $item->country, 'ror_id' => $item->ror_id])]);
    }

    public function references(string $publicId)
    {
        $record = $this->visibleRecordQuery($publicId)->with('references')->firstOrFail();
        return $this->success($record->references->map(fn ($item) => ['position' => $item->position, 'doi' => $item->doi, 'title' => $item->title, 'raw_citation' => $item->raw_citation, 'authors' => $item->authors, 'publication_year' => $item->publication_year, 'url' => $item->url]));
    }

    public function citation(string $publicId, string $format, ResearchCitationService $citations)
    {
        abort_unless(in_array($format, ['bib', 'ris', 'json'], true), 404);
        $record = $this->visibleRecordQuery($publicId)->firstOrFail();
        $citation = $citations->render($record, $format);
        return response($citation['body'])->header('Content-Type', $citation['mime'] . '; charset=UTF-8');
    }

    public function payload(ResearchRecord $record, bool $detailed = false): array
    {
        $record->loadMissing(['translations', 'owner.professionalProfile', 'subjects.translations', 'keywords', 'contributors.affiliations', 'identifiers']);
        $data = ['public_id' => $record->public_id, 'slug' => $record->slug, 'url' => $record->canonical_url, 'type' => $record->type,
            'title' => $record->title, 'abstract' => $record->abstract, 'language' => $record->language, 'publication_claim' => $record->publication_claim,
            'access_level' => $record->access_level, 'license' => ['code' => $record->license_code, 'url' => $record->license_url],
            'publication_date' => optional($record->publication_date)->toDateString(), 'published_at' => optional($record->published_at)->toIso8601String(),
            'subjects' => $record->subjects->map(fn ($subject) => ['public_id' => $subject->public_id, 'slug' => $subject->slug, 'title' => $subject->title])->values(),
            'keywords' => $record->keywords->pluck('keyword')->values(),
            'contributors' => $record->contributors->map(fn ($author) => ['public_id' => $author->public_id, 'display_name' => $author->display_name, 'role' => $author->role, 'orcid' => $author->orcid, 'orcid_verified' => $author->orcid_verified, 'affiliations' => $author->affiliations->map(fn ($affiliation) => ['name' => $affiliation->name, 'department' => $affiliation->department, 'country' => $affiliation->country, 'ror_id' => $affiliation->ror_id])->values()])->values(),
            'identifiers' => $record->identifiers->map(fn ($id) => ['scheme' => $id->scheme, 'value' => $id->value, 'verified' => $id->verified, 'resolver_url' => $id->resolver_url])->values(),
            'metrics' => ['views' => $record->views_count ?? null, 'downloads' => $record->downloads_count ?? null, 'comments' => $record->comments_count ?? null, 'bookmarks' => $record->bookmarks_count ?? null, 'references' => $record->references_count ?? null],
        ];
        if ($detailed) $data += ['description' => $record->description, 'methodology' => $record->methodology, 'results' => $record->results, 'limitations' => $record->limitations, 'context' => $record->context,
            'journal' => ['title' => $record->journal_title, 'volume' => $record->volume, 'issue' => $record->issue, 'pages' => $record->page_range],
            'publisher' => $record->publisher, 'institution' => $record->institution, 'degree' => $record->degree, 'conference_name' => $record->conference_name,
            'files' => $record->relationLoaded('versions') ? $record->versions->flatMap->files
                ->filter(fn ($file) => app(ResearchFileAccessService::class)->canAccess($this->viewer(), $file))
                ->map(fn ($file) => ['public_id' => $file->public_id, 'role' => $file->role, 'name' => $file->original_name, 'mime_type' => $file->mime_type, 'size_bytes' => $file->size_bytes, 'access_level' => $file->access_level, 'embargo_until' => optional($file->embargo_until)->toIso8601String()])->values() : [],
            'linked_resources' => [
                'courses' => $record->relationLoaded('courses') ? $record->courses->map(fn ($course) => ['id' => $course->id, 'title' => $course->title, 'url' => $course->getUrl()])->values() : [],
                'projects' => $record->relationLoaded('projects') ? $record->projects->map(fn ($project) => ['public_id' => $project->public_id, 'title' => $project->title, 'url' => url('/projects/'.$project->slug)])->values() : [],
                'startups' => $record->relationLoaded('startups') ? $record->startups->map(fn ($startup) => ['public_id' => $startup->public_id, 'name' => $startup->name, 'url' => url('/startups/'.$startup->slug)])->values() : [],
            ],
            'related_works' => [
                'outgoing' => $record->relationLoaded('relations') ? $record->relations->filter(fn ($relation) => $relation->relatedRecord || $relation->external_identifier || $relation->external_url)->map(fn ($relation) => ['type' => $relation->relation_type, 'record' => $relation->relatedRecord ? ['public_id' => $relation->relatedRecord->public_id, 'title' => $relation->relatedRecord->title, 'url' => $relation->relatedRecord->canonical_url] : null, 'external_identifier' => $relation->external_identifier, 'external_url' => $relation->external_url])->values() : [],
                'incoming' => $record->relationLoaded('incomingRelations') ? $record->incomingRelations->filter->record->map(fn ($relation) => ['type' => $relation->relation_type, 'record' => ['public_id' => $relation->record->public_id, 'title' => $relation->record->title, 'url' => $relation->record->canonical_url]])->values() : [],
            ]];
        return $data;
    }

    private function success($data, int $status = 200) { return response()->json(['success' => true, 'data' => $data, 'meta' => ['api_version' => 'v2']], $status); }
    private function viewerId(): ?int { $id = auth('api')->id() ?: auth()->id(); return $id ? (int) $id : null; }
    private function viewer() { return auth('api')->user() ?: auth()->user(); }
    private function visibleRecordQuery(string $publicId): Builder
    {
        $query = ResearchRecord::query()->where('public_id', $publicId)->publicCatalog();
        return $this->viewerId() ? app(ProfessionalAccessService::class)->excludeBlockedAuthors($query, 'owner_id', $this->viewerId()) : $query;
    }
    private function feature(): void { abort_if(empty(getFeaturesSettings('research_repository')), 404); }
}
