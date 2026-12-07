<?php

namespace App\Policies;

use App\Models\ImpactGoal;
use App\User;

class ImpactGoalPolicy
{
    public function view(User $user, ImpactGoal $goal): bool { return $user->id === $goal->user_id; }
    public function update(User $user, ImpactGoal $goal): bool { return $user->id === $goal->user_id; }
    public function delete(User $user, ImpactGoal $goal): bool { return $user->id === $goal->user_id && !in_array($goal->status, ['achieved'], true); }
}
