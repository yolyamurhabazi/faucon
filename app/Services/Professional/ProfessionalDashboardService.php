<?php

namespace App\Services\Professional;

use App\Models\FreelanceContract;
use App\Models\FreelanceMission;
use App\Models\FreelanceService;
use App\Models\Job;
use App\Models\JobRequest;
use App\Models\ProfessionalPost;
use App\Models\Startup;
use App\Services\Impact\ImpactPathService;
use App\User;

class ProfessionalDashboardService
{
    public function __construct(
        private JobMatchingService $matching,
        private ReputationService $reputation,
        private ImpactPathService $impactPaths,
    ) {}

    public function data(User $user): array
    {
        $goal = !empty(getFeaturesSettings('impact_goals'))
            ? $user->impactGoals()->where('status', 'active')->with('activePath.steps')->latest()->first()
            : null;
        $jobs = collect();
        if (getFeaturesSettings('professional_jobs_matching')) {
            $jobs = Job::query()->where('status', 'publish')->with(['translations', 'professionalSkills.translations'])->latest('created_at')->limit(5)->get()
                ->map(function (Job $job) use ($user) { $job->match = $this->matching->score($user, $job); return $job; })
                ->sortByDesc('match.score')->values();
        }
        return [
            'profile' => ['complete' => (bool) $user->professionalProfile, 'completion' => $user->professionalProfile ? 75 : 20],
            'reputation' => $this->reputation->dimensions($user),
            'skills' => $user->professionalSkills()->with('translations')->orderByPivot('progress', 'desc')->limit(8)->get()->map(fn ($skill) => [
                'publicId' => $skill->public_id, 'title' => $skill->title, 'progress' => (int) $skill->pivot->progress,
            ])->values()->all(),
            'projects' => $user->professionalProjects()->latest()->limit(4)->get()->map(fn ($project) => [
                'publicId' => $project->public_id, 'title' => $project->title, 'slug' => $project->slug, 'status' => $project->status,
            ])->values()->all(),
            'jobMatches' => $jobs->map(fn (Job $job) => [
                'title' => $job->title, 'url' => $job->getUrl(), 'workArrangement' => $job->work_arrangement,
                'score' => (int) $job->match['score'], 'components' => $job->match['components'],
            ])->all(),
            'counts' => [
                'missions' => FreelanceMission::query()->where('status', 'published')->count(),
                'services' => FreelanceService::query()->where('status', 'published')->count(),
                'contracts' => FreelanceContract::query()->where(fn ($query) => $query->where('client_id', $user->id)->orWhere('freelancer_id', $user->id))->count(),
                'startups' => Startup::query()->where('status', 'published')->count(),
                'posts' => ProfessionalPost::query()->where('author_id', $user->id)->where('status', 'published')->count(),
                'applications' => JobRequest::query()->where('user_id', $user->id)->count(),
            ],
            'activeGoal' => $goal ? [
                'publicId' => $goal->public_id, 'title' => $goal->title,
                'progress' => $this->impactPaths->progress($goal),
            ] : null,
        ];
    }
}
