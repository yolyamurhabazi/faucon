<?php

namespace App\Services\Professional;

use App\Models\ProfessionalProject;
use App\User;

class ProfessionalProjectWorkspaceService
{
    public function data(User $user, int $page = 1): array
    {
        $projects = $user->professionalProjects()->latest()->paginate(12, ['*'], 'page', $page);
        return [
            'projects' => [
                'data' => $projects->getCollection()->map(fn (ProfessionalProject $project) => $this->present($project))->values()->all(),
                'currentPage' => $projects->currentPage(), 'lastPage' => $projects->lastPage(), 'total' => $projects->total(),
                'previousUrl' => $projects->previousPageUrl(), 'nextUrl' => $projects->nextPageUrl(),
            ],
        ];
    }

    public function present(ProfessionalProject $project): array
    {
        return [
            'publicId' => $project->public_id, 'slug' => $project->slug, 'title' => $project->title,
            'summary' => $project->summary, 'description' => $project->description, 'coverImage' => $project->cover_image,
            'demoUrl' => $project->demo_url, 'repositoryUrl' => $project->repository_url, 'visibility' => $project->visibility,
            'status' => $project->status, 'lookingForCollaborators' => (bool) $project->looking_for_collaborators,
            'publicUrl' => url('/projects/'.$project->slug), 'createdAt' => $project->created_at?->toIso8601String(),
        ];
    }
}
