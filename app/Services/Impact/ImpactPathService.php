<?php

namespace App\Services\Impact;

use App\Events\ImpactPathGenerated;
use App\Models\FreelanceMission;
use App\Models\ImpactGoal;
use App\Models\ImpactPath;
use App\Models\ImpactPathStep;
use App\Models\Job;
use App\Models\ProfessionalProject;
use App\Models\Skill;
use App\Models\Webinar;
use App\Services\Professional\JobMatchingService;
use App\Services\Professional\ProfessionalSettingsService;
use Illuminate\Database\Eloquent\Model;
use Illuminate\Support\Collection;
use Illuminate\Support\Facades\DB;

class ImpactPathService
{
    public function __construct(
        private JobMatchingService $jobMatching,
        private ProfessionalSettingsService $settings
    ) {}

    public function generate(ImpactGoal $goal): ImpactPath
    {
        $goal->loadMissing(['user.professionalSkills.translations', 'skills.translations']);
        $gaps = $this->gapAnalysis($goal);
        $steps = $this->buildSteps($goal, $gaps);
        $version = ((int) $goal->paths()->max('version')) + 1;
        $estimatedHours = (int) collect($steps)->sum('estimated_hours');
        $estimatedCost = (int) collect($steps)->sum('estimated_cost_minor');

        $path = DB::transaction(function () use ($goal, $gaps, $steps, $version, $estimatedHours, $estimatedCost) {
            $goal->paths()->where('status', 'active')->update(['status' => 'superseded']);
            $path = $goal->paths()->create([
                'strategy' => $goal->strategy,
                'version' => $version,
                'status' => 'active',
                'summary' => trans('impact.path_summary', ['skills' => count($gaps), 'steps' => count($steps)]),
                'estimated_hours' => $estimatedHours,
                'estimated_cost_minor' => $estimatedCost,
                'currency' => strtoupper($goal->currency),
                'explanation' => [
                    'strategy' => $goal->strategy,
                    'inputs' => ['skills', 'evidences', 'weekly_hours', 'budget', 'location', 'work_arrangement'],
                    'skill_gaps' => array_values($gaps),
                    'generated_without_ai' => true,
                ],
                'generated_at' => now(),
            ]);

            foreach ($steps as $position => $step) {
                $path->steps()->create($step + ['position' => $position + 1]);
            }

            return $path;
        });

        $this->refreshGoalProgress($goal);
        ImpactPathGenerated::dispatch($path);

        return $path->load(['steps.related', 'steps.completionEvidence']);
    }

    public function gapAnalysis(ImpactGoal $goal): array
    {
        $goal->loadMissing(['skills.translations', 'user.professionalSkills.translations']);
        $current = $goal->user->professionalSkills->keyBy('id');

        return $goal->skills->map(function (Skill $skill) use ($current) {
            $owned = $current->get($skill->id);
            $currentLevel = (int) ($owned?->pivot?->level ?? 0);
            $targetLevel = (int) $skill->pivot->target_level;

            return [
                'skill_id' => $skill->id,
                'public_id' => $skill->public_id,
                'slug' => $skill->slug,
                'title' => $skill->title,
                'importance' => $skill->pivot->importance,
                'current_level' => $currentLevel,
                'target_level' => $targetLevel,
                'gap' => max(0, $targetLevel - $currentLevel),
                'progress_percent' => $targetLevel > 0 ? min(100, (int) round($currentLevel * 100 / $targetLevel)) : 100,
            ];
        })->sortByDesc(fn (array $gap) => ($gap['importance'] === 'required' ? 100 : 0) + $gap['gap'])->values()->all();
    }

    public function progress(ImpactGoal $goal): array
    {
        $gaps = collect($this->gapAnalysis($goal));
        $path = $goal->activePath()->with('steps')->first();
        $weights = $this->settings->get('impact.progress_weights', ['skills' => 60, 'steps' => 25, 'evidence' => 15]);
        $weightTotal = max(1, array_sum($weights));

        $skillRatio = $gaps->isEmpty() ? 1 : $gaps->avg(fn (array $gap) => $gap['progress_percent'] / 100);
        $stepRatio = !$path || $path->steps->isEmpty() ? 0 : $path->steps->where('status', 'completed')->count() / $path->steps->count();
        $skillIds = $gaps->pluck('skill_id');
        $evidenceSkillCount = $skillIds->isEmpty() ? 0 : $goal->user->skillEvidences()->whereIn('skill_id', $skillIds)->distinct('skill_id')->count('skill_id');
        $evidenceRatio = $skillIds->isEmpty() ? 1 : min(1, $evidenceSkillCount / $skillIds->count());

        $components = [
            'skills' => round($skillRatio * $weights['skills'], 2),
            'steps' => round($stepRatio * $weights['steps'], 2),
            'evidence' => round($evidenceRatio * $weights['evidence'], 2),
        ];

        return [
            'score' => (int) round(array_sum($components) * 100 / $weightTotal),
            'components' => $components,
            'weights' => $weights,
            'explanation' => trans('impact.progress_explanation'),
        ];
    }

    public function updateStep(ImpactPathStep $step, string $status, ?int $evidenceId = null): ImpactPathStep
    {
        $step->update([
            'status' => $status,
            'completion_evidence_id' => $evidenceId,
            'completed_at' => $status === 'completed' ? now() : null,
            'metadata' => array_merge($step->metadata ?? [], ['completion_source' => $evidenceId ? 'verified_evidence' : 'user_declaration']),
        ]);

        $path = $step->path()->with('steps')->firstOrFail();
        if ($path->steps->every(fn (ImpactPathStep $item) => in_array($item->status, ['completed', 'skipped'], true))) {
            $path->update(['status' => 'completed']);
        }
        $this->refreshGoalProgress($path->goal);

        return $step->fresh(['completionEvidence']);
    }

    public function refreshGoalProgress(ImpactGoal $goal): int
    {
        $score = $this->progress($goal->fresh())['score'];
        $goal->update(['progress' => $score]);
        return $score;
    }

    private function buildSteps(ImpactGoal $goal, array $gaps): array
    {
        $steps = [];
        foreach ($gaps as $gap) {
            if ($gap['gap'] <= 0) {
                continue;
            }
            $skill = $goal->skills->firstWhere('id', $gap['skill_id']);
            $course = $this->courseForSkill($skill, $goal->strategy);
            if ($course) {
                $hours = max(1, (int) ceil(((int) $course->duration) / 60));
                $steps[] = $this->relatedStep($course, 'course', trans('impact.complete_course', ['course' => $course->title]), trans('impact.course_step_description', ['skill' => $skill->title]), $hours, (int) round(((float) ($course->price ?? 0)) * 100), ['url' => $course->getUrl(), 'skill_public_id' => $skill->public_id]);
            } else {
                $steps[] = ['step_type' => 'skill', 'title' => trans('impact.develop_skill', ['skill' => $skill->title]), 'description' => trans('impact.skill_step_description'), 'estimated_hours' => 4, 'estimated_cost_minor' => 0, 'metadata' => ['skill_public_id' => $skill->public_id]];
            }
            $steps[] = ['step_type' => 'evidence', 'title' => trans('impact.prove_skill', ['skill' => $skill->title]), 'description' => trans('impact.evidence_step_description'), 'estimated_hours' => 2, 'estimated_cost_minor' => 0, 'metadata' => ['skill_public_id' => $skill->public_id, 'accepted_evidences' => ['quiz', 'assignment', 'certificate', 'project', 'organization']]];
        }

        $opportunity = $this->opportunityStep($goal);
        if ($opportunity) {
            $steps[] = $opportunity;
        }

        if (!$steps) {
            $steps[] = ['step_type' => 'custom', 'title' => trans('impact.maintain_momentum'), 'description' => trans('impact.maintain_momentum_description'), 'estimated_hours' => 1, 'estimated_cost_minor' => 0, 'metadata' => []];
        }

        return $steps;
    }

    private function courseForSkill(Skill $skill, string $strategy): ?Webinar
    {
        $query = Webinar::query()->where('status', Webinar::$active)
            ->whereHas('professionalSkills', fn ($q) => $q->where('skills.id', $skill->id))
            ->with('translations');

        if ($strategy === 'affordable') {
            $query->orderBy('price');
        } else {
            $query->orderBy('duration');
        }

        return $query->first();
    }

    private function opportunityStep(ImpactGoal $goal): ?array
    {
        if (in_array($goal->goal_type, ['career_job', 'promotion', 'career_change'], true)) {
            $jobs = Job::query()->where('status', 'publish')->with(['translations', 'professionalSkills.translations'])->latest('created_at')->limit(40)->get();
            if ($goal->strategy === 'remote' || $goal->work_arrangement === 'remote') {
                $jobs = $jobs->where('work_arrangement', 'remote');
            }
            $job = $jobs->map(fn (Job $job) => ['model' => $job, 'match' => $this->jobMatching->score($goal->user, $job)])->sortByDesc('match.score')->first();
            if ($job) {
                return $this->relatedStep($job['model'], 'job', trans('impact.prepare_opportunity', ['title' => $job['model']->title]), trans('impact.opportunity_match', ['score' => $job['match']['score']]), 2, 0, ['url' => $job['model']->getUrl(), 'match' => $job['match']]);
            }
        }

        if ($goal->goal_type === 'freelance') {
            $mission = FreelanceMission::query()->where('status', 'published')->where('visibility', 'public')->latest()->first();
            return $mission ? $this->relatedStep($mission, 'freelance', trans('impact.prepare_opportunity', ['title' => $mission->title]), trans('impact.freelance_opportunity_description'), 2, 0, ['public_id' => $mission->public_id]) : null;
        }

        $types = ['entrepreneurship' => 'startup', 'research' => 'research'];
        $type = $types[$goal->goal_type] ?? 'project';
        return ['step_type' => $type, 'title' => trans("impact.final_step_{$type}"), 'description' => trans("impact.final_step_{$type}_description"), 'estimated_hours' => 3, 'estimated_cost_minor' => 0, 'metadata' => []];
    }

    private function relatedStep(Model $related, string $type, string $title, string $description, int $hours, int $cost, array $metadata): array
    {
        return [
            'step_type' => $type,
            'related_type' => $related->getMorphClass(),
            'related_id' => $related->getKey(),
            'title' => $title,
            'description' => $description,
            'estimated_hours' => $hours,
            'estimated_cost_minor' => max(0, $cost),
            'metadata' => $metadata,
        ];
    }
}
