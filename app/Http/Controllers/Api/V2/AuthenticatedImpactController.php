<?php

namespace App\Http\Controllers\Api\V2;

use App\Events\ImpactGoalCreated;
use App\Http\Controllers\Controller;
use App\Http\Requests\Impact\StoreImpactGoalRequest;
use App\Http\Requests\Impact\StoreProfessionalOutcomeRequest;
use App\Http\Requests\Impact\UpdateImpactGoalRequest;
use App\Models\ImpactPath;
use App\Models\ProfessionalOutcome;
use App\Services\Impact\EvidencePassportService;
use App\Services\Impact\ImpactPathService;
use App\Services\Professional\ProfessionalAuditService;
use Illuminate\Http\Request;

class AuthenticatedImpactController extends Controller
{
    public function goals()
    {
        $this->feature('impact_goals');
        $items = $this->user()->impactGoals()->with(['skills.translations', 'activePath.steps'])->withCount('outcomes')->latest()->paginate(20);
        return $this->success($items);
    }

    public function storeGoal(StoreImpactGoalRequest $request, ImpactPathService $paths, ProfessionalAuditService $audit)
    {
        $this->feature('impact_goals');
        $data = $request->safe()->except('skill_ids');
        $data['target_country'] = !empty($data['target_country']) ? strtoupper($data['target_country']) : null;
        $data['currency'] = strtoupper($data['currency']);
        $data['insights_enabled'] = $request->boolean('insights_enabled');
        $goal = $this->user()->impactGoals()->create($data);
        $goal->skills()->sync(collect($request->input('skill_ids'))->mapWithKeys(fn ($id) => [(int) $id => ['importance' => 'required', 'target_level' => 2, 'source' => 'manual']])->all());
        ImpactGoalCreated::dispatch($goal);
        $path = $paths->generate($goal);
        $audit->record('impact.goal.created', $goal, [], [], $this->user()->id);
        return $this->success(['goal' => $this->goalPayload($goal->fresh(['skills.translations'])), 'path' => $path], 201);
    }

    public function showGoal(string $publicId, ImpactPathService $paths)
    {
        $this->feature('impact_goals');
        $goal = $this->user()->impactGoals()->where('public_id', $publicId)->with(['skills.translations', 'activePath.steps', 'outcomes'])->firstOrFail();
        return $this->success(['goal' => $this->goalPayload($goal), 'gaps' => $paths->gapAnalysis($goal), 'progress' => $paths->progress($goal)]);
    }

    public function updateGoal(UpdateImpactGoalRequest $request, string $publicId, ImpactPathService $paths, ProfessionalAuditService $audit)
    {
        $this->feature('impact_goals');
        $goal = $this->user()->impactGoals()->where('public_id', $publicId)->firstOrFail();
        $data = $request->safe()->except('skill_ids');
        $data['target_country'] = !empty($data['target_country']) ? strtoupper($data['target_country']) : null;
        $data['currency'] = strtoupper($data['currency']);
        $data['insights_enabled'] = $request->boolean('insights_enabled');
        if (($data['status'] ?? null) === 'achieved') $data['achieved_at'] = now();
        $before = $goal->toArray();
        $goal->update($data);
        $goal->skills()->sync(collect($request->input('skill_ids'))->mapWithKeys(fn ($id) => [(int) $id => ['importance' => 'required', 'target_level' => 2, 'source' => 'manual']])->all());
        $path = $paths->generate($goal);
        $audit->record('impact.goal.updated', $goal, $before, $goal->fresh()->toArray(), $this->user()->id);
        return $this->success(['goal' => $this->goalPayload($goal->fresh(['skills.translations'])), 'path' => $path]);
    }

    public function generatePath(string $publicId, ImpactPathService $paths)
    {
        $this->feature('impact_goals');
        $goal = $this->user()->impactGoals()->where('public_id', $publicId)->firstOrFail();
        return $this->success($paths->generate($goal), 201);
    }

    public function updateStep(Request $request, string $pathPublicId, string $stepPublicId, ImpactPathService $paths)
    {
        $this->feature('impact_goals');
        $data = $request->validate(['status' => 'required|in:pending,in_progress,completed,skipped', 'evidence_id' => 'nullable|integer|exists:skill_evidences,id']);
        $path = ImpactPath::query()->where('public_id', $pathPublicId)->whereHas('goal', fn ($query) => $query->where('user_id', $this->user()->id))->firstOrFail();
        $step = $path->steps()->where('public_id', $stepPublicId)->firstOrFail();
        if (!empty($data['evidence_id'])) abort_unless($this->user()->skillEvidences()->where('id', $data['evidence_id'])->exists(), 403);
        return $this->success($paths->updateStep($step, $data['status'], $data['evidence_id'] ?? null));
    }

    public function storeOutcome(StoreProfessionalOutcomeRequest $request, string $publicId, ImpactPathService $paths, ProfessionalAuditService $audit)
    {
        $this->feature('impact_goals');
        $goal = $this->user()->impactGoals()->where('public_id', $publicId)->firstOrFail();
        $outcome = ProfessionalOutcome::query()->create($request->validated() + ['user_id' => $this->user()->id, 'goal_id' => $goal->id]);
        $paths->refreshGoalProgress($goal);
        $audit->record('impact.outcome.declared', $outcome, [], [], $this->user()->id);
        return $this->success($outcome, 201);
    }

    public function passport(EvidencePassportService $passports)
    {
        $this->feature('evidence_passport');
        return $this->success($passports->forUser($this->user()));
    }

    private function goalPayload($goal): array
    {
        return [
            'public_id' => $goal->public_id, 'goal_type' => $goal->goal_type, 'title' => $goal->title,
            'description' => $goal->description, 'target_role' => $goal->target_role, 'target_country' => $goal->target_country,
            'work_arrangement' => $goal->work_arrangement, 'strategy' => $goal->strategy, 'weekly_hours' => (int) $goal->weekly_hours,
            'budget_minor' => $goal->budget_minor, 'currency' => $goal->currency, 'target_date' => optional($goal->target_date)->toDateString(),
            'status' => $goal->status, 'progress' => (int) $goal->progress,
            'skills' => $goal->skills->map(fn ($skill) => ['public_id' => $skill->public_id, 'slug' => $skill->slug, 'title' => $skill->title, 'target_level' => (int) $skill->pivot->target_level, 'importance' => $skill->pivot->importance])->values(),
        ];
    }

    private function feature(string $name): void { abort_if(empty(getFeaturesSettings($name)), 404); }
    private function user() { return auth('api')->user(); }
    private function success($data, int $status = 200) { return response()->json(['success' => true, 'data' => $data, 'meta' => ['api_version' => 'v2']], $status); }
}
