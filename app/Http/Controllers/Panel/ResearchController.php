<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Http\Requests\Research\StoreResearchRecordRequest;
use App\Http\Requests\Research\UploadResearchFileRequest;
use App\Models\ResearchRecord;
use App\Models\ResearchSubject;
use App\Models\Skill;
use App\Models\Startup;
use App\Models\ProfessionalProject;
use App\Models\Webinar;
use App\Services\Professional\ProfessionalAuditService;
use App\Services\Research\ResearchFileService;
use App\Services\Research\ResearchSettingsService;
use App\Services\Research\ResearchWorkflowService;
use Illuminate\Http\Request;

class ResearchController extends Controller
{
    public function index()
    {
        $this->guard(); $this->authorize('panel_research');
        return view('design_1.panel.research.index', [
            'pageTitle' => trans('research.my_research'), 'records' => auth()->user()->researchRecords()->with('translations')->latest()->paginate(12),
            'savedSearches' => auth()->user()->researchSavedSearches()->latest()->get(),
            'subjects' => ResearchSubject::query()->where('active', true)->with('translations')->orderByTranslation('title')->get(),
            'skills' => Skill::query()->where('active', true)->with('translations')->orderByTranslation('title')->get(),
            'licenses' => app(ResearchSettingsService::class)->get('allowed_licenses', []), 'types' => ResearchRecord::TYPES,
        ]);
    }

    public function show(string $publicId)
    {
        $this->guard(); $this->authorize('panel_research');
        $record = auth()->user()->researchRecords()->where('public_id', $publicId)->with(['translations', 'subjects.translations', 'keywords', 'contributors.affiliations', 'identifiers', 'versions.files', 'editorialDecisions.actor', 'references.citedRecord.translations', 'relations.relatedRecord.translations', 'incomingRelations.record.translations', 'courses.translations', 'projects', 'startups'])->firstOrFail();
        $userId = (int) auth()->id();
        return view('design_1.panel.research.show', [
            'pageTitle' => $record->title, 'record' => $record,
            'subjects' => ResearchSubject::query()->where('active', true)->with('translations')->orderByTranslation('title')->get(),
            'skills' => Skill::query()->where('active', true)->with('translations')->orderByTranslation('title')->get(),
            'licenses' => app(ResearchSettingsService::class)->get('allowed_licenses', []), 'types' => ResearchRecord::TYPES,
            'linkableCourses' => Webinar::query()->where(fn ($query) => $query->where('creator_id', $userId)->orWhere('teacher_id', $userId))->whereIn('status', ['active', 'pending'])->with('translations')->orderByDesc('id')->limit(100)->get(),
            'linkableProjects' => ProfessionalProject::query()->where(fn ($query) => $query->where('owner_id', $userId)->orWhereHas('members', fn ($members) => $members->where('users.id', $userId)->where('project_members.status', 'active')))->orderByDesc('id')->limit(100)->get(),
            'linkableStartups' => Startup::query()->where(fn ($query) => $query->where('owner_id', $userId)->orWhereHas('members', fn ($members) => $members->where('users.id', $userId)->where('startup_members.status', 'active')))->orderByDesc('id')->limit(100)->get(),
        ]);
    }

    public function store(StoreResearchRecordRequest $request, ResearchWorkflowService $workflow)
    {
        $this->guard(); $this->authorize('create', ResearchRecord::class); $this->authorize('panel_research_create');
        $record = $workflow->createDraft(auth()->user(), $this->normalized($request));
        return redirect('/panel/research/' . $record->public_id)->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.draft_created'), 'status' => 'success']);
    }

    public function update(StoreResearchRecordRequest $request, string $publicId, ResearchWorkflowService $workflow)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('update', $record);
        $workflow->updateDraft($record, auth()->user(), $this->normalized($request));
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.draft_updated'), 'status' => 'success']);
    }

    public function submit(string $publicId, ResearchWorkflowService $workflow)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('submit', $record);
        $workflow->submit($record, auth()->user());
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.submitted_for_review'), 'status' => 'success']);
    }

    public function version(Request $request, string $publicId, ResearchWorkflowService $workflow)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('update', $record);
        $data = $request->validate(['change_summary' => 'required|string|max:2000']);
        $workflow->createVersion($record, auth()->user(), $data['change_summary']);
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.version_created'), 'status' => 'success']);
    }

    public function upload(UploadResearchFileRequest $request, string $publicId, ResearchFileService $files)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('upload', $record);
        $version = $record->currentVersion()->firstOrFail();
        $files->store($record, $version, $request->file('file'), $request->input('role'), $request->input('access_level'), $request->input('embargo_until'));
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.file_uploaded'), 'status' => 'success']);
    }

    public function deleteSavedSearch(int $id)
    {
        $this->guard(); auth()->user()->researchSavedSearches()->whereKey($id)->firstOrFail()->delete();
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.search_removed'), 'status' => 'success']);
    }

    public function reference(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('update', $record);
        $data = $request->validate([
            'raw_citation' => 'required|string|max:10000', 'title' => 'nullable|string|max:500',
            'doi' => 'nullable|string|max:255', 'authors' => 'nullable|string|max:2000',
            'publication_year' => 'nullable|integer|min:1000|max:2100', 'url' => 'nullable|url|max:255',
            'cited_public_id' => 'nullable|uuid|exists:research_records,public_id',
        ]);
        $reference = $record->references()->create([
            'position' => ((int) $record->references()->max('position')) + 1,
            'cited_record_id' => !empty($data['cited_public_id']) ? ResearchRecord::query()->where('public_id', $data['cited_public_id'])->value('id') : null,
            'doi' => !empty($data['doi']) ? strtolower(trim(preg_replace('#^https?://(dx\.)?doi\.org/#i', '', $data['doi']))) : null,
            'title' => $data['title'] ?? null, 'raw_citation' => $data['raw_citation'],
            'authors' => !empty($data['authors']) ? collect(preg_split('/[;\n]+/', $data['authors']))->map(fn ($name) => trim($name))->filter()->values()->all() : null,
            'publication_year' => $data['publication_year'] ?? null, 'url' => $data['url'] ?? null,
        ]);
        $audit->record('research.reference.created', $reference, [], $reference->toArray(), auth()->id());
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.reference_added'), 'status' => 'success']);
    }

    public function deleteReference(string $publicId, int $referenceId, ProfessionalAuditService $audit)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('update', $record);
        $reference = $record->references()->whereKey($referenceId)->firstOrFail();
        $before = $reference->toArray(); $reference->delete();
        $audit->record('research.reference.deleted', $record, $before, [], auth()->id());
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.reference_removed'), 'status' => 'success']);
    }

    public function relation(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('update', $record);
        $data = $request->validate([
            'relation_type' => 'required|in:new_version_of,chapter_of,translation_of,cites,supplements,corrects,retracts',
            'related_public_id' => 'nullable|uuid|exists:research_records,public_id',
            'external_identifier' => 'nullable|string|max:255', 'external_url' => 'nullable|url|max:255',
        ]);
        $relatedId = !empty($data['related_public_id']) ? ResearchRecord::query()->where('public_id', $data['related_public_id'])->publicCatalog()->value('id') : null;
        abort_if($relatedId && (int) $relatedId === (int) $record->id, 422);
        abort_if(!$relatedId && empty($data['external_identifier']) && empty($data['external_url']), 422);
        $relation = $record->relations()->create([
            'related_record_id' => $relatedId, 'relation_type' => $data['relation_type'],
            'external_identifier' => $data['external_identifier'] ?? null, 'external_url' => $data['external_url'] ?? null,
        ]);
        $audit->record('research.relation.created', $relation, [], $relation->toArray(), auth()->id());
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.relation_added'), 'status' => 'success']);
    }

    public function deleteRelation(string $publicId, int $relationId, ProfessionalAuditService $audit)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('update', $record);
        $relation = $record->relations()->whereKey($relationId)->firstOrFail(); $before = $relation->toArray(); $relation->delete();
        $audit->record('research.relation.deleted', $record, $before, [], auth()->id());
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.relation_removed'), 'status' => 'success']);
    }

    public function link(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('link', $record); $this->authorize('panel_research_manage');
        $data = $request->validate(['target_type' => 'required|in:course,project,startup', 'target_id' => 'required|string|max:100', 'relation_role' => 'required|in:reference,resource,evidence,output']);
        $target = $this->ownedLinkTarget($data['target_type'], $data['target_id']);
        $target->researchRecords()->syncWithoutDetaching([$record->id => ['relation_role' => $data['relation_role']]]);
        $audit->record('research.link.created', $record, [], ['target_type' => $target->getMorphClass(), 'target_id' => $target->getKey(), 'relation_role' => $data['relation_role']], auth()->id());
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.link_created'), 'status' => 'success']);
    }

    public function unlink(Request $request, string $publicId, ProfessionalAuditService $audit)
    {
        $this->guard(); $record = $this->owned($publicId); $this->authorize('link', $record); $this->authorize('panel_research_manage');
        $data = $request->validate(['target_type' => 'required|in:course,project,startup', 'target_id' => 'required|string|max:100']);
        $target = $this->ownedLinkTarget($data['target_type'], $data['target_id']);
        $target->researchRecords()->detach($record->id);
        $audit->record('research.link.removed', $record, ['target_type' => $target->getMorphClass(), 'target_id' => $target->getKey()], [], auth()->id());
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.link_removed'), 'status' => 'success']);
    }

    private function normalized(StoreResearchRecordRequest $request): array
    {
        $data = $request->validated();
        $data['country'] = !empty($data['country']) ? strtoupper($data['country']) : null;
        if (empty($data['contributors'])) $data['contributors'] = [['display_name' => auth()->user()->full_name, 'role' => 'author', 'is_corresponding' => true]];
        return $data;
    }
    private function owned(string $publicId): ResearchRecord { return auth()->user()->researchRecords()->where('public_id', $publicId)->firstOrFail(); }
    private function ownedLinkTarget(string $type, string $id)
    {
        $userId = (int) auth()->id();
        return match ($type) {
            'course' => Webinar::query()->whereKey((int) $id)->where(fn ($query) => $query->where('creator_id', $userId)->orWhere('teacher_id', $userId))->firstOrFail(),
            'project' => ProfessionalProject::query()->where('public_id', $id)->where(fn ($query) => $query->where('owner_id', $userId)->orWhereHas('members', fn ($members) => $members->where('users.id', $userId)->where('project_members.status', 'active')))->firstOrFail(),
            'startup' => Startup::query()->where('public_id', $id)->where(fn ($query) => $query->where('owner_id', $userId)->orWhereHas('members', fn ($members) => $members->where('users.id', $userId)->where('startup_members.status', 'active')))->firstOrFail(),
        };
    }
    private function guard(): void { abort_if(empty(getFeaturesSettings('research_repository')), 404); }
}
