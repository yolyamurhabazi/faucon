<?php

namespace App\Http\Controllers\Web;

use App\Http\Controllers\Controller;
use App\Http\Controllers\Web\Concerns\UsesSingleCatalogSearch;
use App\Models\FreelanceMission;
use App\Models\ProfessionalComment;
use App\Models\ProfessionalProject;
use App\Models\ProfessionalReaction;
use App\Models\Skill;
use App\Models\Startup;
use App\Services\Professional\ProfessionalDirectoryService;
use App\Services\Professional\ProfessionalAccessService;
use App\Services\Professional\SocialIdempotencyService;
use Illuminate\Http\Request;

class ProfessionalDirectoryController extends Controller
{
    use UsesSingleCatalogSearch;

    public function ecosystem(ProfessionalDirectoryService $directories)
    {
        $items = $directories->menuItems();
        abort_if(empty($items), 404);

        return view('design_1.web.professional.directories.ecosystem', [
            'pageTitle' => trans('ecosystem.ecosystem'),
            'pageDescription' => trans('ecosystem.ecosystem_description'),
            'items' => $items,
        ]);
    }

    public function startups(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('startup_ecosystem');
        $this->prepareSingleCatalogSearch($request);
        $query = $directories->startups($request, auth()->id());
        $items = $query->paginate(12)->withQueryString();

        return $this->directoryResponse($request, 'startups', $items, [
            'pageTitle' => trans('ecosystem.startups'),
            'pageDescription' => trans('ecosystem.startups_description'),
        ]);
    }

    public function startup(string $slug, ProfessionalDirectoryService $directories)
    {
        $this->feature('startup_ecosystem');
        $startup = $directories->startups(request(), auth()->id())->where('slug', $slug)
            ->with([
                'members' => fn ($q) => $q->wherePivot('status', 'active')->with('professionalProfile'),
                'milestones',
                'projects' => fn ($q) => $q->where('status', 'published')->where('visibility', 'public')->with(['owner.professionalProfile', 'skills.translations', 'media'])->withCount(['reactions', 'comments']),
                'jobs' => fn ($q) => $q->where('status', 'publish')->with('translations'),
                'missions' => fn ($q) => $q->where('status', 'published')->where('visibility', 'public')->with('skills.translations'),
            ])->firstOrFail();

        return view('design_1.web.professional.directories.startup_show', [
            'pageTitle' => $startup->name,
            'pageDescription' => $startup->tagline ?: strip_tags((string) $startup->pitch),
            'startup' => $startup,
        ]);
    }

    public function projects(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('professional_projects');
        $this->prepareSingleCatalogSearch($request);
        $items = $directories->projects($request, auth()->id())->paginate(12)->withQueryString();

        return $this->directoryResponse($request, 'projects', $items, [
            'pageTitle' => trans('ecosystem.projects'),
            'pageDescription' => trans('ecosystem.projects_description'),
            'directories' => $directories,
        ]);
    }

    public function project(string $slug, ProfessionalDirectoryService $directories, ProfessionalAccessService $access)
    {
        $this->feature('professional_projects');
        $blockedUserIds = auth()->check() ? $access->blockedUserIds((int) auth()->id()) : [];
        $project = $directories->projects(request(), auth()->id())->where('slug', $slug)
            ->with(['members.professionalProfile', 'reactions.user', 'comments' => fn ($q) => $q->where('status', 'published')->whereNull('parent_id')
                ->when($blockedUserIds, fn ($commentQuery) => $commentQuery->whereNotIn('user_id', $blockedUserIds))
                ->with(['user', 'replies' => fn ($replyQuery) => $replyQuery->when($blockedUserIds, fn ($nestedQuery) => $nestedQuery->whereNotIn('user_id', $blockedUserIds))->with('user')])])
            ->firstOrFail();

        return view('design_1.web.professional.directories.project_show', [
            'pageTitle' => $project->title,
            'pageDescription' => $project->summary ?: strip_tags((string) $project->description),
            'project' => $project,
            'origin' => $directories->projectOrigin($project),
        ]);
    }

    public function profiles(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('professional_portfolio');
        $this->prepareSingleCatalogSearch($request);
        $items = $directories->profiles($request, false, auth()->id())->paginate(12)->withQueryString();

        return $this->directoryResponse($request, 'profiles', $items, [
            'pageTitle' => trans('ecosystem.portfolios'),
            'pageDescription' => trans('ecosystem.portfolios_description'),
            'directories' => $directories,
            'directoryType' => 'portfolios',
            'pageBasePath' => '/portfolios',
        ]);
    }

    public function freelancers(Request $request, ProfessionalDirectoryService $directories)
    {
        $this->feature('freelance_marketplace');
        $this->feature('professional_portfolio');
        $this->prepareSingleCatalogSearch($request);
        $items = $directories->profiles($request, true, auth()->id())->paginate(12)->withQueryString();

        return $this->directoryResponse($request, 'profiles', $items, [
            'pageTitle' => trans('ecosystem.freelancers'),
            'pageDescription' => trans('ecosystem.freelancers_description'),
            'directories' => $directories,
            'directoryType' => 'freelancers',
            'pageBasePath' => '/freelancers',
        ]);
    }

    public function reactProject(Request $request, string $publicId, ProfessionalAccessService $access, SocialIdempotencyService $idempotency)
    {
        $project = $this->publicProject($publicId);
        abort_if($access->usersAreBlocked((int) auth()->id(), (int) $project->owner_id), 403);
        $type = $request->validate(['type' => 'required|in:like,celebrate,support,insightful'])['type'];
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'project.react:'.$project->public_id, function () use ($project, $type) {
            $identity = ['user_id' => auth()->id(), 'reactable_type' => $project->getMorphClass(), 'reactable_id' => $project->id];
            $existing = ProfessionalReaction::query()->where($identity)->lockForUpdate()->first();
            if ($existing?->type === $type) { $existing->delete(); $active = false; }
            else { ProfessionalReaction::query()->updateOrCreate($identity, ['type' => $type]); $active = true; }
            $count = $project->reactions()->count();
            return ['success' => true, 'data' => ['active' => $active, 'count' => $count], 'html' => [], 'meta' => ['counts' => ['count' => $count]], 'message' => null];
        });
        if ($request->expectsJson()) {
            return response()->json($result);
        }
        return back();
    }

    public function commentProject(Request $request, string $publicId, ProfessionalAccessService $access, SocialIdempotencyService $idempotency)
    {
        $project = $this->publicProject($publicId);
        abort_if($access->usersAreBlocked((int) auth()->id(), (int) $project->owner_id), 403);
        $data = $request->validate(['body' => 'required|string|max:5000']);
        $result = $idempotency->run(auth()->user(), $request->header('Idempotency-Key'), 'project.comment:'.$project->public_id, function () use ($project, $data) {
            $comment = $project->comments()->create($data + ['user_id' => auth()->id(), 'status' => 'published']);
            $comment->load('user');
            $count = $project->comments()->where('status', 'published')->count();
            return [
                'success' => true,
                'data' => ['count' => $count],
                'html' => ['fragment' => (string) view('design_1.web.professional.directories.partials.project_comment', compact('comment'))],
                'meta' => ['counts' => ['count' => $count]],
                'message' => trans('ecosystem.comment_published'),
            ];
        });
        if ($request->expectsJson()) return response()->json($result, 201);
        return back();
    }

    private function directoryResponse(Request $request, string $type, $items, array $data)
    {
        $view = "design_1.web.professional.directories.{$type}_cards";
        if ($request->ajax()) {
            return response()->json([
                'data' => (string) view($view, array_merge($data, ['items' => $items])),
                'pagination' => (string) $items->links('vendor.pagination.design_1'),
                'no_result' => $items->isEmpty(),
                'result_count' => $items->total(),
                'specific_content' => [
                    'el' => '.js-directory-result-count',
                    'html' => (string) $items->total(),
                ],
            ]);
        }

        return view('design_1.web.professional.directories.index', array_merge($data, [
            'items' => $items,
            'cardView' => $view,
            'pageBasePath' => $data['pageBasePath'] ?? '/' . $type,
            'directoryType' => $data['directoryType'] ?? $type,
        ]));
    }

    private function publicProject(string $publicId): ProfessionalProject
    {
        return ProfessionalProject::query()->where('public_id', $publicId)->where('status', 'published')->where('visibility', 'public')->firstOrFail();
    }

    private function feature(string $feature): void
    {
        abort_if(empty(getFeaturesSettings($feature)), 404);
    }
}
