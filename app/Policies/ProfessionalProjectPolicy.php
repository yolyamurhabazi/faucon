<?php

namespace App\Policies;

use App\Models\ProfessionalProject;
use App\User;

class ProfessionalProjectPolicy
{
    public function create(User $user): bool { return $user->can('panel_professional_projects'); }
    public function view(?User $user, ProfessionalProject $project): bool { return ($project->status === 'published' && $project->visibility === 'public') || $user?->id === $project->owner_id || ($user && $project->members()->where('users.id', $user->id)->where('project_members.status', 'active')->exists()); }
    public function update(User $user, ProfessionalProject $project): bool { return $user->id === $project->owner_id || $project->members()->where('users.id', $user->id)->where('project_members.status', 'active')->whereIn('project_members.role', ['owner', 'editor'])->exists(); }
    public function delete(User $user, ProfessionalProject $project): bool { return $user->id === $project->owner_id; }
}
