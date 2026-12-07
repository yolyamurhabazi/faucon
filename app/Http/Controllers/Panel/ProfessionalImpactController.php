<?php

namespace App\Http\Controllers\Panel;

use App\Events\ImpactGoalCreated;
use App\Http\Controllers\Controller;
use App\Http\Requests\Impact\StoreImpactGoalRequest;
use App\Http\Requests\Impact\StoreProfessionalOutcomeRequest;
use App\Models\ImpactGoal;
use App\Models\ImpactPath;
use App\Models\ImpactPathStep;
use App\Models\ProfessionalOutcome;
use App\Models\Skill;
use App\Services\Impact\EvidencePassportService;
use App\Services\Impact\ImpactPathService;
use App\Services\Professional\ProfessionalAuditService;
use Illuminate\Http\Request;

class ProfessionalImpactController extends Controller
{
    public function index()
    {
        $this->guard('impact_goals', 'panel_professional_impact');
        return view('design_1.panel.professional.impact.index', [
            'pageTitle' => trans('impact.my_goals'),
            'goals' => auth()->user()->impactGoals()->withCount(['paths', 'outcomes'])->latest()->paginate(10),
            'skillCatalog' => Skill::query()->where('active', true)->with('translations')->orderByTranslation('title')->get(),
        ]);
    }

    public function store(StoreImpactGoalRequest $request, ImpactPathService $paths, ProfessionalAuditService $audit)
    {
        $this->guard('impact_goals', 'panel_professional_impact');
        $data = $request->safe()->except('skill_ids');
        $data['target_country'] = !empty($data['target_country']) ? strtoupper($data['target_country']) : null;
        $data['currency'] = strtoupper($data['currency']);
        $data['insights_enabled'] = $request->boolean('insights_enabled');
        $goal = auth()->user()->impactGoals()->create($data);
        $goal->skills()->sync(collect($request->input('skill_ids'))->mapWithKeys(fn ($id) => [(int) $id => ['importance' => 'required', 'target_level' => 2, 'source' => 'manual']])->all());
        ImpactGoalCreated::dispatch($goal);
        $path = $paths->generate($goal);
        $audit->record('impact.goal.created', $goal);

        return redirect('/panel/professional/impact/' . $goal->public_id)
            ->with('toast', ['title' => trans('public.success'), 'msg' => trans('impact.goal_created'), 'status' => 'success']);
    }

    public function show(string $publicId, ImpactPathService $paths)
    {
        $this->guard('impact_goals', 'panel_professional_impact');
        $goal = auth()->user()->impactGoals()->where('public_id', $publicId)->with(['skills.translations', 'activePath.steps.related', 'activePath.steps.completionEvidence', 'outcomes'])->firstOrFail();
        $this->authorize('view', $goal);

        return view('design_1.panel.professional.impact.show', [
            'pageTitle' => $goal->title,
            'goal' => $goal,
            'gaps' => $paths->gapAnalysis($goal),
            'progress' => $paths->progress($goal),
            'evidences' => auth()->user()->skillEvidences()->whereIn('skill_id', $goal->skills->pluck('id'))->with('skill.translations')->latest('created_at')->get(),
        ]);
    }

    public function regenerate(string $publicId, ImpactPathService $paths, ProfessionalAuditService $audit)
    {
        $this->guard('impact_goals', 'panel_professional_impact');
        $goal = auth()->user()->impactGoals()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('update', $goal);
        $paths->generate($goal);
        $audit->record('impact.path.generated', $goal);
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('impact.path_regenerated'), 'status' => 'success']);
    }

    public function updateStep(Request $request, string $pathPublicId, string $stepPublicId, ImpactPathService $paths, ProfessionalAuditService $audit)
    {
        $this->guard('impact_goals', 'panel_professional_impact');
        $data = $request->validate(['status' => 'required|in:pending,in_progress,completed,skipped', 'evidence_id' => 'nullable|integer|exists:skill_evidences,id']);
        $path = ImpactPath::query()->where('public_id', $pathPublicId)->whereHas('goal', fn ($query) => $query->where('user_id', auth()->id()))->firstOrFail();
        $step = $path->steps()->where('public_id', $stepPublicId)->firstOrFail();
        if (!empty($data['evidence_id'])) {
            abort_unless(auth()->user()->skillEvidences()->where('id', $data['evidence_id'])->exists(), 403);
        }
        $paths->updateStep($step, $data['status'], $data['evidence_id'] ?? null);
        $audit->record('impact.step.updated', $step, [], ['status' => $data['status']]);
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('impact.step_updated'), 'status' => 'success']);
    }

    public function storeOutcome(StoreProfessionalOutcomeRequest $request, string $publicId, ImpactPathService $paths, ProfessionalAuditService $audit)
    {
        $this->guard('impact_goals', 'panel_professional_impact');
        $goal = auth()->user()->impactGoals()->where('public_id', $publicId)->firstOrFail();
        $this->authorize('update', $goal);
        $outcome = ProfessionalOutcome::query()->create($request->validated() + ['user_id' => auth()->id(), 'goal_id' => $goal->id, 'verification_status' => 'declared']);
        $paths->refreshGoalProgress($goal);
        $audit->record('impact.outcome.declared', $outcome);
        return back()->with('toast', ['title' => trans('public.success'), 'msg' => trans('impact.outcome_recorded'), 'status' => 'success']);
    }

    public function passport(EvidencePassportService $passports)
    {
        $this->guard('evidence_passport', 'panel_professional_passport');
        return view('design_1.panel.professional.passport', ['pageTitle' => trans('impact.evidence_passport'), 'passport' => $passports->forUser(auth()->user())]);
    }

    public function exportPassport(EvidencePassportService $passports)
    {
        $this->guard('evidence_passport', 'panel_professional_passport');
        return response()->json($passports->forUser(auth()->user()))->header('Content-Disposition', 'attachment; filename="evidence-passport.json"');
    }

    private function guard(string $feature, string $permission): void
    {
        abort_if(empty(getFeaturesSettings($feature)), 404);
        $this->authorize($permission);
    }
}
