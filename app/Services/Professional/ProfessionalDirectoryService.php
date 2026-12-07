<?php

namespace App\Services\Professional;

use App\Models\FreelanceServicePackage;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\Startup;
use Illuminate\Database\Eloquent\Builder;
use Illuminate\Http\Request;

class ProfessionalDirectoryService
{
    public function __construct(private ProfessionalAccessService $access)
    {
    }

    public function menuItems(): array
    {
        return array_values(array_filter([
            !empty(getJobsGeneralSettings('status')) ? ['key' => 'jobs', 'title' => trans('ecosystem.jobs'), 'url' => '/jobs', 'icon' => 'briefcase'] : null,
            !empty(getFeaturesSettings('startup_ecosystem')) ? ['key' => 'startups', 'title' => trans('ecosystem.startups'), 'url' => '/startups', 'icon' => 'building-4'] : null,
            !empty(getFeaturesSettings('professional_projects')) ? ['key' => 'projects', 'title' => trans('ecosystem.projects'), 'url' => '/projects', 'icon' => 'folder-open'] : null,
            !empty(getFeaturesSettings('freelance_marketplace')) && !empty(getFeaturesSettings('professional_portfolio')) ? ['key' => 'freelancers', 'title' => trans('ecosystem.freelancers'), 'url' => '/freelancers', 'icon' => 'people'] : null,
            !empty(getFeaturesSettings('professional_portfolio')) ? ['key' => 'portfolios', 'title' => trans('ecosystem.portfolios'), 'url' => '/portfolios', 'icon' => 'profile-2user'] : null,
        ]));
    }

    public function startups(Request $request, ?int $viewerId = null): Builder
    {
        $query = Startup::query()
            ->where('status', 'published')
            ->with(['owner.professionalProfile'])
            ->withCount([
                'members as active_members_count' => fn ($q) => $q->where('startup_members.status', 'active'),
                'projects as public_projects_count' => fn ($q) => $q->where('professional_projects.status', 'published')->where('visibility', 'public'),
                'jobs as open_jobs_count' => fn ($q) => $q->where('status', 'publish'),
                'missions as open_missions_count' => fn ($q) => $q->where('status', 'published')->where('visibility', 'public'),
            ]);

        if ($viewerId) {
            $query = $this->access->excludeBlockedAuthors($query, 'owner_id', $viewerId);
        }

        if ($search = trim((string) $request->query('search'))) {
            $like = $this->searchPattern($search);
            $query->where(fn ($q) => $q->where('name', 'like', $like)
                ->orWhere('tagline', 'like', $like)->orWhere('pitch', 'like', $like)
                ->orWhere('sector', 'like', $like)->orWhere('stage', 'like', $like)
                ->orWhere('country', 'like', $like)->orWhere('website', 'like', $like)
                ->orWhereHas('owner', fn ($owner) => $owner->where('full_name', 'like', $like)->orWhere('bio', 'like', $like)->orWhere('about', 'like', $like))
                ->orWhereHas('members', fn ($members) => $members->where('full_name', 'like', $like)->orWhere('bio', 'like', $like))
                ->orWhereHas('milestones', fn ($milestones) => $milestones->where('title', 'like', $like)->orWhere('description', 'like', $like))
                ->orWhereHas('projects', fn ($projects) => $projects->where('status', 'published')->where('visibility', 'public')
                    ->where(fn ($text) => $text->where('title', 'like', $like)->orWhere('summary', 'like', $like)->orWhere('description', 'like', $like)))
                ->orWhereHas('jobs.translations', fn ($jobs) => $jobs->where('title', 'like', $like)->orWhere('summary', 'like', $like)->orWhere('description', 'like', $like)));
        }
        if ($request->filled('sector')) {
            $query->where('sector', $request->query('sector'));
        }
        if ($request->filled('stage')) {
            $query->where('stage', $request->query('stage'));
        }
        if ($request->filled('country')) {
            $query->where('country', strtoupper((string) $request->query('country')));
        }

        return $this->sort($query, $request);
    }

    public function projects(Request $request, ?int $viewerId = null): Builder
    {
        $query = ProfessionalProject::query()
            ->where('status', 'published')
            ->where('visibility', 'public')
            ->with(['owner.professionalProfile', 'owner.freelanceServices' => fn ($q) => $q->where('status', 'published'), 'projectable', 'skills.translations', 'skills.category.translations', 'media'])
            ->withCount(['reactions', 'comments', 'members']);

        if ($viewerId) {
            $query = $this->access->excludeBlockedAuthors($query, 'owner_id', $viewerId);
        }

        if ($search = trim((string) $request->query('search'))) {
            $like = $this->searchPattern($search);
            $query->where(fn ($q) => $q->where('title', 'like', $like)
                ->orWhere('summary', 'like', $like)
                ->orWhere('description', 'like', $like)
                ->orWhere('demo_url', 'like', $like)->orWhere('repository_url', 'like', $like)
                ->orWhereHas('owner', fn ($owner) => $owner->where('full_name', 'like', $like)->orWhere('bio', 'like', $like)->orWhere('about', 'like', $like))
                ->orWhereHas('members', fn ($members) => $members->where('full_name', 'like', $like)->orWhere('bio', 'like', $like))
                ->orWhereHas('media', fn ($media) => $media->where('title', 'like', $like))
                ->orWhereHas('skills', fn ($skillQuery) => $skillQuery
                    ->where('skills.synonyms', 'like', $like)
                    ->orWhereHas('translations', fn ($translationQuery) => $translationQuery->where('title', 'like', $like)->orWhere('description', 'like', $like)))
                ->orWhereHasMorph('projectable', [Startup::class], fn ($startup) => $startup->where('name', 'like', $like)->orWhere('tagline', 'like', $like)->orWhere('pitch', 'like', $like)));
        }
        if ($request->filled('skill')) {
            $skill = (string) $request->query('skill');
            $query->whereHas('skills', fn ($q) => $q->where('skills.slug', $skill)->orWhere('skills.public_id', $skill));
        }
        if ($request->boolean('collaborators')) {
            $query->where('looking_for_collaborators', true);
        }
        if ($request->filled('origin')) {
            $this->filterProjectOrigin($query, (string) $request->query('origin'));
        }

        return $this->sort($query, $request, 'title');
    }

    public function profiles(Request $request, bool $freelancersOnly = false, ?int $viewerId = null): Builder
    {
        $query = ProfessionalProfile::query()
            ->where('is_public', true)
            ->with([
                'user.professionalSkills' => fn ($q) => $q->wherePivot('is_visible', true)->with(['translations', 'category.translations']),
                'user.freelanceServices' => fn ($q) => $q->where('status', 'published')->with('packages'),
            ])
            ->withCount([
                'userProfessionalProjects as public_projects_count',
                'userCertificates as certificates_count',
                'userPublishedServices as published_services_count',
            ]);

        if ($freelancersOnly) {
            $query->whereIn('availability', ['open_to_freelance', 'open_to_both']);
        }
        if ($viewerId) {
            $query->whereNotIn('user_id', $this->access->blockedUserIds($viewerId));
        }

        if ($search = trim((string) $request->query('search'))) {
            $like = $this->searchPattern($search);
            $query->where(fn ($q) => $q->where('professional_title', 'like', $like)
                ->orWhere('summary', 'like', $like)
                ->orWhere('location', 'like', $like)
                ->orWhere('preferred_work_arrangement', 'like', $like)
                ->orWhereHas('user', fn ($userQuery) => $userQuery->where('full_name', 'like', $like)
                    ->orWhere('bio', 'like', $like)->orWhere('about', 'like', $like)
                    ->orWhereHas('professionalSkills', fn ($skillQuery) => $skillQuery
                        ->where('skills.synonyms', 'like', $like)
                        ->orWhereHas('translations', fn ($translationQuery) => $translationQuery->where('title', 'like', $like)->orWhere('description', 'like', $like)))
                    ->orWhereHas('freelanceServices', fn ($serviceQuery) => $serviceQuery->where('status', 'published')
                        ->where(fn ($textQuery) => $textQuery->where('title', 'like', $like)->orWhere('description', 'like', $like)
                            ->orWhereHas('packages', fn ($packages) => $packages->where('title', 'like', $like)->orWhere('description', 'like', $like))))
                    ->orWhereHas('professionalProjects', fn ($projects) => $projects->where('status', 'published')->where('visibility', 'public')
                        ->where(fn ($text) => $text->where('title', 'like', $like)->orWhere('summary', 'like', $like)->orWhere('description', 'like', $like)))));
        }
        if ($request->filled('skill')) {
            $skill = (string) $request->query('skill');
            $query->whereHas('user.professionalSkills', fn ($q) => $q->where('skills.slug', $skill)->orWhere('skills.public_id', $skill));
        }
        if ($request->filled('availability')) {
            $query->where('availability', $request->query('availability'));
        }
        if ($request->filled('location')) {
            $query->where('location', 'like', '%' . trim((string) $request->query('location')) . '%');
        }
        if ($request->filled('work_arrangement')) {
            $query->where('preferred_work_arrangement', $request->query('work_arrangement'));
        }
        if ($request->boolean('has_service')) {
            $query->whereHas('user.freelanceServices', fn ($q) => $q->where('status', 'published'));
        }

        return $this->sort($query, $request, 'professional_title');
    }

    public function projectOrigin(ProfessionalProject $project): string
    {
        if ($project->projectable_type === Startup::class || $project->projectable instanceof Startup) {
            return 'startup';
        }

        $profile = $project->owner?->professionalProfile;
        $isAvailable = $profile && in_array($profile->availability, ['open_to_freelance', 'open_to_both'], true);
        $hasServices = $project->owner?->freelanceServices?->where('status', 'published')->isNotEmpty();

        return ($isAvailable || $hasServices) ? 'freelance' : 'personal';
    }

    public function startingPackage(ProfessionalProfile $profile): ?FreelanceServicePackage
    {
        $packages = $profile->user?->freelanceServices?->where('status', 'published')->flatMap->packages;
        if (!$packages || $packages->isEmpty()) {
            return null;
        }

        $preferred = $profile->preferred_currency
            ? $packages->where('currency', strtoupper($profile->preferred_currency))
            : collect();

        return ($preferred->isNotEmpty() ? $preferred : $packages)->sortBy('price_minor')->first();
    }

    private function filterProjectOrigin(Builder $query, string $origin): void
    {
        if ($origin === 'startup') {
            $query->where('projectable_type', Startup::class);
        } elseif ($origin === 'freelance') {
            $query->where(fn ($q) => $q->whereNull('projectable_type')->orWhere('projectable_type', '!=', Startup::class))
                ->whereHas('owner', fn ($q) => $q
                    ->whereHas('professionalProfile', fn ($profile) => $profile->whereIn('availability', ['open_to_freelance', 'open_to_both']))
                    ->orWhereHas('freelanceServices', fn ($services) => $services->where('status', 'published')));
        } elseif ($origin === 'personal') {
            $query->where(fn ($q) => $q->whereNull('projectable_type')->orWhere('projectable_type', '!=', Startup::class))
                ->whereDoesntHave('owner.professionalProfile', fn ($profile) => $profile->whereIn('availability', ['open_to_freelance', 'open_to_both']))
                ->whereDoesntHave('owner.freelanceServices', fn ($services) => $services->where('status', 'published'));
        }
    }

    private function sort(Builder $query, Request $request, string $alphabeticalColumn = 'name'): Builder
    {
        return $request->query('sort') === 'alphabetical'
            ? $query->orderBy($alphabeticalColumn)->orderBy('id')
            : $query->latest()->orderByDesc('id');
    }

    private function searchPattern(string $search): string
    {
        return '%' . str_replace(['\\', '%', '_'], ['\\\\', '\\%', '\\_'], $search) . '%';
    }
}
