<?php

namespace App\Policies;

use App\Models\ProfessionalProfile;
use App\User;

class ProfessionalProfilePolicy
{
    public function view(?User $user, ProfessionalProfile $profile): bool { return $profile->is_public || $user?->id === $profile->user_id; }
    public function update(User $user, ProfessionalProfile $profile): bool { return $user->id === $profile->user_id; }
}
