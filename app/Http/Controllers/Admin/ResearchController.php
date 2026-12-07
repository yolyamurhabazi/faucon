<?php

namespace App\Http\Controllers\Admin;

use App\Http\Controllers\Controller;
use App\Http\Requests\Research\ResearchEditorialDecisionRequest;
use App\Models\ResearchRecord;
use App\Models\ResearchFile;
use App\Models\ResearchSubject;
use App\Models\Translation\ResearchSubjectTranslation;
use App\Services\Research\ResearchSettingsService;
use App\Services\Research\ResearchWorkflowService;
use Illuminate\Http\Request;
use Illuminate\Support\Str;

class ResearchController extends Controller
{
    public function index(ResearchSettingsService $settings)
    {
        $this->authorize('admin_research');
        return view('admin.research.index', [
            'pageTitle' => trans('research.research_governance'),
            'queue' => ResearchRecord::query()->where('status', 'submitted')->with(['translations', 'owner', 'contributors'])->oldest('submitted_at')->paginate(20),
            'publishedRecords' => ResearchRecord::query()->whereIn('status', ['published', 'withdrawn'])->with(['translations', 'owner'])->latest('published_at')->limit(20)->get(),
            'scanFiles' => ResearchFile::query()->whereIn('virus_scan_status', ['pending', 'failed', 'infected'])->with('version.record.translations')->latest()->limit(30)->get(),
            'subjects' => ResearchSubject::query()->with('translations')->withCount('records')->orderByTranslation('title')->get(),
            'settings' => $settings->all(),
        ]);
    }

    public function subject(Request $request)
    {
        $this->authorize('admin_research_taxonomy');
        $data = $request->validate(['slug' => 'nullable|alpha_dash|max:120', 'title_en' => 'required|string|max:255', 'title_fr' => 'required|string|max:255', 'description_en' => 'nullable|string|max:5000', 'description_fr' => 'nullable|string|max:5000', 'synonyms' => 'nullable|string|max:5000', 'parent_id' => 'nullable|exists:research_subjects,id']);
        $subject = ResearchSubject::query()->create(['slug' => $data['slug'] ?: Str::slug($data['title_en']), 'parent_id' => $data['parent_id'] ?? null, 'synonyms' => collect(preg_split('/[,;\n]+/', $data['synonyms'] ?? ''))->map(fn ($item) => trim($item))->filter()->unique()->values()->all(), 'active' => true]);
        foreach (['en', 'fr'] as $locale) ResearchSubjectTranslation::query()->create(['research_subject_id' => $subject->id, 'locale' => $locale, 'title' => $data['title_' . $locale], 'description' => $data['description_' . $locale] ?? null]);
        return back();
    }

    public function decision(ResearchEditorialDecisionRequest $request, string $publicId, ResearchWorkflowService $workflow)
    {
        $this->authorize('admin_research_moderation');
        $record = ResearchRecord::query()->where('public_id', $publicId)->firstOrFail();
        $workflow->decide($record, auth()->user(), $request->input('decision'), $request->input('reason'));
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('research.decision_recorded'), 'status' => 'success']);
    }

    public function settings(Request $request, ResearchSettingsService $settings)
    {
        $this->authorize('admin_research_settings');
        $data = $request->validate(['max_file_size_mb' => 'required|integer|min:1|max:1024', 'max_files_per_version' => 'required|integer|min:1|max:200', 'max_records_per_user' => 'required|integer|min:1|max:100000', 'max_embargo_months' => 'required|integer|min:1|max:240', 'supplementary_extensions' => 'required|string|max:1000', 'allowed_licenses' => 'required|string|max:2000', 'require_antivirus' => 'nullable|boolean', 'submission_requires_verified_user' => 'nullable|boolean', 'comments_require_moderation' => 'nullable|boolean', 'oai_repository_name' => 'required|string|max:255', 'oai_admin_email' => 'required|email|max:255']);
        foreach (['require_antivirus', 'submission_requires_verified_user', 'comments_require_moderation'] as $boolean) $data[$boolean] = $request->boolean($boolean);
        foreach (['supplementary_extensions', 'allowed_licenses'] as $list) $data[$list] = collect(preg_split('/[,;\n]+/', $data[$list]))->map(fn ($item) => trim($item))->filter()->unique()->values()->all();
        $settings->save($data); return back();
    }
}
