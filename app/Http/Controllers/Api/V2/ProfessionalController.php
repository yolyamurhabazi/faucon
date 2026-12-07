<?php

namespace App\Http\Controllers\Api\V2;

use App\Http\Controllers\Controller;
use App\Models\FreelanceMission;
use App\Models\FreelanceService;
use App\Models\Job;
use App\Models\ProfessionalPost;
use App\Models\ProfessionalProfile;
use App\Models\ProfessionalProject;
use App\Models\Skill;
use App\Models\Startup;
use App\Services\Professional\JobMatchingService;
use App\Services\Professional\ProfessionalDirectoryService;
use App\Services\Professional\ProfessionalFeedService;
use App\Services\Professional\ReputationService;
use App\Services\Professional\SocialPostPresenter;
use App\User;
use Illuminate\Http\Request;

class ProfessionalController extends Controller
{
    public function skills(Request $request)
    {
        $skills = Skill::query()->where('active', true)->with(['translations', 'category.translations'])
            ->when($request->filled('search'), fn ($q) => $q->whereTranslationLike('title', '%' . $request->query('search') . '%'))
            ->orderByTranslation('title')->paginate(min(100, max(1, (int) $request->query('per_page', 25))));
        return $this->success($this->mapPage($skills, fn (Skill $skill) => $this->skillPayload($skill)));
    }

    public function profiles(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('professional_portfolio');
        $profiles = $directories->profiles($request, false, $this->viewerId())->paginate(min(50, max(1, (int) $request->query('per_page', 20))));
        return $this->success($this->mapPage($profiles, fn (ProfessionalProfile $profile) => $this->profilePayload($profile)));
    }

    public function freelancers(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('freelance_marketplace');
        $this->feature('professional_portfolio');
        $profiles = $directories->profiles($request, true, $this->viewerId())->paginate(min(50, max(1, (int) $request->query('per_page', 20))));
        return $this->success($this->mapPage($profiles, fn (ProfessionalProfile $profile) => $this->profilePayload($profile)));
    }

    public function profile(string $publicId, ReputationService $reputation)
    {
        $this->feature('professional_portfolio');
        $profile = ProfessionalProfile::query()->where('public_id', $publicId)->where('is_public', true)
            ->with(['user.professionalProfile', 'user.professionalSkills.translations', 'user.professionalSkills.category.translations', 'user.professionalProjects.skills.translations', 'user.professionalProjects.skills.category.translations', 'user.certificates.webinar.translations'])->firstOrFail();
        return $this->success(['profile' => $this->profilePayload($profile, true), 'reputation' => $reputation->dimensions($profile->user)]);
    }

    public function jobs(Request $request)
    {
        $jobs = Job::query()->where('status', 'publish')->with(['translations', 'professionalSkills.translations', 'creator.professionalProfile', 'startup'])->paginate(20);
        return $this->success($this->mapPage($jobs, fn (Job $job) => $this->jobPayload($job)));
    }

    public function matches(Request $request, JobMatchingService $matching)
    {
        $user = auth('api')->user() ?? auth()->user();
        abort_if(!$user, 401);
        $jobs = Job::query()->where('status', 'publish')->with(['translations', 'professionalSkills.translations'])->limit(100)->get()
            ->map(fn ($job) => ['job' => $this->jobPayload($job), 'match' => $matching->score($user, $job)])->sortByDesc('match.score')->values();
        return $this->success($jobs);
    }

    public function projects(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('professional_projects');
        $items = $directories->projects($request, $this->viewerId())->paginate(min(50, max(1, (int) $request->query('per_page', 20))));
        return $this->success($this->mapPage($items, fn (ProfessionalProject $project) => $this->projectPayload($project)));
    }

    public function project(string $publicId, ProfessionalDirectoryService $directories)
    {
        $this->feature('professional_projects');
        $project = $directories->projects(request(), $this->viewerId())->where('public_id', $publicId)->firstOrFail();
        return $this->success($this->projectPayload($project));
    }

    public function posts(Request $request, ProfessionalFeedService $feed, SocialPostPresenter $presenter)
    {
        $this->feature('professional_network');
        abort_if(empty(getFeaturesSettings('social_feed_v2')), 404);
        $data = $request->validate([
            'tab' => 'nullable|in:for_you,following,latest,videos',
            'tag' => 'nullable|string|max:100',
            'skill' => 'nullable|string|max:100',
            'per_page' => 'nullable|integer|min:1|max:50',
        ]);
        $tab = $data['tab'] ?? 'latest';
        $videos = $tab === 'videos';
        if ($videos) abort_if(empty(getFeaturesSettings('social_video')), 404);
        $items = $feed->query(auth('api')->user(), $videos ? 'latest' : $tab, $videos, ['tag' => $data['tag'] ?? null, 'skill' => $data['skill'] ?? null])
            ->cursorPaginate((int) ($data['per_page'] ?? 20))->withQueryString();
        $items->setCollection($items->getCollection()->map(fn (ProfessionalPost $post) => $presenter->present($post)));

        return $this->success($items);
    }

    public function feed(Request $request, ProfessionalFeedService $feed, SocialPostPresenter $presenter)
    {
        return $this->posts($request, $feed, $presenter);
    }

    public function feedVideos(Request $request, ProfessionalFeedService $feed, SocialPostPresenter $presenter)
    {
        $request->merge(['tab' => 'videos']);
        return $this->posts($request, $feed, $presenter);
    }

    public function post(string $publicId, ProfessionalFeedService $feed, SocialPostPresenter $presenter)
    {
        $this->feature('professional_network');
        abort_if(empty(getFeaturesSettings('social_feed_v2')), 404);
        $post = $feed->query(auth('api')->user(), 'latest')->where('professional_posts.public_id', $publicId)->firstOrFail();

        return $this->success($presenter->present($post, true));
    }

    public function missions()
    {
        $items = FreelanceMission::query()->where('status', 'published')->where('visibility', 'public')
            ->with(['client.professionalProfile', 'skills.translations'])->latest()->paginate(20);
        return $this->success($this->mapPage($items, fn (FreelanceMission $mission) => [
            'public_id' => $mission->public_id,
            'slug' => $mission->slug,
            'title' => $mission->title,
            'description' => $mission->description,
            'client' => $this->publicUser($mission->client),
            'budget' => ['minimum_minor' => $mission->budget_min_minor, 'maximum_minor' => $mission->budget_max_minor, 'currency' => $mission->currency, 'type' => $mission->budget_type],
            'deadline' => optional($mission->deadline)->toDateString(),
            'skills' => $mission->skills->map(fn (Skill $skill) => $this->skillPayload($skill))->values(),
        ]));
    }

    public function services()
    {
        $items = FreelanceService::query()->where('status', 'published')
            ->with(['freelancer.professionalProfile', 'packages', 'skills.translations'])->latest()->paginate(20);
        return $this->success($this->mapPage($items, fn (FreelanceService $service) => [
            'public_id' => $service->public_id,
            'slug' => $service->slug,
            'title' => $service->title,
            'description' => $service->description,
            'freelancer' => $this->publicUser($service->freelancer),
            'packages' => $service->packages->map(fn ($package) => [
                'tier' => $package->tier,
                'title' => $package->title,
                'description' => $package->description,
                'price_minor' => $package->price_minor,
                'currency' => $package->currency,
                'delivery_days' => $package->delivery_days,
                'revisions' => $package->revisions,
                'deliverables' => $package->deliverables,
            ])->values(),
            'skills' => $service->skills->map(fn (Skill $skill) => $this->skillPayload($skill))->values(),
        ]));
    }

    public function startups(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('startup_ecosystem');
        $items = $directories->startups($request, $this->viewerId())->with('members.professionalProfile')->paginate(min(50, max(1, (int) $request->query('per_page', 20))));
        return $this->success($this->mapPage($items, fn (Startup $startup) => [
            'public_id' => $startup->public_id,
            'slug' => $startup->slug,
            'name' => $startup->name,
            'tagline' => $startup->tagline,
            'pitch' => $startup->pitch,
            'sector' => $startup->sector,
            'stage' => $startup->stage,
            'country' => $startup->country,
            'website' => $startup->website,
            'traction' => $startup->traction,
            'owner' => $this->publicUser($startup->owner),
            'members' => $startup->members->where('pivot.status', 'active')->map(fn (User $member) => array_merge($this->publicUser($member), ['role' => $member->pivot->role, 'title' => $member->pivot->title]))->values(),
        ]));
    }

    public function startup(string $publicId, ProfessionalDirectoryService $directories)
    {
        $this->feature('startup_ecosystem');
        $startup = $directories->startups(request(), $this->viewerId())->where('public_id', $publicId)->with([
            'members.professionalProfile',
            'projects' => fn ($q) => $q->where('status', 'published')->where('visibility', 'public')->with(['owner.professionalProfile', 'owner.freelanceServices', 'projectable', 'skills.translations', 'skills.category.translations', 'media']),
            'jobs' => fn ($q) => $q->where('status', 'publish')->with(['translations', 'professionalSkills.translations']),
        ])->firstOrFail();
        return $this->success([
            'public_id' => $startup->public_id, 'slug' => $startup->slug, 'name' => $startup->name,
            'tagline' => $startup->tagline, 'pitch' => $startup->pitch, 'sector' => $startup->sector,
            'stage' => $startup->stage, 'country' => $startup->country, 'website' => $startup->website,
            'pitch_deck' => $startup->pitch_visibility === 'public' ? $startup->pitch_deck : null,
            'traction' => $startup->traction, 'owner' => $this->publicUser($startup->owner),
            'members' => $startup->members->where('pivot.status', 'active')->map(fn (User $member) => array_merge($this->publicUser($member), ['role' => $member->pivot->role, 'title' => $member->pivot->title]))->values(),
            'projects' => $startup->projects->map(fn (ProfessionalProject $project) => $this->projectPayload($project))->values(),
            'jobs' => $startup->jobs->map(fn (Job $job) => $this->jobPayload($job))->values(),
        ]);
    }

    private function profilePayload(ProfessionalProfile $profile, bool $detailed = false): array
    {
        $payload = [
            'public_id' => $profile->public_id,
            'slug' => $profile->slug,
            'url' => $profile->public_url,
            'professional_title' => $profile->professional_title,
            'summary' => $profile->summary,
            'availability' => $profile->availability,
            'location' => $profile->location,
            'preferred_work_arrangement' => $profile->preferred_work_arrangement,
            'public_projects_count' => $profile->public_projects_count ?? null,
            'certificates_count' => $profile->certificates_count ?? null,
            'published_services_count' => $profile->published_services_count ?? null,
            'user' => $this->publicUser($profile->user),
            'skills' => $profile->user->professionalSkills->where('pivot.is_visible', true)->map(fn (Skill $skill) => array_merge($this->skillPayload($skill), [
                'level' => (int) $skill->pivot->level,
                'progress' => (int) $skill->pivot->progress,
                'status' => $skill->pivot->status,
            ]))->values(),
        ];

        if ($detailed) {
            $payload['projects'] = $profile->user->professionalProjects->where('visibility', 'public')->where('status', 'published')->map(fn (ProfessionalProject $project) => $this->projectPayload($project))->values();
            $payload['certificates'] = $profile->user->certificates->map(fn ($certificate) => [
                'type' => $certificate->type,
                'title' => $certificate->getItemTitle(),
                'issued_at' => $certificate->created_at ? date('c', (int) $certificate->created_at) : null,
            ])->values();
        }

        return $payload;
    }

    private function projectPayload(ProfessionalProject $project): array
    {
        return [
            'public_id' => $project->public_id,
            'slug' => $project->slug,
            'title' => $project->title,
            'summary' => $project->summary,
            'description' => $project->description,
            'demo_url' => $project->demo_url,
            'repository_url' => $project->repository_url,
            'looking_for_collaborators' => (bool) $project->looking_for_collaborators,
            'origin' => app(ProfessionalDirectoryService::class)->projectOrigin($project),
            'owner' => $this->publicUser($project->owner),
            'skills' => $project->skills->map(fn (Skill $skill) => $this->skillPayload($skill))->values(),
            'media' => $project->relationLoaded('media') ? $project->media->map(fn ($media) => ['type' => $media->type, 'url' => $media->url, 'title' => $media->title])->values() : [],
        ];
    }

    private function jobPayload(Job $job): array
    {
        return [
            'slug' => $job->slug,
            'url' => $job->getUrl(),
            'title' => $job->title,
            'summary' => $job->summary,
            'description' => $job->description,
            'work_arrangement' => $job->work_arrangement,
            'salary' => ['type' => $job->payment_type, 'fixed' => $job->fixed_salary, 'minimum' => $job->min_salary, 'maximum' => $job->max_salary, 'period' => $job->payment_period, 'currency' => $job->currency],
            'employer' => $this->publicUser($job->creator),
            'startup' => $job->startup ? ['public_id' => $job->startup->public_id, 'slug' => $job->startup->slug, 'name' => $job->startup->name] : null,
            'skills' => $job->professionalSkills->map(fn (Skill $skill) => array_merge($this->skillPayload($skill), ['importance' => $skill->pivot->importance, 'target_level' => (int) $skill->pivot->target_level]))->values(),
        ];
    }

    private function skillPayload(Skill $skill): array
    {
        return [
            'public_id' => $skill->public_id,
            'slug' => $skill->slug,
            'title' => $skill->title,
            'translations' => $skill->relationLoaded('translations') ? $skill->translations->pluck('title', 'locale') : [],
            'category' => $skill->category ? ['slug' => $skill->category->slug, 'title' => $skill->category->title] : null,
        ];
    }

    private function publicUser(?User $user): ?array
    {
        if (!$user) {
            return null;
        }

        $profile = $user->relationLoaded('professionalProfile') ? $user->professionalProfile : null;
        return [
            'name' => $user->full_name,
            'username' => $user->username,
            'headline' => $user->headline,
            'avatar' => url($user->getAvatar()),
            'portfolio' => $profile && $profile->is_public ? ['public_id' => $profile->public_id, 'slug' => $profile->slug, 'url' => $profile->public_url] : null,
        ];
    }

    private function mapPage($paginator, callable $mapper)
    {
        $paginator->setCollection($paginator->getCollection()->map($mapper));
        return $paginator;
    }

    private function success($data, int $status = 200)
    {
        return response()->json(['success' => true, 'data' => $data, 'meta' => ['api_version' => 'v2']], $status);
    }

    private function viewerId(): ?int
    {
        $id = auth('api')->id() ?: auth()->id();

        return $id ? (int) $id : null;
    }

    private function feature(string $feature): void
    {
        abort_if(empty(getFeaturesSettings($feature)), 404);
    }
}
