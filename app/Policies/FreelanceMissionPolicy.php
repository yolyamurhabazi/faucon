<?php

namespace App\Policies;

use App\Models\FreelanceMission;
use App\User;

class FreelanceMissionPolicy
{
    public function view(?User $user, FreelanceMission $mission): bool { return $mission->status === 'published' && $mission->visibility === 'public' || $user?->id === $mission->client_id; }
    public function update(User $user, FreelanceMission $mission): bool { return $user->id === $mission->client_id && in_array($mission->status, ['draft', 'published'], true); }
    public function propose(User $user, FreelanceMission $mission): bool { return $user->id !== $mission->client_id && $mission->status === 'published'; }
}
