<?php

namespace App\Http\Controllers\Panel;

use App\Http\Controllers\Controller;
use App\Http\Requests\Professional\StoreProfessionalProjectRequest;
use App\Models\ProfessionalProject;
use App\Services\Professional\ProfessionalProjectWorkspaceService;
use App\Support\ReactModules;
use Illuminate\Http\Request;
use Illuminate\Support\Str;
use Inertia\Inertia;

class ProfessionalProjectController extends Controller
{
    public function index(Request $request, ProfessionalProjectWorkspaceService $workspace)
    {
        abort_if(empty(getFeaturesSettings('professional_projects')), 404);
        $this->authorize('panel_professional_projects');
        if (ReactModules::enabled('react_projects_panel') && $request->query('react') !== '0') {
            return Inertia::render('ProfessionalProjects', $workspace->data($request->user(), (int) $request->query('page', 1)) + [
                'permissions' => ['createProject' => $request->user()->can('create', ProfessionalProject::class)],
                'labels' => $this->labels(),
            ]);
        }
        return view('design_1.panel.professional.projects', ['pageTitle' => trans('professional.projects'), 'projects' => auth()->user()->professionalProjects()->latest()->paginate(12)]);
    }

    public function store(StoreProfessionalProjectRequest $request)
    {
        abort_if(empty(getFeaturesSettings('professional_projects')), 404);
        $this->authorize('panel_professional_projects');
        $data = $request->validated();
        $data += ['owner_id' => auth()->id(), 'slug' => Str::slug($data['title']) . '-' . Str::lower(Str::random(5)), 'status' => 'published'];
        $data['looking_for_collaborators'] = $request->boolean('looking_for_collaborators');
        $project = ProfessionalProject::query()->create($data);
        return back()->with('success', trans('professional.project_published'))->with('createdProject', $project->public_id);
    }

    private function labels(): array
    {
        return [
            'title' => trans('professional.projects'), 'add' => trans('professional.add_project'), 'publish' => trans('public.publish'),
            'projectTitle' => trans('react.project_title'), 'summary' => trans('react.summary'), 'description' => trans('react.description'), 'coverImage' => trans('public.cover_image'),
            'demoUrl' => trans('react.demo_url'), 'repositoryUrl' => trans('react.repository_url'), 'visibility' => trans('react.visibility'),
            'collaborators' => trans('react.looking_for_collaborators'), 'noResults' => trans('panel.no_result'), 'view' => trans('public.view'),
            'public' => trans('social.public'), 'connections' => trans('social.connections'), 'members' => trans('react.members'), 'private' => trans('social.private'),
        ];
    }
}
