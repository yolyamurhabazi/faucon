<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Models\FreelanceContract;
use App\Models\FreelanceMission;
use App\Models\FreelanceService;
use App\Models\Job;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalProject;
use App\Models\Startup;
use App\Services\Professional\JobMatchingService;
use App\Services\Professional\ReputationService;
use App\Services\Impact\ImpactPathService;
use App\Services\Professional\ProfessionalDashboardService;
use App\Support\ReactModules;
use Illuminate\Http\Request;
use Inertia\Inertia;

class ProfessionalHubController extends Controller
{
    public function index(Request $request, JobMatchingService $matching, ReputationService $reputation, ImpactPathService $impactPaths, ProfessionalDashboardService $dashboard)
    {
        $this->authorize('panel_professional');
        $user = auth()->user();
        $profile = $user->professionalProfile;

        if (ReactModules::enabled('react_professional_dashboard') && $request->query('react') !== '0') {
            return Inertia::render('ProfessionalDashboard', $dashboard->data($user) + [
                'permissions' => ['viewDashboard' => true],
                'labels' => [
                    'title' => trans('professional.professional_ecosystem'), 'profileCompletion' => trans('professional.profile_completion'),
                    'myGoal' => trans('impact.my_goal'), 'portfolio' => trans('professional.portfolio'),
                    'jobMatches' => trans('professional.job_matches'), 'skills' => trans('professional.skills'),
                    'missions' => trans('professional.missions'), 'services' => trans('professional.services'),
                    'contracts' => trans('professional.contracts'), 'startups' => trans('professional.startups'),
                    'projects' => trans('professional.projects'), 'applications' => trans('professional.applications'),
                    'posts' => trans('social.total_posts'), 'viewAll' => trans('public.view_all'),
                ],
            ]);
        }

        $jobMatches = collect();
        if (getFeaturesSettings('professional_jobs_matching')) {
            $jobMatches = Job::query()->where('status', 'publish')->with(['translations', 'professionalSkills.translations'])->latest('created_at')->limit(5)->get()
                ->map(function ($job) use ($matching, $user) {
                    $job->match = $matching->score($user, $job);
                    return $job;
                })->sortByDesc('match.score')->values();
        }

        return view('design_1.panel.professional.dashboard', [
            'pageTitle' => trans('professional.professional_ecosystem'),
            'profile' => $profile,
            'skills' => $user->professionalSkills()->with('translations')->orderByPivot('progress', 'desc')->limit(8)->get(),
            'projects' => $user->professionalProjects()->latest()->limit(4)->get(),
            'jobMatches' => $jobMatches,
            'reputation' => $reputation->dimensions($user),
            'missionsCount' => FreelanceMission::query()->where('status', 'published')->count(),
            'servicesCount' => FreelanceService::query()->where('status', 'published')->count(),
            'contractsCount' => FreelanceContract::query()->where(fn ($q) => $q->where('client_id', $user->id)->orWhere('freelancer_id', $user->id))->count(),
            'startupsCount' => Startup::query()->where('status', 'published')->count(),
            'feed' => ProfessionalPost::query()->where('status', 'published')->with('author')->latest()->limit(8)->get(),
            'activeGoal' => !empty(getFeaturesSettings('impact_goals')) ? $user->impactGoals()->where('status', 'active')->with('activePath.steps')->latest()->first() : null,
            'impactProgress' => !empty(getFeaturesSettings('impact_goals')) && $user->impactGoals()->where('status', 'active')->exists()
                ? $impactPaths->progress($user->impactGoals()->where('status', 'active')->latest()->first()) : null,
        ]);
    }

    protected function enabled(string $flag): void
    {
        abort_if(empty(getFeaturesSettings($flag)), 404);
    }
}
