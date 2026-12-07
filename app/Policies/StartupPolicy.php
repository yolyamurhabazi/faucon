<?php

namespace App\Policies;

use App\Models\Startup;
use App\User;

class StartupPolicy
{
    public function view(?User $user, Startup $startup): bool { return $startup->status === 'published' || $user?->id === $startup->owner_id || ($user && $startup->members()->where('users.id', $user->id)->where('startup_members.status', 'active')->exists()); }
    public function update(User $user, Startup $startup): bool { return $user->id === $startup->owner_id || $startup->members()->where('users.id', $user->id)->where('startup_members.status', 'active')->whereIn('startup_members.role', ['owner', 'admin', 'editor'])->exists(); }
    public function manageMembers(User $user, Startup $startup): bool { return $user->id === $startup->owner_id || $startup->members()->where('users.id', $user->id)->where('startup_members.status', 'active')->whereIn('startup_members.role', ['owner', 'admin'])->exists(); }
}
